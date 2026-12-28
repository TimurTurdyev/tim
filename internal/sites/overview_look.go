package sites

import (
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/TimurTurdyev/tim/internal/health"
	"github.com/TimurTurdyev/tim/internal/level"
	"github.com/TimurTurdyev/tim/internal/oneoff"
	"github.com/TimurTurdyev/tim/internal/ui"
	"github.com/TimurTurdyev/tim/report"
)

// slowFirst: дольше первый байт ждут уже заметно; то же число в tim audit.
const slowFirst = 800

// LookTiles: плитки разовой проверки. Почту и DNS она знает коротко: разбор домена скажет о них больше.
func LookTiles(l *oneoff.Look) []Tile {
	if l == nil {
		return nil
	}
	site := Tile{TileSite, "Сайт", l.Verdict.Level, "не открылся", l.Verdict.Text}
	if code := l.Status(); code > 0 {
		site.Value = "отвечает, " + strconv.Itoa(code)
	}
	if g := l.Guard(); g != nil {
		site.Value = "защита " + g.Name
	}
	out := []Tile{site, certTile(l), speedTile(l), seoTile(l)}
	for _, p := range l.Parts {
		t := Tile{TileMail, "Почта", p.Level, p.Title, strings.Join(p.Lines, ", ")}
		if p.ID == "dns" {
			t.ID, t.Title = TileDNS, "DNS"
		}
		if p.ID != "site" {
			out = append(out, t)
		} else if l.Verdict.Level == level.OK { // вердикт уже стоит над плитками
			out[0].Note = p.Title
		}
	}
	return out
}

func certTile(l *oneoff.Look) Tile {
	t := Tile{ID: TileCert, Title: "Сертификат", Level: level.Skip, Value: "не дошло"}
	c := l.Cert
	if c == nil {
		return t
	}
	days := ui.DaysUntil(c.Till, time.Now())
	t.Level, t.Value = level.OK, "до "+c.Till.Local().Format("02.01.2006")
	t.Note = "осталось " + ui.Count(days, "день", "дня", "дней")
	switch {
	case !c.Good:
		t.Level, t.Value, t.Note = level.Bad, "не принят", l.Verdict.Text
	case days <= health.CertWarnDays:
		t.Level = level.Warn
	}
	if c.Issuer != "" {
		t.Note += ", " + c.Issuer
	}
	return t
}

func speedTile(l *oneoff.Look) Tile {
	t := Tile{ID: TileSpeed, Title: "Скорость", Level: level.Skip, Value: "не дошло"}
	i := slices.IndexFunc(l.Speed, func(s oneoff.Timing) bool { return s.ID == "first" })
	if i < 0 || l.Speed[i].State != oneoff.Found {
		return t
	}
	t.Level, t.Value, t.Note = level.OK, strconv.FormatInt(l.Speed[i].Ms, 10)+" мс", "до первого байта"
	if l.Speed[i].Ms > slowFirst {
		t.Level = level.Warn
	}
	if l.Tunnel {
		t.Note += ", через VPN"
	}
	return t
}

func seoTile(l *oneoff.Look) Tile {
	t := Tile{ID: TileSEO, Title: "SEO", Level: level.Skip, Value: "не читали"}
	i := slices.IndexFunc(l.Tabs, func(x oneoff.Tab) bool { return x.ID == oneoff.TabSEO })
	if i < 0 || l.Page == nil || l.Page.Why != "" {
		return t
	}
	var wrong, none []string
	for _, r := range l.Tabs[i].Rows {
		switch {
		case r.Level >= report.Warn:
			wrong = append(wrong, r.Name)
		case r.State == oneoff.Absent && r.ID != "robots":
			none = append(none, r.Name)
		}
	}
	t.Level, t.Value = level.OK, "разметка на месте"
	if len(none) > 0 {
		t.Level, t.Value, t.Note = level.Info, "есть не все", "нет: "+strings.Join(none, ", ")
	}
	if len(wrong) > 0 {
		t.Level, t.Value, t.Note = level.Warn, "стоит поправить", strings.Join(wrong, ", ")
	}
	return t
}

// Tiles складывает плитки разных проверок по порядку страницы.
func Tiles(parts ...[]Tile) []Tile {
	out := slices.Concat(parts...)
	slices.SortStableFunc(out, func(a, b Tile) int { return slices.Index(tileOrder, a.ID) - slices.Index(tileOrder, b.ID) })
	return out
}
