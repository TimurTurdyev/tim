package health

import (
	"os"
	"path/filepath"
	"slices"
	"syscall"
	"time"

	"github.com/TimurTurdyev/tim/internal/cache"
	"github.com/TimurTurdyev/tim/internal/level"
	"github.com/TimurTurdyev/tim/internal/paths"
	"github.com/TimurTurdyev/tim/internal/runner"
	"github.com/TimurTurdyev/tim/report"
)

// Кэш проверок: последняя проверка каждого сайта и сервера с её временем. Пишут check и экран Сайтов;
// читают ВНИМАНИЕ на главном, бейджи разделов и Сайты, чтобы открываться сразу, а не ждать сети.

// StaleAfter: проверка старше суток показывается янтарной давностью - её пора повторить.
const StaleAfter = 24 * time.Hour

// Saved: проверка из кэша и когда она была.
type Saved struct {
	Row
	At time.Time
}

// together: ответы, полученные с такой разницей, - одна проверка.
const together = 2 * time.Minute

// Shown: проверки для показа. Время стоит только у тех, что получены отдельно от записи, а прежний ответ назван
// прежним и ничего исправлять не советует: новый мог бы его отменить.
func (s Saved) Shown() Row {
	r := Row{Name: s.Name, Checks: slices.Clone(s.Checks)}
	for i := range r.Checks {
		c := &r.Checks[i]
		if s.At.Sub(c.At).Abs() <= together {
			c.At = time.Time{}
		}
		if c.Retry != nil && c.Level >= level.Warn {
			c.Detail += " (прежний ответ, новый неполный)"
			c.Fix = "DNS ответил не на все, проверь еще раз"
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
func lock() (unlock func()) {
	_ = os.MkdirAll(checksDir(), 0o755)
	f, err := os.OpenFile(filepath.Join(checksDir(), ".lock"), os.O_CREATE|os.O_RDONLY, 0o644)
	if err != nil {
		return func() {}
	}
	_ = syscall.Flock(int(f.Fd()), syscall.LOCK_EX)
	return func() { _ = f.Close() }
}

func checksDir() string { return paths.State("checks") }

// SaveRows запоминает проверки; в dry-run ничего не пишет. Несделанная проверка оставляет прежний
// ответ, а проверки, которых в строке больше нет (git, секреты), из кэша уходят.
func SaveRows(rows []Row) {
	if runner.DryRun {
		return
	}
	defer lock()()
	for _, r := range rows {
		if old, ok := SavedRow(r.Name); ok {
			r = merge(old, r)
		}
		_ = cache.Store(cache.Path(checksDir(), r.Name), r, 0o644)
	}
}

func merge(old Saved, fresh Row) Row {
	out := Row{Name: fresh.Name}
	for _, c := range fresh.Checks {
		out.Checks = append(out.Checks, old.better(c))
	}
	return out
}

// better: новый ответ или прежний. Прежний остается, если нового нет, если он сам свежее или если новый неполный
// и хуже ничего не нашел.
func (s Saved) better(c Check) Check {
	prev := s.Get(c.Name)
	if prev.Level == level.Skip {
		return c
	}
	late := !c.At.IsZero() && s.since(prev).After(c.At)
	poorer := c.Unread != "" && (prev.Level > c.Level || prev.Level == c.Level && prev.Unread == "")
	if c.Level != level.Skip && !late && !poorer {
		return c
	}
	prev.At = s.since(prev)
	if !late && c.Unread != "" {
		prev.Retry = &Retry{At: c.At, Unread: c.Unread}
	}
	return prev
}

// SaveCheck запоминает одну проверку, сделанную отдельно: остальные и их давность не меняются.
func SaveCheck(name string, c Check) {
	if runner.DryRun || c.At.IsZero() {
		return
	}
	defer lock()()
	path := cache.Path(checksDir(), name)
	old, ok := SavedRow(name)
	if !ok && c.Level == level.Skip {
		return
	}
	if !ok {
		_ = cache.StoreAt(path, Row{Name: name, Checks: []Check{c}}, 0o644, c.At)
		return
	}
	row := Row{Name: old.Name, Checks: slices.Clone(old.Checks)}
	if i := slices.IndexFunc(row.Checks, func(o Check) bool { return o.Name == c.Name }); i >= 0 {
		row.Checks[i] = old.better(c)
	} else {
		row.Checks = append(row.Checks, c)
	}
	_ = cache.StoreAt(path, row, 0o644, old.At)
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
