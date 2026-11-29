package tui

import (
	"strings"

	tea "charm.land/bubbletea/v2"

	"github.com/TimurTurdyev/tim/internal/ui"
)

// Поиск на главном: ввод, находки и их рисунок.

func (h *home) searchKey(msg tea.KeyPressMsg, app *App) tea.Cmd {
	hit := h.hitAt(h.found.Cursor)
	switch k := msg.String(); k {
	case "up", "ctrl+p", "down", "ctrl+n", "pgup", "pgdown":
		h.found.Key(k, 10)
		h.moved = true
		return nil
	case "tab":
		if hit != nil {
			h.input.SetValue(hit.Title)
			h.input.CursorEnd()
			h.moved = true
			h.searchAgain()
		}
		return nil
	case "enter":
		// Поиск остается открытым: из найденного esc возвращает к тем же находкам.
		if hit != nil && hit.Open != nil {
			return app.Do(hit.Open())
		}
		return nil
	}
	var cmd tea.Cmd
	before := h.input.Value()
	h.input, cmd = h.input.Update(msg)
	if h.input.Value() != before {
		h.moved = false
		h.search()
	}
	return cmd
}

// prepare: проекты перечитываются при каждом открытии поиска, пока их ищут - остальное уже находится.
func (h *home) prepare() tea.Cmd {
	h.moved = false
	if h.opts.Prepare == nil || h.preparing {
		return nil
	}
	h.preparing = true
	return func() tea.Msg {
		h.opts.Prepare()
		return homeReadyMsg{}
	}
}

// search: находки по набранному; пустой запрос - недавние команды.
func (h *home) search() {
	h.hits = h.data.Recent
	if q := strings.TrimSpace(h.input.Value()); q != "" {
		h.hits = h.opts.Search(q)
	}
	h.found = List{}
	last := ""
	for _, e := range h.hits {
		if e.Kind != last {
			last = e.Kind
			h.found.Rows = append(h.found.Rows, Row{Header: true, Text: e.Kind})
		}
		h.found.Rows = append(h.found.Rows, Row{Text: e.Title})
	}
	h.found.Skip(1)
}

// searchAgain: те же находки по свежим данным. Выбранная руками остается выбранной, иначе - первая.
func (h *home) searchAgain() {
	was := h.hitAt(h.found.Cursor)
	h.search()
	if was == nil || !h.moved {
		return
	}
	for i := range h.found.Rows {
		if e := h.hitAt(i); e != nil && e.Kind == was.Kind && e.Title == was.Title && e.Key == was.Key {
			h.found.Cursor = i
			return
		}
	}
}

// hitAt: находка под строкой списка i; заголовок - nil.
func (h *home) hitAt(i int) *Hit {
	n := 0
	for j, r := range h.found.Rows {
		if r.Header {
			continue
		}
		if j == i {
			return &h.hits[n]
		}
		n++
	}
	return nil
}

// searchView: находки поиска во всю ширину, по группам.
func (h *home) searchView(width, height int) []string {
	q := strings.TrimSpace(h.input.Value())
	switch {
	case len(h.hits) == 0 && q == "":
		return []string{"   " + styleDim.Render("набери, что ищешь; здесь же появятся недавние команды")}
	case len(h.hits) == 0 && h.preparing:
		return []string{"   " + styleDim.Render("ищу в папках с кодом...")}
	case len(h.hits) == 0:
		return []string{"   " + styleDim.Render("ничего похожего на \""+q+"\"")}
	}
	titleW := 0
	for _, e := range h.hits {
		titleW = max(titleW, ui.Width(e.Title)+2)
	}
	titleW = min(titleW, max(34, width/2))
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
		out = append(out, SelRow(sel, width, ui.Fit(name, titleW-1)+" "+ui.Fit(styleDim.Render(hint), max(8, rest-2))+" "+e.Note))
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
