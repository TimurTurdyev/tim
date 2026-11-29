package tui

import (
	"slices"
	"strings"
	"time"

	"github.com/TimurTurdyev/tim/internal/level"
	"github.com/TimurTurdyev/tim/internal/ui"
)

// Подробности выбранной строки главного: справа от списка или под ним.

// noteNames: сколько имен группы пробовать под списком, больше в две-три строки не влезает.
const noteNames = 24

// noteView: подробность строки под списком; не влезшие беды и объекты считаются.
func (h *home) noteView(width, n int) []string {
	r := h.row()
	if !h.inside || r == nil {
		return noteLines(h.freshness(), width, n)
	}
	name := r.Name
	if len(r.Details) > 0 && r.Note != "" {
		name = r.Note // строка названа бедой, а подробность - про сам объект
	}
	name = midClip(name, width/2)
	switch {
	case len(r.Kids) > 0:
		var names []string
		for _, k := range r.Kids[:min(noteNames, len(r.Kids))] {
			names = append(names, midClip(k.Name, width/2))
		}
		more := len(r.Kids) - len(names)
		return wrapFit(width, n, func(w int) string {
			w -= ui.Width(name) + 2
			return name + ": " + joinParts(names, max(1, fitCount(names, w, more)), w, more)
		})
	case len(r.Details) > 0:
		age := ageOf(r.At)
		if age != "" {
			age = " " + symSep + " " + age
		}
		return wrapFit(width, n, func(w int) string {
			w -= ui.Width(name+age) + 2
			text := briefDetails(r.Details, r.Own, w)
			if facts := r.factText(w - ui.Width(text) - 3); facts != "" {
				text += " " + symSep + " " + facts
			}
			return name + ": " + text + age
		})
	case len(r.Facts) > 0:
		age := " " + symSep + " " + ageOf(r.At)
		return wrapFit(width, n, func(w int) string {
			return name + ": " + r.factText(w-ui.Width(name+age)-2) + age
		})
	case r.Value != "":
		return noteLines(name+": "+ui.StripANSI(r.Value), width, n)
	case r.Unknown:
		return noteLines(name+": "+r.Note, width, n)
	}
	return noteLines(r.Note, width, n)
}

// wrapFit: текст не выше n строк. text собирает его под заданное число колонок, поэтому счет остального
// в нем остается, даже если перенос съел место.
func wrapFit(width, n int, text func(w int) string) []string {
	const hang = 3
	for w := n * width; ; w -= 4 {
		out := ui.WrapHanging(strings.Repeat(" ", hang)+text(w), width, hang)
		if len(out) <= n || w <= width/2 {
			return out[:min(n, len(out))]
		}
	}
}

// briefDetails: беды объекта в w колонок: целиком, не влезли - коротко, а если под "и еще N" ушла бы
// ошибка - именами проверок. Первой идет беда самой строки, за ней ошибки.
func briefDetails(list []HomeDetail, own, w int) string {
	list = slices.Clone(list)
	slices.SortStableFunc(list[min(1, own):], func(a, b HomeDetail) int { return int(b.Level) - int(a.Level) })
	full, short := make([]string, len(list)), make([]string, len(list))
	for i, d := range list {
		full[i], short[i] = d.words(), d.Short
	}
	if fitCount(full, w, 0) == len(full) {
		return strings.Join(full, ", ")
	}
	n := max(1, fitCount(short, w, 0))
	if !hasBad(list[n:]) {
		return joinParts(short, n, w, 0)
	}
	var names []string
	rest := 0
	for i, d := range list {
		switch {
		case i > 0 && d.Level != level.Bad:
			rest++
		case !slices.Contains(names, d.Name):
			names = append(names, d.Name)
		}
	}
	return joinParts(names, max(1, fitCount(names, w, rest)), w, rest)
}

func hasBad(list []HomeDetail) bool {
	return slices.ContainsFunc(list, func(d HomeDetail) bool { return d.Level == level.Bad })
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
		out := dimLines("enter или "+symArrow+" - "+hint, w, 0)
		if h.sec != "" {
			out = append(out, dimLines(h.sec+" - раздел целиком", w, 0)...)
		}
		return out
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
	if tight && len(sub) > 0 {
		// Адрес уже в строке списка, здесь важнее давность.
		sub[0], _, _ = strings.Cut(sub[0], " ")
		if len(r.Kids) > 0 {
			sub = r.Parts
		}
	}
	if len(sub) > 0 {
		out = append(out, dimLines(strings.Join(sub, " "+symSep+" "), w, 0)...)
	}
	goes := r.Goes
	if len(r.Kids) > 0 {
		goes = map[bool]string{false: "раскрыть список", true: "свернуть список"}[h.expanded[r.Key]]
	}
	tail := append([]string{""}, dimLines("enter - "+goes, w, 8)...)
	if tight {
		if ui.Width("enter - "+goes) > w {
			goes = strings.TrimPrefix(goes, "открыть и ")
		}
		tail = []string{styleDim.Render(ui.Clip("enter - "+goes, w))}
		return append(append(out, h.detailBody(r, w, max(1, room-len(out)-1), true)...), tail...)
	}
	if body := h.detailBody(r, w, room-len(out)-len(tail)-1, false); len(body) > 0 {
		out = append(append(out, ""), body...)
	}
	return append(out, tail...)
}

