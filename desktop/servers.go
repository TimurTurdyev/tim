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
	Tried    int64            `json:"tried,omitempty"` // когда не ответил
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

	login string // чьи это данные
}

type volume struct {
	Mount string `json:"mount"`
	Used  int64  `json:"used"`
	Size  int64  `json:"size"`
}

func serverOf(s servers.State, at time.Time, news []string) server {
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
	out.News = news
	switch worst, _ := s.Summary(); worst {
	case report.Bad:
		out.Group = serverBad
	case report.Warn:
		out.Group = serverWarn
	}
	return out
}

// listServers: серверы из ~/.ssh/config с последними известными данными, на сами серверы не заходит.
func (a *desk) listServers() {
	a.serversMu.Lock()
	defer a.serversMu.Unlock()
	targets := servers.List()
	list := make([]server, 0, len(targets))
	logins := map[string]string{}
	for _, t := range targets {
		logins[t.Alias] = t.Login
		if s, at, ok := t.Last(); ok {
			s.Target = t.Alias
			list = append(list, serverOf(s, at, t.News()))
			continue
		}
		list = append(list, server{Name: t.Alias, Group: serverUnknown, Disk: -1, Memory: -1, Load: -1})
	}
	for i := range list {
		list[i].login = logins[list[i].Name]
	}
	slices.SortFunc(list, func(x, y server) int { return strings.Compare(x.Name, y.Name) })
	a.change(func(v *view) {
		for i, s := range list {
			j := slices.IndexFunc(v.Servers, func(o server) bool { return o.Name == s.Name && o.login == s.login })
			if j < 0 {
				continue
			}
			old := v.Servers[j]
			if old.At > s.At { // пока читали кэш, пришел ответ новее
				list[i] = old
				continue
			}
			// Не ответивший остается таким, пока кто-нибудь не снял с него данные позже.
			if old.Group == serverSilent && s.At <= old.Tried {
				list[i].Group, list[i].Error, list[i].Tried = old.Group, old.Error, old.Tried
			}
			list[i].Busy = old.Busy
		}
		v.Servers, v.ServersKnown = list, true
	})
}

func (a *desk) loadServers() {
	if !a.serversBusy.CompareAndSwap(false, true) {
		return
	}
	defer a.serversBusy.Store(false)
	targets := servers.Targets(a.env, nil)
	a.listServers()
	a.change(func(v *view) {
		for i := range v.Servers {
			v.Servers[i].Busy = true
		}
	})
	servers.Each(targets, func(s servers.State) {
		a.putServer(s.Target, s.Login, s.Asked(), s.Err, true)
	})
}

// putServer показывает, чем ответил сервер: самое новое из кэша. Отказ оставляет прошлые данные со своим временем, а
// данные, снятые после вопроса, его отменяют. Ответ другого входа под тем же именем не показывается, login пуст - вход тот
// же, что в строке. round - это ответ общего обхода. Возвращает время данных.
func (a *desk) putServer(alias, login string, asked time.Time, why string, round bool) int64 {
	s, at, ok := servers.Last(servers.Server{Alias: alias})
	fresh := server{}
	if ok {
		s.Target = alias
		fresh = serverOf(s, at, servers.News(alias))
		fresh.login = s.Login
	}
	tried := asked.UnixMilli()
	a.change(func(v *view) {
		i := slices.IndexFunc(v.Servers, func(o server) bool { return o.Name == alias })
		if i < 0 {
			return
		}
		one := &v.Servers[i]
		busy := one.Busy && !round
		if ok && fresh.login == one.login && fresh.At >= one.At && (why == "" || fresh.At > tried) && fresh.At > one.Tried {
			*one = fresh
		} else if why != "" && (login == "" || login == one.login) && one.At <= tried {
			one.Group, one.Error, one.Tried = serverSilent, why, max(tried, one.Tried)
		}
		one.Busy = busy
	})
	return fresh.At
}
