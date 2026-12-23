package sites

import (
	"slices"
	"testing"
	"time"

	"github.com/TimurTurdyev/tim/internal/level"
	"github.com/TimurTurdyev/tim/internal/oneoff"
	"github.com/TimurTurdyev/tim/report"
)

// Перемена - только другой ответ на тот же вопрос: молчание и первый ответ ею не становятся, а прежнее не теряется.
func TestDomainPast(t *testing.T) {
	day := func(n int) time.Time { return time.Date(2026, 10, n, 12, 0, 0, 0, time.UTC) }
	var p domainPast
	p = p.add(map[string][]string{pastSite: {"192.0.2.1"}, pastMX: {"mx1.example.com"}}, day(1))
	p = p.add(map[string][]string{pastSite: {"192.0.2.1"}}, day(2))
	p = p.add(map[string][]string{pastSite: {"192.0.2.1"}, pastMX: {"mx1.example.com"}, pastOwner: {"REG"}}, day(3))
	if len(p.States) != 1 || len(p.events()) != 0 || !p.States[0].At.Equal(day(1)) || !p.States[0].Last.Equal(day(3)) {
		t.Fatalf("перемен не было: %+v", p)
	}
	p = p.add(map[string][]string{pastSite: {"192.0.2.9"}}, day(5))
	p = p.add(map[string][]string{pastSite: {"192.0.2.9"}, pastMX: {}}, day(7))
	got := p.events()
	if len(got) != 2 {
		t.Fatalf("%+v", got)
	}
	if e := got[0]; e.What != pastMX || !slices.Equal(e.Was, []string{"mx1.example.com"}) || len(e.Now) != 0 || !e.At.Equal(day(7)) {
		t.Errorf("почту убрали: %+v", e)
	}
	if e := got[1]; e.What != pastSite || !e.After.Equal(day(3)) || !e.At.Equal(day(5)) || e.Now[0] != "192.0.2.9" {
		t.Errorf("сайт переехал: %+v", e)
	}
	for i := range 2 * pastKept {
		p = p.add(map[string][]string{pastSite: {[]string{"192.0.2.1", "192.0.2.2"}[i%2]}}, day(8).Add(time.Duration(i)*time.Hour))
	}
	if len(p.States) != pastKept {
		t.Errorf("хранится %d", len(p.States))
	}
}

// Замечание, о котором другая проверка знает больше, не повторяется; неизвестное не затирает известное.
func TestTogether(t *testing.T) {
	deep := &Overview{Owns: []string{oneoff.AreaMail}, Tiles: []Tile{{ID: TileMail, Level: level.OK, Value: "настроена верно"}, {ID: TileDNS, Level: level.Skip, Value: "не узнали"}},
		Fixes: []report.Finding{{Area: "dns", Level: level.Warn, Text: "одно и то же"}}}
	guard := &Overview{Fixes: []report.Finding{{Area: "https", Level: level.Bad, Text: "беда"}, {Area: "dns", Level: level.Warn, Text: "одно и то же"}, {Area: "движок", Level: level.Info, Text: "просто факт"}}}
	look := func(host string) *oneoff.Look {
		return &oneoff.Look{Host: host, Parts: []oneoff.Part{{ID: "mail", Level: level.Warn, Title: "коротко"}, {ID: "dns", Level: level.Info, Title: "names.example"}},
			Notes: []oneoff.Finding{{Area: oneoff.AreaMail, Level: level.Warn, Text: "нет SPF", Fix: "добавить"}}}
	}
	texts := func(o Overview) (out []string) {
		for _, f := range o.Fixes {
			out = append(out, f.Text)
		}
		return out
	}
	value := func(o Overview, id string) string {
		return o.Tiles[slices.IndexFunc(o.Tiles, func(x Tile) bool { return x.ID == id })].Value
	}
	apex := together(look("example.com"), deep, guard)
	if got := texts(apex); !slices.Equal(got, []string{"беда", "одно и то же"}) {
		t.Errorf("%q", got)
	}
	if value(apex, TileMail) != "настроена верно" || value(apex, TileDNS) != "names.example" {
		t.Errorf("%+v", apex.Tiles)
	}
	if got := texts(together(look("shop.example.com"), deep, guard)); !slices.Contains(got, "нет SPF") {
		t.Errorf("SPF поддомена - не SPF домена: %q", got)
	}
}
