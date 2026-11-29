package home

import (
	"slices"
	"strings"
	"time"

	"github.com/TimurTurdyev/tim/internal/health"
	"github.com/TimurTurdyev/tim/internal/level"
	"github.com/TimurTurdyev/tim/internal/tui"
	"github.com/TimurTurdyev/tim/internal/ui"
)

// Страницы Серверов и Сайтов: каждый объект одной строкой - с бедами, без данных, исправные.

// about: беды с тем, что известно об их объектах. of - вид объекта и переход к нему. Новое бывает и
// у домена, которого нет в списке сайтов: он идет своей строкой, как домен.
func about(k health.Known, of func(name string) trouble) []trouble {
	var out []trouble
	for _, i := range k.Issues {
		t := of(i.Object)
		t.Issue = i
		if n := slices.IndexFunc(k.Objects, func(o health.Object) bool { return o.Name == i.Object }); n >= 0 {
			t.about = k.Objects[n]
		} else {
			t.kind = "домен"
		}
		out = append(out, t)
	}
	return out
}

// objectPage: строки с бедами, за ними остальные объекты раздела. Ключ строки не зависит от группы:
// после проверки объект переезжает вместе с выделением.
func objectPage(bad []tui.HomeRow, k health.Known, of func(name string) trouble) []tui.HomeRow {
	seen := map[string]bool{}
	for _, r := range bad {
		seen[r.Name] = true
	}
	var unknown, fine []tui.HomeRow
	for _, o := range k.Objects {
		if seen[o.Name] {
			continue
		}
		t := of(o.Name)
		t.Object = o.Name
		row := tui.HomeRow{Key: "sec " + t.id(), Level: level.OK, Name: o.Name, Kind: t.kind, At: o.At, Facts: factsOf(o, nil),
			Enter: t.enter, Goes: t.goes, Open: t.open}
		if !o.At.IsZero() && time.Since(o.At) > health.StaleAfter {
			row.Parts = []string{"проверен " + ui.Ago(o.At)}
		}
		if o.At.IsZero() {
			row.Parts, row.Note = []string{"не проверялся"}, "еще не проверялся, состояние неизвестно"
			row.Enter, row.Goes = strings.Replace(row.Enter, "обновить", "проверить", 1), strings.Replace(row.Goes, "обновить", "проверить", 1)
		}
		if o.At.IsZero() || o.Partial() {
			row.Level, row.Unknown = level.Skip, true
			unknown = append(unknown, row)
		} else {
			fine = append(fine, row)
		}
	}
	var out []tui.HomeRow
	for _, g := range []struct {
		head string
		rows []tui.HomeRow
	}{{"ЕСТЬ ЗАМЕЧАНИЯ", bad}, {"НЕ ХВАТАЕТ ДАННЫХ", unknown}, {"БЕЗ ЗАМЕЧАНИЙ", fine}} {
		if len(g.rows) > 0 {
			out = append(append(out, tui.HomeRow{Head: true, Name: g.head}), g.rows...)
		}
	}
	return out
}

// factsOf: сведения об объекте без тех, о которых уже говорит беда.
func factsOf(o health.Object, troubles []trouble) []tui.HomeFact {
	var out []tui.HomeFact
	for _, f := range o.Facts {
		if !slices.ContainsFunc(troubles, func(t trouble) bool { return t.Check.Name == f.Name }) {
			out = append(out, tui.HomeFact(f))
		}
	}
	return out
}
