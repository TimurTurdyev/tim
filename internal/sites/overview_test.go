package sites

import (
	"slices"
	"testing"
	"time"

	"github.com/TimurTurdyev/tim/internal/asn"
	"github.com/TimurTurdyev/tim/internal/domaudit"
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

// Чего не знаем, то не считаем: ни сеть без префикса, ни порты, о которых молчат сканеры.
func TestOverviewUnknown(t *testing.T) {
	ns := func(ip, prefix string) domaudit.Addr {
		return domaudit.Addr{IP: ip, NS: []string{"ns"}, AS: asn.ASInfo{Prefix: prefix}}
	}
	two := []domaudit.Server{{Name: "ns1.example.com"}, {Name: "ns2.example.com"}}
	for _, c := range []struct {
		value string
		level report.Level
		addrs []domaudit.Addr
	}{
		{"2 сервера", level.OK, []domaudit.Addr{ns("192.0.2.10", ""), ns("192.0.2.11", "")}},
		{"2 сервера", level.OK, []domaudit.Addr{ns("192.0.2.10", "192.0.2.0/24"), ns("198.51.100.1", "")}},
		{"2 сервера в 1 сети", level.Warn, []domaudit.Addr{ns("192.0.2.10", "192.0.2.0/24"), ns("192.0.2.11", "192.0.2.0/24")}},
		{"2 сервера в 1 сети", level.Warn, []domaudit.Addr{ns("192.0.2.10", "192.0.2.0/24"), ns("192.0.2.11", "192.0.2.0/24"), ns("2001:db8::1", "2001:db8::/32")}},
		{"2 сервера в 2 сетях", level.OK, []domaudit.Addr{ns("192.0.2.10", "192.0.2.0/24"), ns("198.51.100.1", "198.51.100.0/24")}},
	} {
		if got := dnsTile(&domaudit.Report{NS: two, Addrs: c.addrs}); got.Value != c.value || got.Level != c.level {
			t.Errorf("%+v, ждали %q", got, c.value)
		}
	}
	for want, addrs := range map[string][]domaudit.Addr{
		"открытых не нашлось": {{IP: "192.0.2.10", Own: true, Checked: true}, {IP: "192.0.2.11", Own: true}},
		"данных нет":          {{IP: "192.0.2.10", Own: true, Scanned: true}},
		"не спрашивали":       {{IP: "192.0.2.10", Own: true}},
		"за CDN":              {{IP: "192.0.2.10", CDN: true}},
	} {
		if got := portsTile(&domaudit.Report{Addrs: addrs}); got.Value != want {
			t.Errorf("%+v, ждали %q", got, want)
		}
	}
}
