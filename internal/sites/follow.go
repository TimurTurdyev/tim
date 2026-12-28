package sites

import (
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"io"
	"net"
	"strings"
	"syscall"
	"time"

	"github.com/TimurTurdyev/tim/internal/history"
	"github.com/TimurTurdyev/tim/internal/inspect"
	"github.com/TimurTurdyev/tim/internal/schedule"
	"github.com/TimurTurdyev/tim/internal/ui"
	"github.com/TimurTurdyev/tim/internal/watch"
	"github.com/TimurTurdyev/tim/internal/webnet"
	"github.com/TimurTurdyev/tim/report"
)

// followWait: сколько ждать один ответ.
const followWait = 10 * time.Second

// FollowEvery: как часто можно спрашивать сайт.
var FollowEvery = []time.Duration{30 * time.Second, time.Minute, 5 * time.Minute}

// Followed: что наблюдение знает о сайте. Level и Text - последний ответ, State - вывод: падение - это две неудачи
// подряд, одна бывает и от моргнувшей сети.
type Followed struct {
	Host  string
	Every time.Duration
	Since time.Time // с какого времени следим
	Asked time.Time // когда спросили последний раз, на который есть ответ
	Took  time.Duration
	Level report.Level
	Text  string
	State watch.State
	Held  time.Time // с какого времени в этом состоянии
	Count int
	Err   error // смена состояния не записалась в журнал
}

// follower: кто следит и чем это отличается. notify - куда сказать о смене состояния, nil - никуда. ready зовется перед
// каждым запросом, false - больше не спрашивать; asked - сразу после него; keep - нужен ли еще ответ: сразу и перед
// самой записью в журнал.
type follower struct {
	from   string
	notify func(title, text string)
	ready  func() bool
	asked  func()
	keep   func() bool
}

// Follow опрашивает сайт, пока не отменен ctx. Следующий запрос ждет ответа на прошлый и еще every, поэтому за сон
// компьютера ничего не копится. В журнал и уведомления идут только смены состояния. listed - когда прочитан список.
func Follow(ctx context.Context, host string, every time.Duration, listed time.Time, tell func(Followed)) {
	who := follower{from: history.App, notify: schedule.Notify, ready: func() bool { return true }, asked: func() {},
		keep: func() bool { return ctx.Err() == nil }}
	who.follow(ctx, host, every, listed, tell)
}

func (w follower) follow(ctx context.Context, host string, every time.Duration, listed time.Time, tell func(Followed)) {
	// Соединение каждый раз новое: опрос отвечает и за DNS, и за TLS, а не только за живой сокет.
	client := webnet.Fresh(followWait)
	f := Followed{Host: host, Every: every, Since: time.Now()}
	var tr watch.Tracker
	timer := time.NewTimer(0)
	defer timer.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-timer.C:
		}
		if !w.ready() {
			return
		}
		asked := time.Now()
		a, err := watch.Ask(ctx, client, "https://"+host+"/")
		w.asked()
		if !w.keep() {
			return
		}
		f.Asked, f.Took, f.Err = asked, time.Since(asked), nil
		f.Count++
		f.Level, f.Text = followed(host, a, err)
		if a.Guard == nil {
			if ev, changed := tr.Observe(err == nil && a.OK(), time.Now()); changed {
				f.State, f.Held = ev.To, ev.At
				f.Err = w.turned(f, ev, listed)
				if ctx.Err() != nil {
					return
				}
			}
		}
		tell(f)
		timer.Reset(every)
	}
}

func followed(host string, a watch.Answer, err error) (report.Level, string) {
	if err != nil {
		return report.Bad, unanswered(err)
	}
	text, l := fmt.Sprint(a.Status), report.OK
	if a.Final != nil && a.Final.Hostname() != host {
		text += " от " + a.Final.Hostname()
	}
	switch {
	case a.Guard != nil:
		l, text = report.Info, "защита "+a.Guard.Name+", сам сайт не виден"
	case a.Status >= 500:
		l = report.Bad
	case a.Status >= 400:
		l = report.Warn
	}
	return l, text
}

// unanswered: причина словами. Сам текст ошибки не показывается: в нем бывает кусок адреса с параметрами или чужого ответа,
// а отсюда он ушел бы в журнал и уведомление.
func unanswered(err error) string {
	var dns *net.DNSError
	var cert *tls.CertificateVerificationError
	var op *net.OpError
	switch {
	case inspect.TimedOut(err):
		return "нет ответа " + ui.Short(followWait)
	case errors.As(err, &dns) && dns.IsNotFound:
		return "имя не нашлось в DNS"
	case errors.As(err, &dns):
		return "DNS ответил ошибкой"
	case errors.As(err, &cert):
		return "сертификат не принят"
	case errors.Is(err, syscall.ECONNREFUSED):
		return "сервер отказал в соединении"
	case errors.Is(err, syscall.ENETUNREACH), errors.Is(err, syscall.EHOSTUNREACH):
		return "до сервера нет пути"
	case errors.Is(err, io.EOF), errors.Is(err, io.ErrUnexpectedEOF), errors.Is(err, syscall.ECONNRESET), errors.Is(err, syscall.EPIPE):
		return "сервер оборвал соединение"
	case strings.HasSuffix(err.Error(), "stopped after 10 redirects"):
		return "больше 10 переадресаций подряд"
	case errors.As(err, &op):
		return "соединиться не вышло"
	}
	return "ответ сервера не разобрать"
}

func (w follower) turned(f Followed, ev watch.Event, listed time.Time) error {
	now := f.Text
	tell := func(title, text string) {
		if w.notify != nil {
			go w.notify(title, text)
		}
	}
	if ev.To == watch.Up {
		now = "работает, " + now
		if ev.From == watch.Down {
			now += ", лежал " + ui.Duration(ev.Was)
			title := "Сайт снова открывается"
			if f.Level != report.OK {
				title = "Сайт снова отвечает: " + f.Text
			}
			tell(title, f.Host+", лежал "+ui.Duration(ev.Was))
		}
	} else {
		now = "лежит, " + now
		tell("Сайт не открывается", f.Host+": "+f.Text)
	}
	return history.AddIf(f.Host, listed, history.Event{Kind: history.Watch, From: w.from, Asked: f.Asked, At: ev.At,
		Items: []history.Item{{Name: "сайт", Level: f.Level, Text: now}}}, w.keep)
}
