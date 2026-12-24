package sites

import (
	"strconv"
	"strings"

	"github.com/TimurTurdyev/tim/internal/level"
	"github.com/TimurTurdyev/tim/internal/tui"
	"github.com/TimurTurdyev/tim/internal/ui"
)

const shortCol = 16

// shortTab: коротко обо всем домене, что исправить и что менялось - по тому же сбору, что и другие вкладки.
func shortTab(domain string, load *domainLoad, command func(*tui.BoardRow) string, actions ...tui.BoardAction) tui.Tab {
	return tui.NewBoard(tui.BoardOpts{
		Crumbs: []string{"Веб", domain}, Tab: "Сводка", Command: command, Wait: load.wait, Actions: actions,
		Load: func(fresh bool) tui.BoardData { return shortData(domainOverview(load.data(fresh))) },
	}).(tui.Tab)
}

func shortData(o *Overview) tui.BoardData {
	d := tui.BoardData{Tab: "Сводка", Status: "замечаний нет", Wide: true, Empty: "О домене ничего не узнали", Foot: []string{}}
	add := func(group, id, key, value, more string) {
		d.Rows = append(d.Rows, tui.BoardRow{ID: id, Group: group, Cells: ui.Pad(key, shortCol) + value, Inline: more})
	}
	for _, t := range o.Tiles {
		text := level.Lamp(t.Level, t.Value)
		if t.Note != "" {
			text += ui.Dim(" \u00b7 " + t.Note)
		}
		add("КОРОТКО", t.ID, t.Title, text, "")
	}
	if n := len(o.Fixes); n > 0 {
		d.Status = ui.Count(n, "замечание", "замечания", "замечаний")
		d.Tab += " " + strconv.Itoa(n)
	}
	for i, f := range o.Fixes {
		add("ЧТО ИСПРАВИТЬ \u00b7 "+strconv.Itoa(len(o.Fixes)), "fix "+strconv.Itoa(i), f.Area, level.Lamp(f.Level, f.Text), f.Fix)
	}
	for _, f := range marksFacts(o.Marks) {
		add("ЗАЩИТА ДОМЕНА И ПИСЕМ", "mark "+f.Key, f.Key, f.Value, "")
	}
	if n := len(o.Events) + len(o.Moved); n > 0 {
		group := "ИСТОРИЯ \u00b7 " + strconv.Itoa(n)
		for i, e := range o.Events {
			add(group, "past "+strconv.Itoa(i), e.At.Local().Format("02.01.2006"), eventText(e), "")
		}
		for _, m := range o.Moved {
			add(group, "moved "+m.IP, "раньше", m.IP+ui.Dim(" \u00b7 "+strings.Join(cut(m.Names, 4), ", ")), strings.Trim(m.Owner+", "+m.Country, ", "))
		}
	}
	if !o.Since.IsZero() {
		d.Foot = append(d.Foot, ui.Dim("tim помнит ответы домена с "+o.Since.Local().Format("02.01.2006")))
	}
	return d
}
