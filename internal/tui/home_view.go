package tui

import (
	"slices"
	"strings"
	"time"

	"github.com/TimurTurdyev/tim/internal/level"
	"github.com/TimurTurdyev/tim/internal/ui"
)

// Рисунок главного экрана: разделы слева, список справа, подробность выделенного под ними.

const (
	homeLeftW   = 25  // разделы с буквой и счетчиком
	homeGap     = 2   // между разделами и списком
	homeRightW  = 104 // шире список не растягивается: подпись не должна уезжать от имени
	homeWhereAt = 80  // от такой ширины списка - колонка "где"
	homeWhereW  = 9
	homeOnePane = 64 // уже - виден только один столбец
	homeLow     = 16 // ниже - без маскота и состояния машины: место списку
	homeTiny    = 10 // еще ниже - и подробность в одну строку
)

const symFold, symUnfold = "\u25b8", "\u25be"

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
	noteH := 2
	switch {
	case height < homeTiny:
		noteH = 1
	case width < homeOnePane:
		noteH = 3
	}
	room := max(1, height-len(out)-noteH)
	leftW, rightW := homeLeftW, min(homeRightW, width-homeLeftW-homeGap)
	if width < homeOnePane {
		leftW, rightW = width, width
	}
	left, right := h.sectionsView(leftW, room), h.listView(rightW, room)
	for i := range room {
		l, r := "", ""
		if i < len(left) {
			l = left[i]
		}
		if i < len(right) {
			r = right[i]
		}
		switch {
		case width >= homeOnePane:
			out = append(out, strings.TrimRight(ui.Pad(l, leftW)+strings.Repeat(" ", homeGap)+r, " "))
		case h.inside:
			out = append(out, r)
		default:
			out = append(out, l)
		}
	}
	for _, n := range noteLines(h.note(), width-1, noteH) {
		out = append(out, styleDim.Render(n))
	}
	return strings.Join(out, "\n")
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

// note: под списком - подробность выделенной строки, а слева - давность проверок раздела.
func (h *home) note() string {
	if r := h.row(); h.inside && r != nil {
		return r.Note
	}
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
		return []string{"   " + styleGood.Render(symCheck) + styleText.Render(" известных проблем нет")}
	}
	lines, at := h.spaced()
	view := List{Rows: make([]Row, len(lines)), Cursor: at, top: h.list.top}
	start, end := view.window(room)
	h.list.top = view.top
	cols := h.measure(w)
	w = cols.width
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
type homeCols struct{ facts, values, width int }

func (c homeCols) name(value bool) int {
	if value {
		return c.values
	}
	return c.facts
}

// measure: имя по самому длинному; тесно - ужимается, но не больше, чем нужно описаниям. Список не шире
// своих строк, чтобы колонка "где" стояла рядом с фактом.
func (h *home) measure(w int) homeCols {
	var name, text [2]int
	avail := w - 5
	if w >= homeWhereAt && slices.ContainsFunc(h.rows, func(r homeLine) bool { return r.Where != "" }) {
		avail -= homeWhereW + 1
	}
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
	need := homeWhereAt
	for k := range name {
		name[k] = min(name[k], max(12, avail*9/20, avail-text[k]))
		need = max(need, 3+2+name[k]+text[k]+2+homeWhereW)
	}
	return homeCols{facts: name[0], values: name[1], width: min(w, need)}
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
	where := r.Where
	if w < homeWhereAt {
		where = ""
	}
	if where != "" {
		rest -= homeWhereW + 1
	}
	text := r.Value
	if text == "" {
		text = styleDim.Render(fitParts(r.Parts, rest))
	} else {
		text = ui.TrimLine(text, rest)
	}
	if where != "" {
		text = ui.Pad(text, rest+1) + styleDim.Render(where)
	}
	return SelRow(sel, w, body+text)
}

// fitParts: сколько бед влезло, про остальные - "и еще N"; длинная режется, счет остальных остается.
func fitParts(parts []string, w int) string {
	for n := len(parts); n > 0; n-- {
		line := strings.Join(parts[:n], ", ")
		if n < len(parts) {
			line += " и еще " + itoa(len(parts)-n)
		}
		if ui.Width(line) <= w {
			return line
		}
	}
	if len(parts) == 0 {
		return ""
	}
	more := ""
	if n := len(parts) - 1; n > 0 {
		more = " и еще " + itoa(n)
	}
	return ui.Clip(parts[0], max(1, w-ui.Width(more))) + more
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
