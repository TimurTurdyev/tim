package health

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"time"

	"github.com/TimurTurdyev/tim/internal/cache"
	"github.com/TimurTurdyev/tim/internal/history"
	"github.com/TimurTurdyev/tim/internal/inspect"
	"github.com/TimurTurdyev/tim/internal/level"
	"github.com/TimurTurdyev/tim/internal/paths"
	"github.com/TimurTurdyev/tim/internal/runner"
	"github.com/TimurTurdyev/tim/report"
)

// Кэш проверок: последняя проверка каждого сайта и сервера с её временем. Пишут check и экран Сайтов;
// читают ВНИМАНИЕ на главном, бейджи разделов и Сайты, чтобы открываться сразу, а не ждать сети.

// StaleAfter: проверка старше суток показывается янтарной давностью - её пора повторить.
const StaleAfter = 24 * time.Hour

// again - что делать с проверкой, на которую ответили не полностью.
const again = "DNS ответил не на все, проверь еще раз"

// Saved: проверка из кэша и когда она была.
type Saved struct {
	Row
	At time.Time
}

// together: ответы, полученные с такой разницей, - одна проверка.
const together = 2 * time.Minute

// Shown: проверки для показа. Время стоит только у тех, что получены отдельно от записи, а по неполному ответу
// исправлять ничего не советуют: полный мог бы его отменить.
func (s Saved) Shown() Row {
	r := Row{Name: s.Name, Checks: slices.Clone(s.Checks)}
	for i := range r.Checks {
		c := &r.Checks[i]
		if s.At.Sub(c.At).Abs() <= together {
			c.At = time.Time{}
		}
		if c.Retry != nil && c.Level >= level.Warn {
			c.Fix = again
		}
	}
	return r
}

func (s Saved) since(c Check) time.Time {
	if c.At.IsZero() {
		return s.At
	}
	return c.At
}

// lock: запись читается, дополняется и пишется целиком, а пишут ее окно и tim из терминала или по расписанию.
func lock() (unlock func()) { return cache.Lock(checksDir()) }

func checksDir() string { return paths.State("checks") }

// Stamp: когда проверки последний раз записывали.
func Stamp() time.Time {
	st, err := os.Stat(checksDir())
	if err != nil {
		return time.Time{}
	}
	return st.ModTime()
}

// Forget: сайт убран из списка, ответы на уже заданные вопросы о нем не запоминать. more - другие папки с ответами,
// которые пишут под своим замком.
func Forget(name string, more ...string) error {
	return history.Remove(name, append([]string{checksDir()}, more...)...)
}

// SaveRows запоминает проверки; в dry-run ничего не пишет. Несделанная проверка оставляет прежний
// ответ, а проверки, которых в строке больше нет (git, секреты), из кэша уходят.
func SaveRows(rows []Row) { _ = SaveRowsSince(rows, time.Time{}) }

// SaveRowsSince: то же для сайтов из списка, прочитанного в since: убранный после этого не записывается.
func SaveRowsSince(rows []Row, since time.Time) (err error) {
	if runner.DryRun {
		return nil
	}
	defer lock()()
	for _, r := range rows {
		if history.Removed(r.Name, since) {
			continue
		}
		if old, ok := SavedRow(r.Name); ok {
			r = merge(old, r)
		}
		// Давность записи - давность ответа самого сайта: он мог остаться прежним, и свежим от записи не становится.
		at := r.asked()
		if at.IsZero() {
			at = time.Now()
		}
		err = errors.Join(err, cache.StoreAt(cache.Path(checksDir(), r.Name), r, 0o644, at))
	}
	return err
}

// asked: когда спросили сам сайт; у серверов и прежних записей времени нет.
func (r Row) asked() time.Time { return r.Get("сайт").At }

func merge(old Saved, fresh Row) Row {
	out := Row{Name: fresh.Name}
	for _, c := range fresh.Checks {
		out.Checks = append(out.Checks, old.better(c))
	}
	return out
}

