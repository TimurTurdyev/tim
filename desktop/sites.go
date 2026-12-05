package main

import (
	"slices"
	"strings"
	"time"

	"github.com/TimurTurdyev/tim/internal/config"
	"github.com/TimurTurdyev/tim/internal/health"
	"github.com/TimurTurdyev/tim/internal/sites"
	"github.com/TimurTurdyev/tim/report"
)

// Группы списка сайтов по порядку на экране.
const (
	siteBad = iota
	siteWarn
	siteOK
	siteUnknown // еще ни разу не проверяли или ответили не на все
)

// site: строка списка сайтов и ее карточка.
type site struct {
	Name   string  `json:"name"`
	Mail   string  `json:"mail"` // домен, чью почту показывает проверка
	Group  int     `json:"group"`
	Busy   bool    `json:"busy"`
	At     int64   `json:"at"` // когда проверен, 0 - никогда
	Checks []check `json:"checks"`
}

type check struct {
	Name  string       `json:"name"`
	Level report.Level `json:"level"`
	Text  string       `json:"text"`
	Why   string       `json:"why,omitempty"`
	Fix   string       `json:"fix,omitempty"`
	At    int64        `json:"at,omitempty"` // когда получен ответ, если не вместе с остальными
	Retry *retry       `json:"retry,omitempty"`
	Part  bool         `json:"part,omitempty"` // прочитано не все
	// Unread: на что не ответили и прежнего ответа тоже нет.
	Unread string `json:"unread,omitempty"`
}

// unsure: по этой проверке нельзя сказать, что все хорошо. Срок домена многие зоны не отдают вовсе.
func (c check) unsure() bool { return c.Part || c.Level == report.Skip && c.Name != "домен" }

// retry: последний раз ответили не на все, недостающее - из прежнего ответа.
type retry struct {
	Unread string `json:"unread"`
	Since  int64  `json:"since"`
}

// siteOf: пустое at - сам сайт еще не проверяли, известно только то, что есть в r.
func siteOf(r health.Row, at time.Time) site {
	s := site{Name: r.Name, Mail: sites.MailDomain(r.Name), Group: siteUnknown}
	if !at.IsZero() {
		s.At, s.Group = at.UnixMilli(), siteOK
	}
	for _, c := range r.Checks {
		one := check{Name: c.Name, Level: c.Level, Text: c.Text, Why: strings.TrimPrefix(c.Detail, c.Name+": "), Fix: c.Fix, Unread: c.Unread}
		if !c.At.IsZero() {
			one.At = c.At.UnixMilli()
		}
		one.Part = c.Name == "почта" && c.Incomplete()
		if one.Part && !at.IsZero() {
			s.Group = siteUnknown
		}
		if c.Retry != nil {
			one.Retry = &retry{c.Retry.Unread, c.Retry.Since.UnixMilli()}
		}
		s.Checks = append(s.Checks, one)
	}
	// После одного разбора известна только часть проверок: о непроверенном молчать нельзя.
	if !at.IsZero() {
		for _, name := range []string{"сайт", "сертификат", "почта"} {
			if !slices.ContainsFunc(s.Checks, func(c check) bool { return c.Name == name }) {
				s.Checks = append(s.Checks, check{Name: name, Text: "-"})
				s.Group = siteUnknown
			}
		}
	}
	switch r.Level() {
	case report.Bad:
		s.Group = siteBad
	case report.Warn:
		s.Group = siteWarn
	}
	return s
}

// listSites: сайты из конфига с последней проверкой, в сеть не ходит. Конфиг читается заново: сайт могли добавить.
func (a *desk) listSites() []string {
	a.sitesMu.Lock()
	defer a.sitesMu.Unlock()
	cfg, err := config.Load()
	if err != nil {
		cfg = a.env.Cfg
	}
	hosts := sites.Hosts(cfg)
	list := make([]site, 0, len(hosts))
	for _, h := range hosts {
		r, at, _ := sites.Last(h)
		r.Name = h
		list = append(list, siteOf(r, at))
	}
	slices.SortFunc(list, func(x, y site) int { return strings.Compare(x.Name, y.Name) })
	news := sites.DomainAttention(cfg)
	a.change(func(v *view) {
		for i, s := range list {
			if j := slices.IndexFunc(v.Sites, func(o site) bool { return o.Name == s.Name }); j >= 0 {
				list[i].Busy = v.Sites[j].Busy
			}
		}
		v.Sites, v.SitesKnown, v.domainNews = list, true, news
	})
	return hosts
}

func (a *desk) isSite(name string) bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	return slices.ContainsFunc(a.view.Sites, func(s site) bool { return s.Name == name })
}

// loadSites проверяет все сайты или один названный.
func (a *desk) loadSites(only string) {
	hosts := a.listSites()
	if only != "" {
		hosts = slices.DeleteFunc(hosts, func(h string) bool { return h != only })
	}
	a.change(func(v *view) {
		// Сайт, который уже проверяется, второй раз не спрашивается.
		hosts = slices.DeleteFunc(hosts, func(h string) bool {
			i := slices.IndexFunc(v.Sites, func(s site) bool { return s.Name == h })
			if i < 0 || v.Sites[i].Busy {
				return true
			}
			v.Sites[i].Busy = true
			return false
		})
	})
	sites.Each(hosts, func(r health.Row) {
		a.sitesMu.Lock()
		defer a.sitesMu.Unlock()
		at := time.Now()
		if kept, was, ok := sites.Last(r.Name); ok {
			r, at = kept, was
		}
		a.change(func(v *view) {
			if i := slices.IndexFunc(v.Sites, func(s site) bool { return s.Name == r.Name }); i >= 0 {
				v.Sites[i] = siteOf(r, at)
			}
		})
	})
}
