package home

import (
	"slices"
	"strings"
	"testing"
	"time"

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

// Каждый объект раздела - одна строка: новое у домена вне списка не сливается с сайтами, а у сайта с тем
// же именем не дает второй строки.
func TestObjectPage(t *testing.T) {
	now := time.Now()
	full := []health.Fact{{Name: "ответ", Text: "200"}}
	k := health.Known{Objects: []health.Object{
		{Name: "bad.example.com", At: now, Facts: full}, {Name: "example.com", At: now, Facts: full},
		{Name: "fine.example.com", At: now.Add(-100 * time.Hour), Facts: full}, {Name: "new.example.com"},
		{Name: "part.example.com", At: now, Facts: append(full, health.Fact{Name: "почта"})}}}
	issue := func(object string, l level.Level, news bool) {
		k.Issues = append(k.Issues, health.Issue{Object: object, News: news, Check: health.Check{Name: "x", Level: l, Text: "x"}})
	}
	issue("bad.example.com", level.Warn, false)
	issue("bad.example.com", level.Bad, false)
	issue("example.com", level.Warn, true)
	issue("example.org", level.Warn, true)
	of := func(string) trouble { return trouble{section: secSites, kind: "сайт"} }
	list := about(k, of)
	rows := objectPage(objectRows(list, byObject(list), "sec"), k, of)
	want := []string{"ЕСТЬ ЗАМЕЧАНИЯ", "bad.example.com сайт", "example.com сайт", "example.org домен",
		"НЕ ХВАТАЕТ ДАННЫХ", "new.example.com сайт", "part.example.com сайт", "БЕЗ ЗАМЕЧАНИЙ", "fine.example.com сайт"}
	var got []string
	for _, r := range rows {
		got = append(got, strings.TrimSpace(r.Name+" "+r.Kind))
	}
	if !slices.Equal(got, want) {
		t.Fatalf("строки:\n%q\nнужно:\n%q", got, want)
	}
	if rows[2].At.IsZero() {
		t.Error("у сайта с новым потерялась давность проверки")
	}
	if c := countOf(list); c.Bad != 1 || c.Warn != 2 {
		t.Errorf("счетчик %+v, нужно 1 и 2", c)
	}
}
