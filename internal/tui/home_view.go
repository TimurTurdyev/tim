package tui

import (
	"strings"
	"time"

	"github.com/TimurTurdyev/tim/internal/level"
	"github.com/TimurTurdyev/tim/internal/ui"
)

// Рисунок главного экрана: разделы слева, список справа, подробность выделенного под ними.

const (
	homeLeftW    = 25  // разделы с буквой и счетчиком
	homeGap      = 2   // между разделами и списком
	homeListW    = 72  // шире список не растягивается: причина не должна уезжать от имени
	homeListMin  = 54  // список рядом с подробностями
	homeDetailW  = 60  // строка длиннее читается хуже
	homeDetailAt = 116 // от такой ширины подробности рядом со списком, уже - под ним
	homeDetailH  = 12  // подробностям тесно, если строк меньше
	homeOnePane  = 64  // уже - виден только один столбец
	homeTiny     = 10  // ниже - подробность в одну строку
	homeLow      = 16  // ниже - без маскота и состояния машины: место списку
)

const symFold, symUnfold, symRule = "\u25b8", "\u25be", "\u2502"

func (h *home) View(width, height int) string {
	head, roomy := h.header(), width >= 70 && height >= homeLow
	if height < homeLow {
		head = head[:1]
	}
	out := ui.Header(head, ui.HeaderOpts{Look: h.look(), Indent: 2, Width: width, Sprite: roomy && !dimmed, Keep: roomy})
	out = append(out, "")
	if h.searching {
		h.inputRow = len(out)
		out = append(out, "   "+h.input.View(), "")
		return strings.Join(append(out, h.searchView(width, height-len(out))...), "\n")
	}
	room := max(1, height-len(out))
	if width >= homeDetailAt && roomy {
		out = append(out, h.wideView(width, room)...)
	} else {
		out = append(out, h.compactView(width, room)...)
	}
	for i, l := range out {
		out[i] = strings.TrimRight(l, " ")
	}
	return strings.Join(out, "\n")
}

// wideView: разделы, список и подробности выбранной строки; давность - над списком. Ширины зависят
// только от окна, поэтому от выбора и раскрытия ничего не прыгает.
func (h *home) wideView(width, room int) []string {
	rest := width - homeLeftW - homeGap - 1
	listW := min(homeListW, max(homeListMin, rest*11/20))
	detailW := min(homeDetailW, rest-listW-4)
	left := h.sectionsView(homeLeftW, room)
	var right []string
	for _, l := range ui.WrapHanging("   "+h.freshness(), rest, 3) {
		right = append(right, styleDim.Render(l))
	}
	right = append(right, "")
	room -= len(right)
	list, detail := h.listView(listW, room), h.detailView(detailW, room)
	for i := range max(len(list), len(detail)) {
		l := ui.Pad(at(list, i), listW)
		if i < len(detail) {
			l += " " + styleLine.Render(symRule) + "  " + detail[i]
		}
		right = append(right, l)
	}
	out := make([]string, max(len(left), len(right)))
	for i := range out {
		out[i] = ui.Pad(at(left, i), homeLeftW+homeGap) + at(right, i)
	}
	return out
}

// compactView: разделы и список, под ними - подробность строки или давность раздела.
func (h *home) compactView(width, room int) []string {
	noteH := 2
	switch {
	case room < homeTiny-3:
		noteH = 1
	case width < homeOnePane:
		noteH = 3
	}
	room = max(1, room-noteH)
	leftW, listW := homeLeftW, min(homeListW, width-homeLeftW-homeGap)
	if width < homeOnePane {
		leftW, listW = width, width
	}
	left, list := h.sectionsView(leftW, room), h.listView(listW, room)
	var out []string
	switch {
	case width >= homeOnePane:
		for i := range max(len(left), len(list)) {
			out = append(out, ui.Pad(at(left, i), leftW+homeGap)+at(list, i))
		}
	case h.inside:
		out = list
	default:
		out = left
	}
	if len(out) < room {
		out = append(out, "")
	}
	for _, n := range h.noteView(width-1, noteH) {
		out = append(out, styleDim.Render(n))
	}
	return out
}

func at(lines []string, i int) string {
	if i < len(lines) {
		return lines[i]
	}
	return ""
}

