package main

import (
	"slices"
	"strings"
	"time"

	"github.com/TimurTurdyev/tim/internal/servers"
	"github.com/TimurTurdyev/tim/report"
)

// Группы списка серверов по порядку на экране.
const (
	serverBad = iota
	serverWarn
	serverOK
	serverSilent
	serverUnknown // еще ни разу не опрашивали
)

// server: строка сводки и карточка. Доли в процентах, -1 - неизвестно.
type server struct {
	Name     string           `json:"name"`
	Group    int              `json:"group"`
	Busy     bool             `json:"busy"`
	At       int64            `json:"at"` // когда сняты данные, 0 - никогда
	Error    string           `json:"error,omitempty"`
	OS       string           `json:"os"`
	Uptime   int64            `json:"uptime"`
	Disk     int              `json:"disk"`
	Memory   int              `json:"memory"`
	Load     int              `json:"load"`
	Loads    [3]float64       `json:"loads"`
	MemUsed  int64            `json:"memUsed"`
	MemTotal int64            `json:"memTotal"`
	Disks    []volume         `json:"disks"`
	Findings []report.Finding `json:"findings"`
	News     []string         `json:"news"` // новое с прошлого раза, еще не отмеченное своим

	tried int64 // когда не ответил
}

type volume struct {
	Mount string `json:"mount"`
	Used  int64  `json:"used"`
	Size  int64  `json:"size"`
}

func serverOf(s servers.State, at time.Time) server {
	r := s.Report
	out := server{Name: s.Target, At: at.UnixMilli(), OS: r.OS, Uptime: int64(r.Uptime.Seconds()), Disk: -1, Memory: -1, Load: -1,
		Loads: r.Load, MemUsed: r.MemTotal - r.MemAvail, MemTotal: r.MemTotal, Group: serverOK}
	for _, d := range r.Disks {
		out.Disk = max(out.Disk, d.Pct)
		out.Disks = append(out.Disks, volume{d.Mount, d.Used, d.Size})
	}
	if r.MemTotal > 0 {
		out.Memory = int(out.MemUsed * 100 / r.MemTotal)
	}
	if r.Cores > 0 {
		out.Load = int(r.Load[0] * 100 / float64(r.Cores))
	}
	for _, f := range s.Findings {
		if f.Level != report.Skip {
			out.Findings = append(out.Findings, f.Finding())
		}
	}
	out.News = servers.News(s.Target)
	switch worst, _ := s.Summary(); worst {
	case report.Bad:
		out.Group = serverBad
	case report.Warn:
		out.Group = serverWarn
	}
	return out
}

// listServers: серверы из ~/.ssh/config с последними известными данными, на сами серверы не заходит.
func (a *desk) listServers() []servers.Server {
	targets := servers.Targets(a.env, nil)
	list := make([]server, 0, len(targets))
	for _, t := range targets {
		if s, at, ok := servers.Last(t); ok {
			s.Target = t.Alias
			list = append(list, serverOf(s, at))
			continue
		}
		list = append(list, server{Name: t.Alias, Group: serverUnknown, Disk: -1, Memory: -1, Load: -1})
	}
	slices.SortFunc(list, func(x, y server) int { return strings.Compare(x.Name, y.Name) })
	a.change(func(v *view) {
		for i, s := range list {
			j := slices.IndexFunc(v.Servers, func(o server) bool { return o.Name == s.Name })
			if j < 0 {
				continue
			}
			old := v.Servers[j]
			// Не ответивший остается таким, пока кто-нибудь не снял с него данные позже.
			if old.Group == serverSilent && s.At <= old.tried {
				list[i].Group, list[i].Error, list[i].tried = old.Group, old.Error, old.tried
			}
			list[i].Busy = old.Busy
		}
		v.Servers, v.ServersKnown = list, true
	})
	return targets
}

func (a *desk) loadServers() {
	if !a.serversBusy.CompareAndSwap(false, true) {
		return
	}
	defer a.serversBusy.Store(false)
	targets := a.listServers()
	a.change(func(v *view) {
		for i := range v.Servers {
			v.Servers[i].Busy = true
		}
	})
	servers.Each(targets, func(s servers.State) {
		var fresh server
		if s.Err == "" {
			fresh = serverOf(s, time.Now())
		}
		a.change(func(v *view) {
			i := slices.IndexFunc(v.Servers, func(o server) bool { return o.Name == s.Target })
			if i < 0 {
				return
			}
			if s.Err != "" { // прошлые данные остаются в карточке со своим временем
				v.Servers[i].Busy, v.Servers[i].Group, v.Servers[i].Error, v.Servers[i].tried = false, serverSilent, s.Err, now()
				return
			}
			v.Servers[i] = fresh
		})
	})
}
