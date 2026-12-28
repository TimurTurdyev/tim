package main

import (
	"context"
	"slices"
	"strconv"
	"time"

	"github.com/TimurTurdyev/tim/internal/history"
	"github.com/TimurTurdyev/tim/internal/sites"
	"github.com/TimurTurdyev/tim/internal/watch"
	"github.com/TimurTurdyev/tim/report"
)

// follow: наблюдение за одним сайтом. Живет, пока открыта программа, спрятанное окно ему не мешает.
type follow struct {
	last sites.Followed
	stop context.CancelFunc
}

type followView struct {
	Every   int    `json:"every"` // секунды
	Started int64  `json:"started"`
	Asked   int64  `json:"asked,omitempty"`
	Text    string `json:"text,omitempty"`
	State   string `json:"state,omitempty"` // up или down, пусто - еще не ясно
	Held    int64  `json:"held,omitempty"`
	Count   int    `json:"count"`
	Hidden  bool   `json:"hidden,omitempty"` // вместо сайта ответила его защита

	open *opened
}

// followOf зовется под замком.
func (a *desk) followOf(host string) *followView {
	f := a.follows[host]
	if f == nil {
		return nil
	}
	s := f.last
	out := &followView{Every: int(s.Every.Seconds()), Started: millis(s.Since), Asked: millis(s.Asked), Text: s.Text, Held: millis(s.Held), Count: s.Count, Hidden: s.Level == report.Info}
	switch s.State {
	case watch.Up:
		out.State = "up"
	case watch.Down:
		out.State = "down"
	}
	if s.Count > 0 {
		out.open = &opened{Level: s.Level, Text: s.Text, At: out.Asked, From: history.Watch, asked: out.Asked}
	}
	return out
}

func (a *desk) startFollow(host, seconds string) {
	n, _ := strconv.Atoi(seconds)
	every := time.Duration(n) * time.Second
	listed := time.Now()
	cfg, err := a.readConfig()
	if err != nil {
		a.say("Наблюдение не начато: список сайтов не прочитан")
		return
	}
	if !slices.Contains(sites.FollowEvery, every) || !slices.Contains(sites.Hosts(cfg), host) {
		return
	}
	ctx, stop := context.WithCancel(context.Background())
	f := &follow{sites.Followed{Host: host, Every: every, Since: time.Now()}, stop}
	a.mu.Lock()
	old := a.follows[host]
	if old != nil && old.last.Every == every {
		a.mu.Unlock()
		stop()
		return
	}
	a.follows[host] = f
	a.mu.Unlock()
	if old != nil {
		old.stop()
	}
	a.showSite(host, 0)
	go sites.Follow(ctx, host, every, listed, func(now sites.Followed) {
		a.mu.Lock()
		mine := a.follows[host] == f
		if mine {
			f.last = now
		}
		a.mu.Unlock()
		if mine {
			a.showSite(host, 0)
			a.unsaved(now.Err)
		}
	})
}

func (a *desk) stopFollow(host string) {
	a.mu.Lock()
	f, seen := a.follows[host], a.followOf(host)
	if seen != nil && seen.open != nil {
		a.watched[host] = seen.open
	}
	delete(a.follows, host)
	a.mu.Unlock()
	if f != nil {
		f.stop()
		a.showSite(host, 0)
	}
}

// haltSites: программа закрывается, новых запросов больше не будет.
func (a *desk) haltSites() {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.dropGone(nil)
}
