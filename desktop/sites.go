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
	siteUnknown // еще ни разу не проверяли
)

// site: строка списка сайтов и ее карточка.
type site struct {
	Name   string  `json:"name"`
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
}

func siteOf(r health.Row, at time.Time) site {
	s := site{Name: r.Name, At: at.UnixMilli(), Group: siteOK}
	for _, c := range r.Checks {
		s.Checks = append(s.Checks, check{c.Name, c.Level, c.Text, strings.TrimPrefix(c.Detail, c.Name+": "), c.Fix})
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
	cfg, err := config.Load()
	if err != nil {
		cfg = a.env.Cfg
	}
	hosts := sites.Hosts(cfg)
	list := make([]site, 0, len(hosts))
	for _, h := range hosts {
		if r, at, ok := sites.Last(h); ok {
			list = append(list, siteOf(r, at))
			continue
		}
		list = append(list, site{Name: h, Group: siteUnknown})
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
		a.change(func(v *view) {
			if i := slices.IndexFunc(v.Sites, func(s site) bool { return s.Name == r.Name }); i >= 0 {
				v.Sites[i] = siteOf(r, time.Now())
			}
		})
	})
}
