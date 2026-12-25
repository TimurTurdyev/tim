package main

import (
	"cmp"
	"fmt"
	"maps"
	"slices"
	"strings"
	"time"
	"unicode"

	"github.com/TimurTurdyev/tim/internal/cache"
	"github.com/TimurTurdyev/tim/internal/health"
	"github.com/TimurTurdyev/tim/internal/machine"
	"github.com/TimurTurdyev/tim/internal/motd"
	"github.com/TimurTurdyev/tim/internal/paths"
	"github.com/TimurTurdyev/tim/report"
)

// Группы списка бед по порядку на экране. Число у значка - только первая.
const (
	troubleNow = iota
	troubleNote
	troubleMuted
)

// Откуда беда: по этому страница выбирает карточку.
const (
	fromMac    = "mac"
	fromPort   = "ports"
	fromSite   = "sites"
	fromDomain = "domain"
	fromServer = "servers"
	fromMod    = "mod"
)

// trouble: строка раздела "Сейчас". Ref - порт, сайт, сервер или мод, о котором она.
type trouble struct {
	ID      string       `json:"id"`
	Group   int          `json:"group"`
	Level   report.Level `json:"level"`
	From    string       `json:"from"`
	Ref     string       `json:"ref,omitempty"`
	Title   string       `json:"title"`
	Text    string       `json:"text"`
	Why     string       `json:"why,omitempty"`
	Fix     string       `json:"fix,omitempty"`
	Command string       `json:"command,omitempty"`
	Copies  []copyView   `json:"copies,omitempty"`

	sign string // что именно не так, без чисел: сменилось - скрытая беда возвращается
}

// mac: состояние этой машины. Нули - не узнали.
type mac struct {
	At       int64     `json:"at"`
	Disk     int       `json:"disk"`
	DiskFree int64     `json:"diskFree"`
	MemFree  int       `json:"memFree"`
	Troubles []trouble `json:"-"`
}

var macCommands = map[health.Trouble]string{health.DiskFull: "tim disk", health.Memory: "tim top", health.Bypass: "tim vpn", health.Guard: "tim vpn"}

func macOf(h health.Machine, hogs []report.Finding) mac {
	m := mac{At: now(), Disk: h.DiskPct, DiskFree: h.DiskFree, MemFree: h.MemFree}
	for _, w := range h.Warnings() {
		title, text, _ := strings.Cut(w.Text, ": ")
		level := report.Warn
		if w.Kind == health.DiskFull && h.DiskPct > 95 {
			level = report.Bad
		}
		m.Troubles = append(m.Troubles, trouble{ID: fmt.Sprintf("mac:%d", w.Kind), From: fromMac, Level: level,
			Title: title, Text: text, Why: w.Tail, Command: macCommands[w.Kind]})
	}
	for _, f := range hogs {
		m.Troubles = append(m.Troubles, trouble{ID: "mac:hog:" + f.Subject, From: fromMac, Level: f.Level,
			Title: "процесс", Text: f.Text, Why: f.Why, Command: f.Fix})
	}
	return m
}

func (a *desk) loadMac() {
	if !a.macBusy.CompareAndSwap(false, true) {
		return
	}
	defer a.macBusy.Store(false)
	m := macOf(motd.Troubles(a.env.Cfg), machine.HogFindings())
	if t, ok := copiesTrouble(a.updates.copies()); ok {
		m.Troubles = append(m.Troubles, t)
	}
	a.change(func(v *view) { v.Machine = m })
}

// collectTroubles сводит готовые находки разделов в один список, худшее сверху. Своих порогов здесь нет.
func collectTroubles(v *view, muted map[string]string) []trouble {
	var out []trouble
	add := func(t trouble, group int) {
		t.Group = group
		if t.Level == report.Bad {
			t.Group = troubleNow
		}
		t.sign = fmt.Sprintf("%d %s", t.Level, t.sign)
		if sign, ok := muted[t.ID]; ok && sign == t.sign {
			t.Group = troubleMuted
		}
		out = append(out, t)
	}
	for _, t := range v.Machine.Troubles {
		if t.Copies != nil {
			add(t, troubleNote)
		} else {
			add(t, troubleNow)
		}
	}
	for _, s := range v.Sites {
		t := trouble{ID: "site:" + s.Name, From: fromSite, Ref: s.Name, Title: s.Name}
		var words []string
		for _, c := range s.Checks {
			if c.Level < report.Warn {
				continue
			}
			t.Level = max(t.Level, c.Level)
			t.sign += fmt.Sprintf("%s %d;", c.Name, c.Level)
			if c.Part {
				c.Text += ", прочитано не все"
			}
			words = append(words, c.Name+": "+c.Text)
		}
		if len(words) == 0 {
			continue
		}
		t.Text = strings.Join(words, ", ")
		add(t, troubleNote)
	}
	for _, f := range v.domainNews {
		domain, text, _ := strings.Cut(f.Text, ": ")
		add(trouble{ID: "domain:" + domain, From: fromDomain, Level: f.Level, Title: domain, Text: text,
			Why: "Изменилось с прошлого раза и еще не отмечено своим", Command: "tim domain " + domain, sign: text}, troubleNote)
	}
	for _, s := range v.Servers {
		t := trouble{ID: "server:" + s.Name, From: fromServer, Ref: s.Name, Title: s.Name, Level: report.Warn}
		if s.Group == serverSilent {
			t.ID, t.Text = t.ID+":silent", "не отвечает"
			add(t, troubleNote)
			continue
		}
		words := slices.Clone(s.News)
		for _, f := range s.Findings {
			if f.Level >= report.Warn && !slices.Contains(words, f.Area) {
				words = append(words, f.Area)
			}
			t.Level = max(t.Level, f.Level)
		}
		if len(words) > 0 {
			t.Text = strings.Join(words, ", ")
			t.sign = t.Text
			add(t, troubleNote)
		}
	}
	for _, p := range v.Ports {
		if p.Group == portForgotten {
			add(trouble{ID: "port:" + p.ID, From: fromPort, Ref: p.ID, Level: report.Warn, Title: p.Project,
				Text: fmt.Sprintf("порт %d, похоже, забыт", p.Ports[0])}, troubleNow)
		}
	}
	for _, m := range v.Mods {
		for _, t := range modTroubles(m) {
			add(t, troubleNote)
		}
	}
	slices.SortStableFunc(out, func(x, y trouble) int {
		return cmp.Or(cmp.Compare(x.Group, y.Group), cmp.Compare(y.Level, x.Level))
	})
	return out
}

