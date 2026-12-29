package main

import (
	"context"
	"maps"
	"slices"
	"time"

	"github.com/TimurTurdyev/tim/internal/history"
	"github.com/TimurTurdyev/tim/internal/reach"
	"github.com/TimurTurdyev/tim/internal/sites"
	"github.com/TimurTurdyev/tim/report"
)

// probe: проверка сайта по шагам, которая идет сейчас.
type probe struct {
	started int64
	steps   []reach.Step
	stop    context.CancelFunc
}

// stepsView: последняя проверка по шагам, а пока идет новая - она.
type stepsView struct {
	Busy     bool         `json:"busy"`
	Started  int64        `json:"started"`
	Ended    int64        `json:"ended,omitempty"`
	List     []step       `json:"list"`
	Stop     string       `json:"stop,omitempty"` // имя шага, на котором остановилось
	Level    report.Level `json:"level"`
	Text     string       `json:"text,omitempty"`
	Fix      string       `json:"fix,omitempty"`
	Tunnel   bool         `json:"tunnel,omitempty"`
	Redirect string       `json:"redirect,omitempty"`
	Proxy    bool         `json:"proxy,omitempty"`
	Caveats  []string     `json:"caveats,omitempty"` // чего проверка не доказывает

	open *opened // чем кончилась последняя законченная, даже если уже идет новая
}

type step struct {
	ID    string       `json:"id"`
	Name  string       `json:"name"`
	State string       `json:"state"`
	Level report.Level `json:"level"`
	Text  string       `json:"text,omitempty"`
	Note  string       `json:"note,omitempty"`
	Rule  string       `json:"rule,omitempty"`
	At    int64        `json:"at,omitempty"`
	Was   *was         `json:"was,omitempty"`
}

// was: прошлый удачный ответ этого шага.
type was struct {
	Text string `json:"text"`
	At   int64  `json:"at"`
}

// stepsOf: что показать в карточке. Незаконченная проверка стоит вместо прежней, прежние ответы - рядом с шагами.
func (a *desk) stepsOf(host string) *stepsView {
	last, good := sites.LastSteps(host)
	a.mu.Lock()
	defer a.mu.Unlock()
	out := &stepsView{open: ofSteps(last)}
	var list []reach.Step
	switch p := a.probes[host]; {
	case p != nil:
		out.Busy, out.Started = true, p.started
		list = p.steps
	case last == nil:
		return nil
	default:
		out.Started, out.Ended, out.Level, out.Text, out.Fix = millis(last.Started), millis(last.Ended), last.Level, stepsSummary(last), last.Fix
		out.Redirect, out.Proxy, out.Tunnel = last.Redirect, last.Proxy, last.Way != nil && last.Way.Tunnel
		out.Caveats = last.Caveats()
		if last.Stop != "" {
			out.Stop = last.Step(last.Stop).Name
		}
		list = last.Steps
	}
	for _, s := range list {
		one := step{s.ID, s.Name, s.State, s.Level, s.Text, s.Note, s.Rule, millis(s.At), nil}
		if old, ok := good[s.ID]; ok && s.State != reach.Done {
			one.Was = &was{old.Text, millis(old.At)}
		}
		out.List = append(out.List, one)
	}
	return out
}

func stepsSummary(r *reach.Result) string {
	if http := r.Step(reach.HTTP); r.Level == report.OK && r.Redirect == "" && http.State == reach.Done {
		return "Сайт ответил. HTTP " + http.Text
	}
	return r.Text
}

// ofSteps: проверка с прокси и остановленная о сайте ничего не сказали.
func ofSteps(r *reach.Result) *opened {
	if r == nil || r.Level == report.Skip {
		return nil
	}
	o := &opened{Level: r.Level, Text: r.Text, Brief: r.Brief, At: millis(r.Ended), From: history.Steps, asked: millis(r.Started), TLS: r.Stop == reach.TLS}
	if r.Stop == "" {
		o.Text, o.Brief = r.Brief, ""
	}
	return o
}

func (a *desk) runSteps(host string) {
	since := time.Now()
	cfg, err := a.readConfig()
	if err != nil {
		a.say("Проверка не начата: список сайтов не прочитан")
		return
	}
	if !slices.Contains(sites.Hosts(cfg), host) {
		a.say("Проверка не начата: сайта уже нет в списке")
		return
	}
	ctx, stop := context.WithCancel(context.Background())
	defer stop()
	p := &probe{started: now(), steps: reach.Blank(), stop: stop}
	a.mu.Lock()
	busy := a.probes[host] != nil
	if !busy {
		a.probes[host] = p
	}
	a.mu.Unlock()
	if busy {
		return
	}
	a.showSite(host, 0)
	result, err := sites.Steps(ctx, cfg, since, host, history.App, func(s reach.Step) {
		a.mu.Lock()
		mine := a.probes[host] == p
		if i := slices.IndexFunc(p.steps, func(o reach.Step) bool { return o.ID == s.ID }); i >= 0 {
			p.steps[i] = s
		}
		a.mu.Unlock()
		if mine {
			a.showSite(host, 0)
		}
	})
	a.mu.Lock()
	mine := a.probes[host] == p
	if mine {
		delete(a.probes, host)
	}
	a.mu.Unlock()
	if mine {
		a.showSite(host, 0)
		if err != nil {
			a.unsaved(err)
		} else if !result.Canceled {
			a.say(host + " - " + stepsSummary(result))
		}
	}
}

// stopSteps снимает проверку сразу: ее последние ответы карточке уже не нужны, прежний итог возвращается.
func (a *desk) stopSteps(host string) {
	a.mu.Lock()
	p := a.probes[host]
	delete(a.probes, host)
	a.mu.Unlock()
	if p != nil {
		p.stop()
		a.showSite(host, 0)
		a.say(host + ": проверка по шагам остановлена")
	}
}

// dropGone останавливает все, что касается убранных из списка сайтов; зовется под замком.
func (a *desk) dropGone(hosts []string) {
	for h, p := range a.probes {
		if !slices.Contains(hosts, h) {
			p.stop()
			delete(a.probes, h)
		}
	}
	for h, f := range a.follows {
		if !slices.Contains(hosts, h) {
			f.stop()
			delete(a.follows, h)
		}
	}
	maps.DeleteFunc(a.watched, func(h string, _ *opened) bool { return !slices.Contains(hosts, h) })
}

func millis(t time.Time) int64 {
	if t.IsZero() {
		return 0
	}
	return t.UnixMilli()
}
