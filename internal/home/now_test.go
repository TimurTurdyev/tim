package home

import (
	"testing"

	"github.com/TimurTurdyev/tim/internal/health"
	"github.com/TimurTurdyev/tim/internal/level"
)

// Ошибка не должна теряться за предупреждениями, стоящими в записи раньше, а числа - считать объекты.
func TestNowPage(t *testing.T) {
	issue := func(section, object, check string, l level.Level) trouble {
		return trouble{section: section, Issue: health.Issue{Object: object, Check: health.Check{Name: check, Level: l, Text: "x"}}}
	}
	list := []trouble{
		issue("s", "web3", "обновления", level.Warn), issue("s", "web3", "sshd", level.Bad),
		issue("s", "web1", "обновления", level.Warn), issue("s", "web1", "обновления", level.Warn),
		issue("w", "a", "почта", level.Bad), issue("w", "b", "почта", level.Bad), issue("w", "c", "почта", level.Bad),
	}
	memory := trouble{section: "m", now: true, Issue: health.Issue{Object: "память", Check: health.Check{Level: level.Warn}}}
	rows := nowPage(append([]trouble{memory}, list...))
	want := []struct {
		name string
		kids int
	}{{"ТРЕБУЕТ ВНИМАНИЯ", 0}, {"web3", 0}, {"память", 0}, {"почта настроена плохо", 3}, {"МОЖНО ПОЗЖЕ", 0}, {"ждут обновления", 2}}
	if len(rows) != len(want) {
		t.Fatalf("строк %d, нужно %d: %+v", len(rows), len(want), rows)
	}
	for i, w := range want {
		if rows[i].Name != w.name || len(rows[i].Kids) != w.kids {
			t.Errorf("строка %d: %q с %d внутри, нужно %q с %d", i, rows[i].Name, len(rows[i].Kids), w.name, w.kids)
		}
	}
	if c := countOf(list); c.Bad != 4 || c.Warn != 1 {
		t.Errorf("счетчик %+v, нужно 4 ошибки и 1 замечание", c)
	}
}