// modTroubles: находки мода, а если их нет - его вывод целиком.
func modTroubles(m *mod) []trouble {
	base := trouble{From: fromMod, Ref: m.Name, Title: m.Title}
	if m.Error != "" {
		base.ID, base.Level, base.Text, base.Why = "mod:"+m.Name+":error", report.Warn, "мод не сработал", m.Error
		return []trouble{base}
	}
	var out []trouble
	for _, f := range m.findings {
		if f.Level < report.Warn {
			continue
		}
		t := base
		t.Level, t.Text, t.Why, t.Fix = f.Level, f.Text, f.Why, f.Fix
		if f.Area != "" {
			t.Text = f.Area + ": " + f.Text
		}
		t.ID = "mod:" + m.Name + ":" + cmp.Or(strings.TrimSpace(f.Area+" "+f.Subject), noDigits(f.Text))
		for n := 2; slices.ContainsFunc(out, func(o trouble) bool { return o.ID == t.ID }); n++ {
			t.ID = fmt.Sprintf("mod:%s:%s:%d", m.Name, noDigits(f.Text), n)
		}
		out = append(out, t)
	}
	if len(out) == 0 && m.verdict.Level >= report.Warn {
		base.ID, base.Level, base.Text = "mod:"+m.Name+":verdict", m.verdict.Level, m.verdict.Text
		out = append(out, base)
	}
	return out
}

func noDigits(s string) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsDigit(r) {
			return -1
		}
		return r
	}, s)
}

// healed: скрытые беды, которых больше нет. Случится снова - покажется заново. Источник, который еще не
// прочитан или молчит, ничего не доказывает.
func healed(v *view, muted map[string]string, list []trouble) []string {
	known := func(id string) bool {
		kind, rest, _ := strings.Cut(id, ":")
		switch kind {
		case "mac":
			return v.Machine.At > 0
		case "port":
			return v.PortsAt > 0
		case "site", "domain":
			return v.SitesKnown
		case "server":
			name, silent := strings.CutSuffix(rest, ":silent")
			i := slices.IndexFunc(v.Servers, func(s server) bool { return s.Name == name })
			if i < 0 {
				return v.ServersKnown
			}
			// Молчание проходит только с ответом: после перезапуска о нем еще ничего не известно.
			return v.Servers[i].Group != serverSilent && (!silent || v.Servers[i].At > v.started)
		}
		name, _, _ := strings.Cut(rest, ":")
		i := slices.IndexFunc(v.Mods, func(m *mod) bool { return m.Name == name })
		return i >= 0 && v.Mods[i].At > 0 && (v.Mods[i].Error == "" || strings.HasSuffix(id, ":error"))
	}
	var out []string
	for id, sign := range muted {
		if known(id) && !slices.ContainsFunc(list, func(t trouble) bool { return t.ID == id && t.sign == sign }) {
			out = append(out, id)
		}
	}
	return out
}

func mutedPath() string { return cache.Path(paths.State("window"), "muted") }

func loadMuted() map[string]string {
	e, ok := cache.Load[map[string]string](mutedPath())
	if !ok || e.Value == nil {
		return map[string]string{}
	}
	return e.Value
}

// mute скрывает беду, пока она не изменится, или возвращает скрытую.
func (a *desk) mute(id string, on bool) {
	a.change(func(v *view) {
		i := slices.IndexFunc(v.Troubles, func(t trouble) bool { return t.ID == id })
		if i < 0 {
			return
		}
		if delete(a.muted, id); on {
			a.muted[id] = v.Troubles[i].sign
		}
		a.mutedDirty = true
	})
}

// judge пересчитывает беды и итог; зовется под замком. Возвращает скрытое, если его пора записать.
func (a *desk) judge() map[string]string {
	v := &a.view
	v.Troubles = collectTroubles(v, a.muted)
	for _, id := range healed(v, a.muted, v.Troubles) {
		delete(a.muted, id)
		a.mutedDirty = true
	}
	v.Summary = summaryOf(v, time.Now())
	if !a.mutedDirty {
		return nil
	}
	a.mutedDirty = false
	return maps.Clone(a.muted)
}

// follow подхватывает то, что проверили без окна: tim check по расписанию, tim server в терминале.
func (a *desk) follow() {
	for {
		_, _ = a.listSites()
		a.listServers()
		a.listDisk()
		time.Sleep(savedTick)
	}
}