// header: имя и машина, под ними память с диском и сеть.
func (h *home) header() [][]string {
	top := h.data.Header
	if len(top) == 0 {
		top = []string{""}
	}
	if !h.machOK {
		return [][]string{top, {styleDim.Render(h.collecting())}}
	}
	var host, net []string
	for _, b := range h.mach.Brief {
		if b.Net {
			net = append(net, b.Text)
		} else {
			host = append(host, b.Text)
		}
	}
	out := [][]string{top}
	for _, l := range [][]string{host, net} {
		if len(l) > 0 {
			out = append(out, l)
		}
	}
	return out
}

func (h *home) collecting() string {
	line := Spinner() + " собираю: машина, сеть, порты"
	if secs := int(time.Since(h.started).Seconds()); secs >= 1 {
		line += " " + symSep + " " + itoa(secs) + " с"
	}
	return line
}

// freshness: давность проверок раздела, а где проверок не бывает - о чем раздел.
func (h *home) freshness() string {
	switch {
	case h.loading && h.machOK:
		return h.collecting()
	case h.mach.Notes[h.sec] != "":
		return h.mach.Notes[h.sec]
	}
	if s := h.section(); s != nil {
		return s.Hint
	}
	return ""
}

// sectionsView: разделы; в низком окне список едет за выбранным.
func (h *home) sectionsView(w, room int) []string {
	out, at := []string{h.sectionRow(w, "", "Сейчас", h.mach.Counts[""])}, 0
	for i, s := range h.data.Sections {
		out = append(out, h.sectionRow(w, s.Key, s.Title, h.mach.Counts[s.Key]))
		if s.Key == h.sec {
			at = i + 1
		}
	}
	if len(out) <= room {
		return out
	}
	start, end := max(0, at-room+1), 0
	if room >= 3 {
		// Крайние строки заняты счетчиками скрытых разделов.
		view := List{Rows: make([]Row, len(out)), Cursor: at}
		start, end = view.window(room)
		crop := out[start:end:end]
		if start > 0 {
			crop = append([]string{styleDim.Render("   " + symUp + " еще " + itoa(start))}, crop...)
		}
		if n := len(out) - end; n > 0 {
			crop = append(crop, styleDim.Render("   "+symDown+" еще "+itoa(n)))
		}
		return crop
	}
	return out[start:min(len(out), start+room)]
}

func (h *home) sectionRow(w int, key, title string, c HomeCount) string {
	var marks []string
	if c.Bad > 0 {
		marks = append(marks, styleBad.Render(symCross+itoa(c.Bad)))
	}
	if c.Warn > 0 {
		marks = append(marks, styleAmber.Render(symWarn+itoa(c.Warn)))
	}
	badge := strings.Join(marks, " ")
	letter := "   "
	if key != "" {
		letter = styleKeyCap.Render(" " + key + " ")
	}
	sel := key == h.sec
	name := styleText.Render(title)
	if sel {
		name = styleBold.Render(title)
	}
	body := letter + " " + name
	body += strings.Repeat(" ", max(1, w-4-ui.Width(body)-ui.Width(badge))) + badge
	if sel && h.inside {
		return ui.Pad(" "+styleAccent.Render(symPointer)+" "+body, w)
	}
	return SelRow(sel, w, body)
}

// listView: содержимое раздела; не влезшее считается строками, до которых можно дойти.
func (h *home) listView(w, room int) []string {
	if len(h.rows) == 0 {
		if !h.machOK {
			return nil
		}
		return dimLines("   "+h.mach.Empty[h.sec], w, 3)
	}
	lines, at := h.spaced()
	view := List{Rows: make([]Row, len(lines)), Cursor: at, top: h.list.top}
	start, end := view.window(room)
	h.list.top = view.top
	cols := h.measure(w)
	draw := func(i int) string {
		if lines[i] < 0 {
			return ""
		}
		return h.rowView(lines[i], w, cols.name(h.rows[lines[i]].Value != ""))
	}
	hidden := func(from, to int) int {
		n := 0
		for _, i := range lines[from:to] {
			if i >= 0 && !h.rows[i].Head {
				n++
			}
		}
		return n
	}
	var out []string
	if n := hidden(0, start); n > 0 {
		out = append(out, styleDim.Render("   "+symUp+" еще "+itoa(n)+" выше"))
	} else if start > 0 {
		out = append(out, draw(start-1))
	}
	for i := start; i < end; i++ {
		out = append(out, draw(i))
	}
	if n := hidden(end, len(lines)); n > 0 {
		out = append(out, styleDim.Render("   "+symDown+" еще "+itoa(n)+" ниже"))
	}
	return out
}

// spaced: номера строк с пустыми (-1) перед заголовками и где среди них выделенная.
func (h *home) spaced() (lines []int, at int) {
	for i, r := range h.rows {
		if r.Head && i > 0 {
			lines = append(lines, -1)
		}
		if i == h.list.Cursor {
			at = len(lines)
		}
		lines = append(lines, i)
	}
	return lines, at
}