// better: новый ответ или прежний. Проверки могут завершиться не в том порядке, в каком начаты, поэтому решает время
// вопроса, а у почты - у каждой части свое.
func (s Saved) better(c Check) Check {
	prev := s.Get(c.Name)
	kept := prev
	kept.At = s.since(prev)
	late := !c.At.IsZero() && kept.At.After(c.At)
	switch {
	case c.At.IsZero() || len(c.Parts) == 0:
		if prev.Level != level.Skip && (late || c.Level == level.Skip) {
			return kept
		}
		return c
	case len(prev.Parts) > 0:
		return join(prev, c)
	case prev.Level == level.Skip:
		return c
	case late:
		return kept
	}
	// Запись прежней версии: частей в ней нет, а сбой она могла принять за "записи нет". Любой новый ответ вернее.
	if !slices.ContainsFunc(c.Parts, func(p inspect.Part) bool { return p.Level != level.Skip }) {
		if kept.Retry == nil || c.At.After(kept.Retry.At) {
			kept.Retry = &Retry{Unread: c.Unread, Since: kept.At, At: c.At}
		}
		return kept
	}
	if prev.Retry != nil {
		missed := c
		missed.Parts = nil
		for _, p := range c.Parts {
			missed.Parts = append(missed.Parts, inspect.Part{Name: p.Name, Level: level.Skip, Miss: prev.Retry.At})
		}
		return join(missed, c)
	}
	return c
}

// join: у каждой части самый новый ответ и самая новая неудача. От порядка a и b зависит только порядок частей.
func join(a, b Check) Check {
	parts := slices.Clone(b.Parts)
	for i, p := range parts {
		j := slices.IndexFunc(a.Parts, func(o inspect.Part) bool { return o.Name == p.Name })
		if j < 0 {
			continue
		}
		o := a.Parts[j]
		miss := p.Miss
		if o.Miss.After(miss) {
			miss = o.Miss
		}
		if o.At.After(p.At) {
			p = o
		}
		p.Miss = miss
		parts[i] = p
	}
	out := mailOfParts(parts)
	switch {
	case out.At.IsZero():
		out.At = b.At
	case out.Level < level.Warn:
	case out.Incomplete():
		out.Fix = again
	case a.At.After(b.At): // полный итог дает только последняя проверка, ее и совет
		out.Fix = a.Fix
	default:
		out.Fix = b.Fix
	}
	return out
}

// SaveCheck запоминает одну проверку, сделанную отдельно: остальные и их давность не меняются. Возвращает то, что
// теперь записано: более новый прежний ответ остается. asked - когда спросили: у ответа из кэша реестра время свое.
func SaveCheck(name string, c Check, asked time.Time) Check {
	if runner.DryRun || c.At.IsZero() {
		return c
	}
	defer lock()()
	if history.Removed(name, asked) {
		return c
	}
	path := cache.Path(checksDir(), name)
	old, ok := SavedRow(name)
	if !ok {
		_ = cache.StoreAt(path, Row{Name: name, Checks: []Check{c}}, 0o644, c.At)
		return c
	}
	row := Row{Name: old.Name, Checks: slices.Clone(old.Checks)}
	if i := slices.IndexFunc(row.Checks, func(o Check) bool { return o.Name == c.Name }); i >= 0 {
		c = old.better(c)
		row.Checks[i] = c
	} else {
		row.Checks = append(row.Checks, c)
	}
	_ = cache.StoreAt(path, row, 0o644, old.At)
	return c
}

// SavedRow: последняя проверка сайта или сервера.
func SavedRow(name string) (Saved, bool) {
	e, ok := cache.Load[Row](cache.Path(checksDir(), name))
	if !ok {
		return Saved{}, false
	}
	return Saved{Row: e.Value, At: e.Fetched}, true
}

// SavedRows: все запомненные проверки.
func SavedRows() []Saved {
	files, _ := os.ReadDir(checksDir())
	var out []Saved
	for _, f := range files {
		if filepath.Ext(f.Name()) != ".json" {
			continue
		}
		if e, ok := cache.Load[Row](filepath.Join(checksDir(), f.Name())); ok {
			out = append(out, Saved{Row: e.Value, At: e.Fetched})
		}
	}
	return out
}

// Alert: беда для группы ВНИМАНИЕ главного экрана - уровень и текст "<объект>: <что>". Это та же
// находка, что у всех отчётов; старый кэш с ключами Level и Text читается: JSON не смотрит на регистр.
type Alert = report.Finding
