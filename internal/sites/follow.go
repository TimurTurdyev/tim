package sites

import (
	"context"
	"fmt"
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

// Follow опрашивает сайт, пока не отменен ctx. Следующий запрос ждет ответа на прошлый и еще every, поэтому за сон
// компьютера ничего не копится. В журнал и уведомления идут только смены состояния. listed - когда прочитан список.
func Follow(ctx context.Context, host string, every time.Duration, listed time.Time, tell func(Followed)) {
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
		asked := time.Now()
		a, err := watch.Ask(ctx, client, "https://"+host+"/")
		if ctx.Err() != nil {
			return
		}
		f.Asked, f.Took, f.Err = asked, time.Since(asked), nil
		f.Count++
		f.Level, f.Text = followed(host, a, err)
		if ev, changed := tr.Observe(err == nil && a.OK(), time.Now()); changed {
			f.State, f.Held = ev.To, ev.At
			f.Err = f.turned(ev, listed)
		}
		tell(f)
		timer.Reset(every)
	}
}

func followed(host string, a watch.Answer, err error) (report.Level, string) {
	if inspect.TimedOut(err) {
		return report.Bad, "нет ответа " + ui.Short(followWait)
	}
	if err != nil {
		return report.Bad, ui.Plain(ui.ShortErr(err))
	}
	text, l := fmt.Sprint(a.Status), report.OK
	if a.Final != nil && a.Final.Hostname() != host {
		text += " от " + a.Final.Hostname()
	}
	switch {
	case a.Status >= 500:
		l = report.Bad
	case a.Status >= 400:
		l = report.Warn
	}
	return l, text
}

func (f Followed) turned(ev watch.Event, listed time.Time) error {
	now := f.Text
	if ev.To == watch.Up {
		now = "работает, " + now
		if ev.From == watch.Down {
			now += ", лежал " + ui.Duration(ev.Was)
			go schedule.Notify("Сайт снова открывается", f.Host+", лежал "+ui.Duration(ev.Was))
		}
	} else {
		now = "лежит, " + now
		go schedule.Notify("Сайт не открывается", f.Host+": "+f.Text)
	}
	return history.Add(f.Host, listed, history.Event{Kind: history.Watch, From: history.App, Asked: f.Asked, At: ev.At,
		Items: []history.Item{{Name: "сайт", Level: f.Level, Text: now}}})
}
