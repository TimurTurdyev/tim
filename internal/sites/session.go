package sites

import (
	"context"
	"fmt"
	"slices"
	"sync"
	"time"

	"github.com/TimurTurdyev/tim/internal/history"
	"github.com/TimurTurdyev/tim/internal/watch"
	"github.com/TimurTurdyev/tim/report"
)

const (
	// tapeMax: сколько последних ответов помнит сеанс.
	tapeMax = 50
	// turnWait: как часто смотреть, не освободился ли сайт от другой проверки.
	turnWait = 200 * time.Millisecond
)

// answer: один ответ в ленте. turn - смена состояния, которая на нем случилась.
type answer struct {
	at    time.Time
	took  time.Duration
	level report.Level
	text  string
	turn  watch.State
	back  bool // поднялся после сбоя
}

// session: наблюдение за одним сайтом, пока открыта его страница. Имя не меняется, на диск ложатся только переходы.
type session struct {
	host string
	live *runners

	mu sync.Mutex
	now
}

// now: что видно на странице. Новый запуск начинает все заново.
type now struct {
	every   time.Duration
	run     int  // какой это запуск: ответ прежнего уже никому не нужен
	on      bool // следим
	stop    context.CancelFunc
	started time.Time
	ended   time.Time
	why     string // почему остановилось само
	asking  time.Time
	waiting bool // сайт занят другой проверкой
	saving  bool // ответ есть, переход пишется в историю
	next    time.Time
	last    Followed
	down    time.Time     // когда начался нынешний или последний сбой
	lay     time.Duration // сколько длился законченный сбой
	fails   int
	good    time.Time // последняя удача
	tape    []answer  // новые первыми
	lost    string    // переход, который не записался
}

func newSession(host string, l *runners) *session {
	return &session{host: host, live: l, now: now{every: FollowEvery[0]}}
}

// see: снимок для показа.
func (s *session) see() now {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := s.now
	out.tape = slices.Clone(s.tape)
	return out
}

func (s *session) pick(every time.Duration) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if !s.on {
		s.every = every
	}
}

// start начинает сеанс; уже идущий не трогает. Список читается в фоне, остановить можно и до этого.
func (s *session) start() {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.on {
		return
	}
	ctx, stop := context.WithCancel(context.Background())
	s.now = now{every: s.every, run: s.run + 1, on: true, stop: stop, started: time.Now()}
	go s.follow(ctx, s.run, s.every, s.started)
}

// halt останавливает сразу и никого не ждет: начатый запрос обрывается, его ответ не нужен. why пусто - остановил человек.
func (s *session) halt(why string) { s.end(s.see().run, why) }

func (s *session) end(run int, why string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if !s.on || s.run != run {
		return
	}
	s.on, s.why, s.ended, s.asking, s.waiting, s.saving = false, why, time.Now(), time.Time{}, false, false
	s.stop()
	s.live.leave(s)
}

// mine меняет сеанс, только если запуск run еще идет.
func (s *session) mine(run int, change func()) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if !s.on || s.run != run {
		return false
	}
	change()
	return true
}

func (s *session) follow(ctx context.Context, run int, every time.Duration, listed time.Time) {
	var poll *running
	// Список могли поправить и пока ждали очереди, и пока шел запрос, и пока ответ ждал замка журнала.
	keep := func() bool {
		if why := gone(s.host, listed); why != "" {
			s.end(run, why)
		}
		return ctx.Err() == nil
	}
	who := follower{from: history.CLI,
		ready: func() bool {
			if poll = s.turn(ctx, run, listed); poll == nil {
				return false
			}
			if !keep() {
				s.live.end(s.host, poll)
				return false
			}
			return true
		},
		keep: keep,
		asked: func() {
			s.live.end(s.host, poll)
			s.mine(run, func() { s.asking, s.saving = time.Time{}, true })
		},
	}
	who.follow(ctx, s.host, every, listed, func(f Followed) {
		s.mine(run, func() { s.take(f, every) })
	})
}

// turn ждет, пока сайт не проверяет никто другой, и занимает его на один запрос; nil - сеанс остановлен.
func (s *session) turn(ctx context.Context, run int, listed time.Time) *running {
	for {
		poll := &running{kind: history.Watch, since: listed, owner: s}
		// Под замком сеанса: остановка либо не даст занять сайт, либо тут же его освободит.
		free := false
		if !s.mine(run, func() {
			if free = s.live.begin(s.host, poll); free {
				s.asking, s.waiting = time.Now(), false
			} else {
				s.waiting = true
			}
		}) {
			return nil
		}
		if free {
			return poll
		}
		select {
		case <-ctx.Done():
			return nil
		case <-time.After(turnWait):
		}
	}
}

// take зовется под замком.
func (s *session) take(f Followed, every time.Duration) {
	a := answer{at: f.Asked, took: f.Took, level: f.Level, text: f.Text}
	if f.State != s.last.State {
		a.turn = f.State
		switch {
		case f.State == watch.Down:
			s.down, s.lay = f.Held, 0
		case s.last.State == watch.Down:
			s.lay, a.back = f.Held.Sub(s.down), true
		}
		s.lost = ""
		if f.Err != nil {
			s.lost = fmt.Sprintf("переход в %s не записан в историю: %s", f.Asked.Format("15:04:05"), f.Err)
		}
	}
	switch f.Level {
	case report.Bad:
		s.fails++
	case report.Info: // ответила защита, а не сайт
	default:
		s.good = f.Asked
	}
	s.last, s.saving, s.next = f, false, time.Now().Add(every)
	s.tape = slices.Insert(s.tape, 0, a)
	s.tape = s.tape[:min(len(s.tape), tapeMax)]
}

// gone: почему за сайтом больше не следить; пусто - он на месте и из списка с тех пор не уходил.
func gone(host string, listed time.Time) string {
	cfg, _, err := freshList()
	switch {
	case err != nil:
		return "список сайтов не прочитан"
	case !slices.Contains(Hosts(cfg), host) || history.Removed(host, listed):
		return "сайт убрали из списка"
	}
	return ""
}

// check: список мог поменяться между запросами, ждать следующего незачем.
func (s *session) check() {
	if n := s.see(); n.on {
		if why := gone(s.host, n.started); why != "" {
			s.end(n.run, why)
		}
	}
}
