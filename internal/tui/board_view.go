package tui

import (
	"fmt"
	"slices"
	"strings"

	"github.com/TimurTurdyev/tim/internal/ui"
)

// Части доски: строка управления, строки списка, шапка с лампами.

func (b *board) View(width, height int) string {
	out := []string{""}
	if b.opts.Search && !b.inTabs {
		out = []string{b.controlLine(width), ""}
	}
	if !b.have && b.opts.Wait != nil {
		return strings.Join(b.opts.Wait(width), "\n")
	}
	if !b.have {
		text := b.opts.Loading
		if text == "" {
			text = "смотрю"
		}
		for _, l := range ui.Wrap(text, width-6) {
			out = append(out, "   "+styleDim.Render(l))
		}
		return strings.Join(out, "\n")
	}
	out = append(out, b.head(width)...)
	if len(b.data.Rows) == 0 {
		// Пусто - заметка: заголовок до двоеточия, пояснение - после.
		title, rest, _ := strings.Cut(b.data.Empty, ": ")
		lines := append(ui.Wrap(rest, max(20, width-22)), "", "")
		out = append(out[:len(out)-len(b.head(width))], Notice(title, styleDim.Render(lines[0]), lines[1], width)...)
		if len(b.data.Head) > 0 || len(b.data.Lamps) > 0 {
			out = append(append(out, ""), b.head(width)...)
		}
		return strings.Join(out, "\n")
	}
	columns := b.data.Columns
	if b.long(width) {
		columns = b.data.Long
	}
	if columns != "" {
		out = append(out, "   "+styleHead.Render(columns))
	}
	if len(b.shown) == 0 {
		q := strings.TrimSpace(b.input.Value())
		line := fmt.Sprintf("ничего похожего на \"%s\" из %d", q, len(b.data.Rows))
		if b.opts.Miss != nil {
			text, _ := b.opts.Miss(q)
			line += " " + symSep + " enter " + text
		}
		out = append(out, "   "+styleDim.Render(line), "   "+styleDim.Render("esc - сбросить поиск и показать весь список"))
		return strings.Join(out, "\n")
	}
	var foot []string
	for _, f := range b.data.Foot {
		for _, l := range ui.Wrap(f, width-6) {
			foot = append(foot, "   "+l)
		}
	}
	room := height - len(out)
	if len(foot) > 0 {
		room -= len(foot) + 1
	}
	cw, beside := cardWidth(width)
	if b.data.Wide {
		cw, beside = width-6, false
	}
	card := b.card(b.current())
	switch {
	case card != nil && beside:
		list := b.listLines(cardListW, room)
		lines := card.Lines(cw, room)
		out = append(out, besideList(list, lines, width)...)
	case card != nil:
		// Под списком: короткому списку - сколько нужно, карточке - остальное; длинному - карточка не выше
		// трети тела, а в низком окне - половины: в пять строк не влезает ни одного факта.
		need := len(b.list.Rows) + 1
		cardH := min(len(card.Lines(cw, room)), max(5, room/3, min(8, room/2), room-need-1))
		list := b.listLines(width, room-cardH-1)
		out = append(out, list...)
		out = append(out, "")
		for _, l := range card.Lines(cw, cardH) {
			out = append(out, "   "+l)
		}
	default:
		out = append(out, b.listLines(width, room)...)
	}
	if len(foot) > 0 {
		out = append(append(out, ""), foot...)
	}
	return strings.Join(out, "\n")
}

// long: места хватает на длинные строки. Рядом с карточкой список всегда короткий.
func (b *board) long(w int) bool {
	return b.data.Long != "" && w != cardListW && w < cardBeside && w >= ui.Width(b.data.Long)+3
}

// controlLine: строка управления доски без вкладок - поиск слева, порядок справа.
func (b *board) controlLine(width int) string {
	left := "   " + b.SearchLine()
	right := ""
	switch {
	case b.note != "":
		right = styleDim.Render(ui.Clip(b.note, width-ui.Width(left)-3)) + " "
	case b.opts.Order != "":
		right = styleDim.Render(b.opts.Order) + " "
	}
	return left + strings.Repeat(" ", max(1, width-ui.Width(left)-ui.Width(right))) + right
}

// listLines: строки списка; у выбранной строки-прозы под ней строка со стрелкой.
func (b *board) listLines(w, h int) []string {
	cur := b.current()
	inline := cur != nil && cur.Card == nil && cur.Title == "" && cur.Inline != ""
	var caps []string
	if inline {
		h--
		for _, a := range b.opts.Actions {
			if !a.Free && !a.Hidden && a.Key != "enter" && a.When != nil && a.When(cur) {
				caps = append(caps, styleKeyCap.Render(" "+a.Key+" ")+" "+styleText.Render(a.Label))
			}
		}
		if len(caps) > 0 {
			h--
		}
	}
	lines := b.list.View(w, max(1, h))
	if !inline {
		return lines
	}
	sel := slices.IndexFunc(lines, func(l string) bool { return strings.Contains(l, symBar) })
	if sel < 0 {
		return lines
	}
	note := []string{"     " + styleDim.Render(ui.Clip(symArrow+" "+cur.Inline, w-6))}
	if len(caps) > 0 {
		note = append(note, "     "+strings.Join(caps, "   "))
	}
	return slices.Insert(lines, sel+1, note...)
}

// head: шапка и лампы - всё, что над списком.
func (b *board) head(width int) []string {
	var out []string
	for _, h := range b.data.Head {
		out = append(out, "   "+h)
	}
	if len(b.data.Lamps) > 0 {
		for _, l := range ui.Pairs(b.data.Lamps, width-6) {
			out = append(out, "   "+l)
		}
	}
	if len(out) > 0 {
		out = append(out, "")
	}
	return out
}

// card: карточка выбранной строки; действия над строкой - ее капы.
func (b *board) card(row *BoardRow) *Card {
	if row == nil {
		return nil
	}
	c := row.Card
	if c == nil && row.Title != "" {
		c = &Card{Title: row.Title, Sub: row.Sub, Extra: row.Pane}
	}
	if c == nil {
		return nil
	}
	out := *c
	if out.Enter == "" && b.opts.Enter != nil {
		out.Enter = b.opts.Enter(row)
	}
	if len(out.Actions) == 0 {
		for _, a := range b.opts.Actions {
			if !a.Free && !a.Hidden && a.Key != "enter" && a.fits(row) {
				out.Actions = append(out.Actions, CardAction{a.Key, a.Label, a.Note})
			}
		}
	}
	return &out
}

// clipRows: не больше n строк; последняя говорит, сколько не влезло.
func clipRows(rows []string, n int) []string {
	if len(rows) <= n {
		return rows
	}
	if n < 1 {
		return nil
	}
	return append(slices.Clone(rows[:n-1]), styleDim.Render(fmt.Sprintf("и ещё %d", len(rows)-n+1)))
}
