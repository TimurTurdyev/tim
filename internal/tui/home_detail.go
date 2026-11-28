package tui

import (
	"slices"
	"strings"
	"time"

	"github.com/TimurTurdyev/tim/internal/level"
	"github.com/TimurTurdyev/tim/internal/ui"
)

// Подробности выбранной строки главного: справа от списка или под ним.

// noteView: подробность строки под списком; не влезшие беды считаются.
func (h *home) noteView(width, n int) []string {
	r := h.row()
	if !h.inside || r == nil {
		return noteLines(h.freshness(), width, n)
	}
	name := midClip(r.Name, width/2)
	note := r.Note
	switch {
	case len(r.Kids) > 0:
		names := make([]string, len(r.Kids))
		for i, k := range r.Kids {
			names[i] = k.Name
		}
		note = name + ": " + fitParts(names, n*(width-8)-ui.Width(name)-2)
	case len(r.Details) > 0:
		age := ageOf(r.At)
		texts := make([]string, len(r.Details))
		for i, d := range r.Details {
			texts[i] = d.words()
		}
		avail := n*(width-8) - ui.Width(name+age) - 5
		note = name + ": " + fitParts(texts, avail)
		if own := strings.Join(texts[:r.Own], ", "); ui.Width(own) > avail {
			note = name + ": " + r.brief(avail, len(texts)-r.Own)
		}
		if age != "" {
			note += " " + symSep + " " + age
		}
	case r.Value != "":
		note = name + ": " + ui.StripANSI(r.Value)
	}
	return noteLines(note, width, n)
}

func ageOf(t time.Time) string {
	if t.IsZero() {
		return ""
	}
	return "проверено " + ui.Ago(t)
}

// detailView: выбранная строка целиком - что случилось, с чего начать, куда ведет enter. Своего курсора
// и клавиш здесь нет. Не влезшие беды считаются.
func (h *home) detailView(w, room int) []string {
	r := h.row()
	if !h.inside || r == nil {
		if !h.selectable() {
			return nil
		}
		hint := "к списку"
		if h.sec == "" {
			hint = "выбрать проблему"
		}
		return dimLines("enter или "+symArrow+" - "+hint, w, 0)
	}
	title := r.Name
	if r.Key == "open" {
		title = h.section().Title
	}
	// В тесноте место отдается причине и действию: имя и подсказка - по строке, без воздуха.
	tight := room < homeDetailH
	names := ui.WrapHanging(title, w, 0)
	if tight {
		names = []string{midClip(title, w)}
	}
	var out []string
	for _, l := range names {
		out = append(out, styleBold.Render(l))
	}
	sub := []string{r.Kind, ageOf(r.At)}
	if len(r.Kids) > 0 {
		sub = r.Parts
	}
	sub = slices.DeleteFunc(slices.Clone(sub), func(s string) bool { return s == "" })
	if len(sub) > 0 {
		out = append(out, dimLines(strings.Join(sub, " "+symSep+" "), w, 0)...)
	}
	goes := r.Goes
	if len(r.Kids) > 0 {
		goes = map[bool]string{false: "раскрыть список", true: "свернуть список"}[h.expanded[r.Key]]
	}
	tail := append([]string{""}, dimLines("enter - "+goes, w, 8)...)
	if tight {
		tail = []string{styleDim.Render(ui.Clip("enter - "+goes, w))}
		return append(append(out, h.detailBody(r, w, max(1, room-len(out)-1))...), tail...)
	}
	if body := h.detailBody(r, w, room-len(out)-len(tail)-1); len(body) > 0 {
		out = append(append(out, ""), body...)
	}
	return append(out, tail...)
}

func (h *home) detailBody(r *homeLine, w, room int) []string {
	switch {
	case len(r.Kids) > 0 && h.expanded[r.Key]:
		return nil // список уже раскрыт рядом
	case len(r.Kids) > 0:
		return sampleLines(r.Kids, w, room)
	case r.Value != "":
		return ui.WrapHanging(r.Value, w, 0)
	case len(r.Details) == 0:
		_, note, _ := strings.Cut(r.Note, ": ")
		if r.Key != "open" {
			note = r.Note
		}
		return dimLines(note, w, 0)
	}
	// Сначала причины, "с чего начать" - если после них осталось место. Свои беды строки не влезают
	// целиком - идут коротко.
	full := func(d HomeDetail) string { return d.words() }
	need := 0
	for _, d := range r.Details[:r.Own] {
		need += len(ui.WrapHanging("  "+full(d), w, 2))
	}
	if need+btoi(len(r.Details) > r.Own) > room {
		full = func(d HomeDetail) string { return d.Short }
	}
	blocks, used, shown := [][]string{}, 0, len(r.Details)
	for i, d := range r.Details {
		mark := styleAmber.Render(symWarn)
		if d.Level == level.Bad {
			mark = styleBad.Render(symCross)
		}
		var lines []string
		if i == r.Own {
			lines = append(lines, "", styleHead.Render("ЕЩЕ ЗДЕСЬ"))
		}
		lines = append(lines, ui.WrapHanging(mark+" "+styleText.Render(full(d)), w, 2)...)
		last := btoi(i < len(r.Details)-1)
		if i == 0 && len(lines)+last > room {
			lines = lines[:max(1, room-last)]
		} else if used+len(lines)+last > room {
			shown = i
			used++
			break
		}
		blocks, used = append(blocks, lines), used+len(lines)
	}
	var out []string
	for i, lines := range blocks {
		out = append(out, lines...)
		d := r.Details[i]
		if d.Fix == "" || i >= r.Own || i > 0 && d.Level != level.Bad {
			continue
		}
		if fix := dimLines("  с чего начать: "+d.Fix, w, 2); used+len(fix) <= room {
			out, used = append(out, fix...), used+len(fix)
		}
	}
	if n := len(r.Details) - shown; n > 0 {
		out = append(out, styleDim.Render("и еще "+ui.Count(n, "замечание", "замечания", "замечаний")))
	}
	return out
}