func (h *home) detailBody(r *homeLine, w, room int, tight bool) []string {
	switch {
	case len(r.Kids) > 0 && h.expanded[r.Key]:
		return nil // список уже раскрыт рядом
	case len(r.Kids) > 0:
		return sampleLines(r.Kids, w, room)
	case r.Value != "":
		return ui.WrapHanging(r.Value, w, 0)
	case len(r.Details) == 0 && len(r.Facts) > 0:
		return r.factLines(w, room)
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
		if i == r.Own && !tight {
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
		more := "и еще " + ui.Count(n, "замечание", "замечания", "замечаний")
		if hasBad(r.Details[shown:]) {
			more = "и еще " + itoa(n) + ", есть ошибки"
		}
		out = append(out, styleDim.Render(more))
	}
	if gap := btoi(!tight); len(r.Facts) > 0 && len(out)+gap < room {
		out = append(append(out, make([]string, gap)...), r.factLines(w, room-len(out)-gap)...)
	}
	return out
}

// factLines: сведения столбцом, а в тесноте - через запятую.
func (r HomeRow) factLines(w, room int) []string {
	if len(r.Facts) > room {
		for fit := room * w; ; fit -= 4 {
			if out := dimLines(r.factText(fit), w, 0); len(out) <= room || fit <= w {
				return out[:min(room, len(out))]
			}
		}
	}
	nameW := 0
	for _, f := range r.Facts {
		nameW = max(nameW, ui.Width(f.Name)+2)
	}
	var out []string
	for _, f := range r.Facts {
		text := styleDim.Render("нет данных")
		if f.Text != "" {
			text = styleText.Render(ui.Clip(f.Text, w-nameW))
		}
		out = append(out, styleDim.Render(ui.Pad(f.Name, nameW))+text)
	}
	return out
}

// factText: сведения в w колонок, в конце - чего не узнали: "ответ 200, нет данных: почта". Тесно -
// неизвестное числом. Не влезшие сведения не считаются: это не беды.
func (r HomeRow) factText(w int) string {
	clip := func(s string) string {
		if ui.Width(s) > w && len(r.Details) > 0 {
			return "" // после бед обрывок сведений не нужен
		}
		return ui.Clip(s, w)
	}
	var words []string
	if len(r.Details) == 0 {
		words = slices.Clone(r.Parts)
	}
	var missing []string
	for _, f := range r.Facts {
		switch {
		case f.Text == "":
			missing = append(missing, f.Name)
		case f.Name == "ОС":
			words = append(words, f.Text)
		default:
			words = append(words, f.Name+" "+f.Text)
		}
	}
	if len(missing) == 0 {
		if out := fitWords(words, w); out != "" || len(words) == 0 {
			return out
		}
		return clip(words[0])
	}
	tail := "нет данных: " + strings.Join(missing, ", ")
	if len(words) == 0 {
		return clip(tail)
	}
	sep := " " + symSep + " "
	if ui.Width(words[0]+sep+tail) > w {
		tail = "нет данных: " + itoa(len(missing))
	}
	if known := fitWords(words, w-ui.Width(sep+tail)); known != "" {
		return known + sep + tail
	}
	return clip(tail)
}

// fitWords: сколько частей влезло.
func fitWords(words []string, w int) string {
	out := ""
	for i, s := range words {
		if i > 0 {
			s = ", " + s
		}
		if ui.Width(out+s) > w {
			break
		}
		out += s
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

// noteLines: готовый текст не выше n строк; длинный режется в конце.
func noteLines(note string, width, n int) []string {
	return wrapFit(width, n, func(w int) string { return ui.Clip(note, w) })
}

// brief: беды строки в w колонок. Если под "и еще N" ушла бы ошибка, вместо
// описаний идут имена проверок: что сломано, важнее подробностей.
func (r HomeRow) brief(w int) string {
	if len(r.Details) == 0 && len(r.Facts) > 0 {
		return r.factText(w)
	}
	n := fitCount(r.Parts, w, 0)
	var bad []string
	rest := 0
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
	return joinParts(r.Parts, max(1, n), w, 0)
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
	return midClip(strings.Join(parts[:n], ", "), max(1, w-ui.Width(tail))) + tail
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