// homeCols: ширины списка за один проход по строкам; у строк состояния колонка имени своя.
type homeCols struct{ facts, values int }

func (c homeCols) name(value bool) int {
	if value {
		return c.values
	}
	return c.facts
}

// measure: имя по самому длинному; тесно - ужимается, но не больше, чем нужно описаниям.
func (h *home) measure(w int) homeCols {
	var name, text [2]int
	for _, r := range h.rows {
		if r.Head || r.Key == "open" {
			continue
		}
		k, tw := 0, 0
		if r.Value != "" {
			k, tw = 1, ui.Width(r.Value)
		} else {
			for i, p := range r.Parts {
				tw += ui.Width(p) + 2*btoi(i > 0)
			}
		}
		name[k], text[k] = max(name[k], ui.Width(r.Name)+2), max(text[k], tw)
	}
	for k := range name {
		name[k] = min(name[k], max(12, (w-5)*9/20, w-5-text[k]))
	}
	return homeCols{facts: name[0], values: name[1]}
}

func (h *home) rowView(i, w, nameW int) string {
	r := h.rows[i]
	if r.Head {
		return "   " + styleHead.Render(r.Name)
	}
	sel := h.inside && i == h.list.Cursor
	paint := styleText
	if sel {
		paint = styleBold
	}
	if r.Key == "open" {
		return SelRow(sel, w, styleAccent.Render(symArrow)+" "+paint.Render(r.Name))
	}
	mark := " "
	switch {
	case len(r.Kids) > 0 && h.expanded[r.Key]:
		mark = level.Paint(r.Level, symUnfold)
	case len(r.Kids) > 0:
		mark = level.Paint(r.Level, symFold)
	case r.Level == level.Bad:
		mark = styleBad.Render(symCross)
	case r.Level == level.Warn:
		mark = styleAmber.Render(symWarn)
	}
	if r.kid {
		mark = "  " + mark
	}
	body := mark + " "
	body += ui.Pad(paint.Render(midClip(r.Name, nameW-2-2*btoi(r.kid))), nameW-2*btoi(r.kid))
	rest := w - 3 - ui.Width(body)
	text := styleDim.Render(r.brief(rest, 0))
	if r.Value != "" {
		text = ui.TrimLine(r.Value, rest)
	}
	return SelRow(sel, w, body+text)
}

func btoi(b bool) int {
	if b {
		return 1
	}
	return 0
}

// searchView: находки поиска во всю ширину, по группам.
func (h *home) searchView(width, height int) []string {
	q := strings.TrimSpace(h.input.Value())
	switch {
	case len(h.hits) == 0 && q == "":
		return []string{"   " + styleDim.Render("набери, что ищешь; здесь же появятся недавние команды")}
	case len(h.hits) == 0:
		return []string{"   " + styleDim.Render("ничего похожего на \""+q+"\"")}
	}
	titleW := 0
	for _, e := range h.hits {
		titleW = max(titleW, ui.Width(e.Title)+2)
	}
	titleW = min(titleW, 34)
	var out []string
	start, end := h.found.window(max(3, height-1))
	if n := hitsIn(h.found.Rows[:start]); n > 0 {
		out = append(out, styleDim.Render("   "+symUp+" еще "+itoa(n)+" выше"))
	}
	for i := start; i < end; i++ {
		r := h.found.Rows[i]
		if r.Header {
			out = append(out, "   "+styleHead.Render(strings.ToUpper(r.Text)))
			continue
		}
		e := h.hitAt(i)
		sel := i == h.found.Cursor
		name := styleText.Render(e.Title)
		if sel {
			name = styleBold.Render(e.Title)
		}
		hint := e.Hint
		if e.Edit {
			hint = "правка в : " + symSep + " " + hint
		}
		rest := width - 3 - titleW - ui.Width(e.Note)
		out = append(out, SelRow(sel, width, ui.Fit(name, titleW)+ui.Fit(styleDim.Render(hint), max(8, rest-1))+e.Note))
	}
	if n := hitsIn(h.found.Rows[end:]); n > 0 {
		out = append(out, styleDim.Render("   "+symDown+" еще "+itoa(n)+" ниже"))
	}
	return out
}

// hitsIn: сколько строк без заголовков.
func hitsIn(rows []Row) int {
	n := 0
	for _, r := range rows {
		if !r.Header {
			n++
		}
	}
	return n
}
