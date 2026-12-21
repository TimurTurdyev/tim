package sites

import (
	"strconv"
	"strings"
	"time"

	"github.com/TimurTurdyev/tim/internal/level"
	"github.com/TimurTurdyev/tim/internal/oneoff"
	"github.com/TimurTurdyev/tim/internal/ui"
)

const (
	tabNameW = 14
	webTime  = "02.01.2006 15:04"
)

var partNames = map[string]string{"site": "Сайт", "mail": "Почта", "dns": "DNS"}

// tabLines: раздел карточки строками - одинаково в команде и на экране.
func tabLines(t oneoff.Tab, w int) []string {
	var out []string
	for _, r := range t.Rows {
		out = append(out, rowLines(r, w)...)
	}
	if len(t.Notes) > 0 {
		out = append(out, "")
	}
	for _, n := range t.Notes {
		out = append(out, wrapped(ui.Dim(n), w, 0)...)
	}
	return out
}

func rowLines(r oneoff.Row, w int) []string {
	text := r.Text
	switch {
	case r.State == oneoff.Asking:
		return named(r.Name, ui.Info("\u25cb жду ответа"), w)
	case text == "" && len(r.Values) > 0:
		text = ui.Count(len(r.Values), "запись", "записи", "записей")
	case text == "" && r.State == oneoff.Unknown:
		text = "ответа не было"
	case text == "" && r.State == oneoff.Absent:
		text = "записи нет"
	case text == "":
		text = "есть"
	}
	out := named(r.Name, level.Lamp(r.Level, text), w)
	for _, v := range r.Values {
		more := v.Note
		if v.TTL > 0 {
			more = strings.TrimPrefix(more+", TTL "+strconv.FormatUint(uint64(v.TTL), 10)+" с", ", ")
		}
		line := v.Text
		if more != "" {
			line += ui.Dim(" \u00b7 " + more)
		}
		out = append(out, wrapped(line, w, tabNameW)...)
	}
	if r.Note != "" {
		out = append(out, wrapped(ui.Dim(r.Note), w, tabNameW)...)
	}
	if r.Fix != "" {
		out = append(out, wrapped(ui.Info(r.Fix), w, tabNameW)...)
	}
	return out
}

// lookLines: главное о проверке - вывод, что делать, кто обслуживает имя, замечания и сравнение.
func lookLines(l oneoff.Look, d *oneoff.Diff, w int) []string {
	out := verdictLines(l.Verdict, w)
	out = append(append(out, ""), partLines(l.Parts, w)...)
	if len(l.Notes) > 0 {
		out = append(out, "")
	}
	for _, n := range l.Notes {
		out = append(out, wrapped(level.Lamp(n.Level, n.Text), w, 0)...)
		if n.Fix != "" {
			out = append(out, wrapped(ui.Info(n.Fix), w, 2)...)
		}
	}
	return append(out, diffLines(d, w)...)
}

func partLines(list []oneoff.Part, w int) []string {
	var out []string
	for _, p := range list {
		title := level.Lamp(p.Level, p.Title)
		if len(p.Lines) > 0 {
			title += ui.Dim(" \u00b7 " + strings.Join(p.Lines, ", "))
		}
		out = append(out, named(partNames[p.ID], title, w)...)
		if p.Note != "" {
			out = append(out, wrapped(ui.Dim(p.Note), w, tabNameW)...)
		}
	}
	return out
}

func verdictLines(v oneoff.Verdict, w int) []string {
	out := wrapped(level.Lamp(v.Level, v.Text), w, 0)
	if v.Why != "" {
		out = append(out, wrapped(v.Why, w, 2)...)
	}
	if v.Fix != "" {
		out = append(out, wrapped(ui.Info(v.Fix), w, 2)...)
	}
	return out
}

func diffLines(d *oneoff.Diff, w int) []string {
	if d == nil {
		return nil
	}
	out := []string{"", ui.Strong("По сравнению с " + d.Since.Local().Format(webTime))}
	if len(d.Changes) == 0 && len(d.Unsure) == 0 {
		return append(out, "ничего не изменилось")
	}
	for _, c := range d.Changes {
		out = append(out, wrapped(ui.Strong(c.Name), w, 0)...)
		for _, was := range c.Was {
			out = append(out, wrapped(ui.Dim("было  "+was), w, 2)...)
		}
		for _, now := range c.Now {
			out = append(out, wrapped("стало "+now, w, 2)...)
		}
	}
	if len(d.Unsure) > 0 {
		out = append(out, wrapped(ui.Warn("\u25b2 не сравнить, ответа не было: "+strings.Join(d.Unsure, ", ")), w, 0)...)
	}
	return out
}

func named(name, value string, w int) []string {
	lines := ui.Wrap(value, max(10, w-tabNameW))
	for i := range lines {
		label := ""
		if i == 0 {
			label = ui.Dim(name)
		}
		lines[i] = ui.Pad(label, tabNameW) + lines[i]
	}
	return lines
}

func wrapped(text string, w, indent int) []string {
	lines := ui.Wrap(text, max(10, w-indent))
	for i := range lines {
		lines[i] = strings.Repeat(" ", indent) + lines[i]
	}
	return lines
}

func webDate(t time.Time) string { return t.Local().Format(webTime) }
