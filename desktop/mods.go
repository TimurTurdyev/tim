package main

import (
	"encoding/json"
	"os"
	"slices"
	"strings"
	"time"

	"github.com/TimurTurdyev/tim/internal/ext"
	"github.com/TimurTurdyev/tim/internal/runner"
	"github.com/TimurTurdyev/tim/internal/ui"
	"github.com/TimurTurdyev/tim/report"
)

const (
	stepLimit  = 2 * time.Minute
	modsHidden = 10 * time.Minute
)

// mod: страница мода. После сбоя Report остается прошлым, а Error говорит, что случилось.
type mod struct {
	Name   string          `json:"name"`
	Title  string          `json:"title"`
	Icon   string          `json:"icon"`
	Path   string          `json:"path"`
	Report json.RawMessage `json:"report,omitempty"`
	Error  string          `json:"error,omitempty"`
	At     int64           `json:"at"`

	src   ext.Mod
	ran   time.Time
	busy  bool
	steps []report.Next

	verdict  report.Verdict
	findings []report.Finding
}

// tickMods: новые, измененные и удаленные файлы и те моды, которым пора обновиться.
func (a *desk) tickMods(shown bool) {
	found := ext.Mods()
	a.mu.Lock()
	old := a.view.Mods
	list := make([]*mod, 0, len(found))
	changed := len(found) != len(old)
	for _, m := range found {
		i := slices.IndexFunc(old, func(o *mod) bool { return o.Path == m.Path })
		switch {
		case i < 0:
			list, changed = append(list, &mod{Name: m.Name, Title: m.Title, Icon: m.Icon, Path: m.Path, Error: m.Problem, src: m}), true
		case !old[i].src.Changed.Equal(m.Changed):
			next := &mod{Name: m.Name, Title: m.Title, Icon: m.Icon, Path: m.Path, Report: old[i].Report, At: old[i].At, src: m,
				steps: old[i].steps, verdict: old[i].verdict, findings: old[i].findings}
			list, changed = append(list, next), true
		default:
			list = append(list, old[i])
		}
	}
	var due []*mod
	for _, m := range list {
		every := m.src.Every
		if !shown { // беда из мода нужна и значку, но без окна можно пореже
			every = max(every, modsHidden)
		}
		if !m.busy && (m.ran.IsZero() || time.Since(m.ran) >= every) {
			due = append(due, m)
		}
	}
	a.mu.Unlock()
	if changed {
		a.change(func(v *view) { v.Mods = list })
	}
	for _, m := range due {
		go a.loadMod(m)
	}
}

func (a *desk) loadMod(m *mod) {
	a.mu.Lock()
	busy := m.busy
	m.busy = true
	a.mu.Unlock()
	if busy {
		return
	}
	r, raw, err := m.src.Load()
	a.change(func(*view) {
		m.busy, m.ran, m.Error = false, time.Now(), m.src.Problem
		if err != nil {
			m.Error = err.Error()
			return
		}
		m.Report, m.At, m.steps, m.verdict, m.findings = raw, now(), nil, r.Verdict, nil
		for _, b := range r.Blocks {
			switch b := b.(type) {
			case report.Next:
				m.steps = append(m.steps, b)
			case report.Findings:
				m.findings = append(m.findings, b...)
			}
		}
	})
}

func (a *desk) mod(name string) *mod {
	a.mu.Lock()
	defer a.mu.Unlock()
	if i := slices.IndexFunc(a.view.Mods, func(m *mod) bool { return m.Name == name }); i >= 0 {
		return a.view.Mods[i]
	}
	return nil
}

// runStep: шаг мода по номеру блока next и номеру в нем. Команда берется из отчета, а не со страницы,
// и выполняется, только если человек видел именно ее.
func (a *desk) runStep(name string, block, step int, seen string) {
	m := a.mod(name)
	if m == nil {
		return
	}
	a.mu.Lock()
	command := ""
	if block >= 0 && block < len(m.steps) && step >= 0 && step < len(m.steps[block]) {
		command = m.steps[block][step].Command
	}
	a.mu.Unlock()
	if command == "" || command != seen {
		a.say("Отчет обновился, нажми еще раз")
		return
	}
	a.say("Выполняю...")
	out, err := runner.Capture(stepLimit, ext.Dir(), []string{"NO_COLOR=1"}, "/bin/sh", "-c", command)
	out = strings.TrimSpace(ui.StripANSI(out))
	switch {
	case err != nil:
		a.result("Не вышло: "+command, strings.TrimSpace(err.Error()+"\n"+out))
	case out != "":
		a.result(command, out)
	default:
		a.say("Готово")
	}
	a.loadMod(m)
}

func ensureModsDir() string {
	_ = os.MkdirAll(ext.Dir(), 0o755)
	return ext.Dir()
}