// words: беда с именем проверки, если текст сам с него не начинается.
func (d HomeDetail) words() string {
	text := strings.TrimSuffix(d.Text, ".")
	if d.Name == "" || strings.HasPrefix(text, d.Name) {
		return text
	}
	return d.Name + ": " + text
}

// sampleLines: первые объекты группы и сколько еще.
func sampleLines(kids []HomeRow, w, room int) []string {
	const most = 8
	n := min(len(kids), most, max(1, room-1))
	nameW := 0
	for _, k := range kids[:n] {
		nameW = max(nameW, ui.Width(k.Name)+2)
	}
	nameW = min(nameW, w/2)
	// У всех одно и то же - текст один раз, дальше имена.
	same := !slices.ContainsFunc(kids, func(k HomeRow) bool { return !slices.Equal(k.Parts, kids[0].Parts) })
	var out []string
	if same && room > n+2 {
		out = append(out, styleText.Render(fitParts(kids[0].Parts, w)), "")
	}
	for _, k := range kids[:n] {
		if same {
			out = append(out, styleDim.Render(midClip(k.Name, w)))
			continue
		}
		out = append(out, styleText.Render(ui.Pad(midClip(k.Name, nameW-2), nameW))+styleDim.Render(fitParts(k.Parts, w-nameW)))
	}
	if more := len(kids) - n; more > 0 {
		out = append(out, styleDim.Render("и еще "+itoa(more)))
	}
	return out
}

func dimLines(s string, w, hang int) []string {
	lines := ui.WrapHanging(s, w, hang)
	for i, l := range lines {
		lines[i] = styleDim.Render(l)
	}
	return lines
}

// noteLines: подробность не выше n строк; длинная режется посередине, давность в хвосте остается.
func noteLines(note string, width, n int) []string {
	const hang = 3
	pad := strings.Repeat(" ", hang)
	head, tail := note, ""
	if i := strings.LastIndex(note, " "+symSep+" "); i >= 0 {
		head, tail = note[:i], note[i:]
	}
	for w := min(ui.Width(head), n*width); ; w -= 4 {
		out := ui.WrapHanging(pad+ui.Clip(head, w)+tail, width, hang)
		if len(out) <= n || w <= 8 {
			return out[:min(n, len(out))]
		}
	}
}

// brief: беды строки в w колонок и еще more сверх них. Если под "и еще N" ушла бы ошибка, вместо
// описаний идут имена проверок: что сломано, важнее подробностей.
func (r HomeRow) brief(w, more int) string {
	n := fitCount(r.Parts, w, more)
	var bad []string
	rest := more
	for _, d := range r.Details[:r.Own] {
		switch {
		case d.Level != level.Bad || d.Name == "":
			rest++
		case !slices.Contains(bad, d.Name):
			bad = append(bad, d.Name)
		}
	}
	if len(bad) > max(1, n) {
		return joinParts(bad, max(1, fitCount(bad, w, rest)), w, rest)
	}
	return joinParts(r.Parts, max(1, n), w, more)
}

// fitParts: сколько бед влезло, про остальные - "и еще N".
func fitParts(parts []string, w int) string {
	return joinParts(parts, max(1, fitCount(parts, w, 0)), w, 0)
}

func andMore(n int) string {
	if n <= 0 {
		return ""
	}
	return " и еще " + itoa(n)
}

// fitCount: сколько первых частей влезает вместе с "и еще N"; один проход, дальше края не смотрит.
func fitCount(parts []string, w, more int) int {
	fit, used := 0, 0
	for i, p := range parts {
		used += ui.Width(p) + 2*btoi(i > 0)
		if used > w {
			break
		}
		if used+ui.Width(andMore(len(parts)-i-1+more)) <= w {
			fit = i + 1
		}
	}
	return fit
}

// joinParts: первые n частей и счет остальных; длинная режется, счет остается.
func joinParts(parts []string, n, w, more int) string {
	if len(parts) == 0 {
		return ""
	}
	tail := andMore(len(parts) - n + more)
	return ui.Clip(strings.Join(parts[:n], ", "), max(1, w-ui.Width(tail))) + tail
}

// midClip: длинный адрес теряет середину - начало и зона отличают его от соседних; слова режутся с конца.
func midClip(s string, w int) string {
	r := []rune(s)
	if len(r) <= w || w < 5 || strings.Contains(s, " ") {
		return ui.Clip(s, w)
	}
	tail := (w - 1) / 2
	return string(r[:w-1-tail]) + "~" + string(r[len(r)-tail:])
}
