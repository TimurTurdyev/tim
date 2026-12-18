package sites

import (
	"fmt"
	"slices"
	"time"

	"github.com/TimurTurdyev/tim/internal/history"
	"github.com/TimurTurdyev/tim/internal/level"
	"github.com/TimurTurdyev/tim/internal/tui"
	"github.com/TimurTurdyev/tim/internal/ui"
)

// historyScreen: журнал одного сайта. Только то, что в нем записано: ответов каждого шага там нет.
func (d *siteDesk) historyScreen(host string) tui.Screen {
	return tui.NewBoard(tui.BoardOpts{Crumbs: []string{"Сайты", host, "История"}, Loading: "читаю журнал", Order: "новые сверху",
		Every: sitesEvery, Stamp: siteStamp, Quiet: true,
		Actions: []tui.BoardAction{{Key: "enter", Label: "подробно", Do: func(row *tui.BoardRow) tui.Action { return tui.Action{Push: eventScreen(host, row.Card)} }}},
		Command: func(*tui.BoardRow) string { return "tim site history " + host },
		Load:    func(bool) tui.BoardData { return historyData(history.List(host)) }})
}

func historyData(list []history.Event, err error) tui.BoardData {
	if err != nil {
		return tui.BoardData{Status: "не читается", Empty: "История не прочитана: " + ui.ShortErr(err)}
	}
	b := tui.BoardData{Status: ui.Count(len(list), "запись", "записи", "записей"),
		Columns: ui.Pad("КОГДА", 14) + ui.Pad("ВИД", 12) + "ИТОГ",
		Long:    ui.Pad("КОГДА", 14) + ui.Pad("ВИД", 12) + ui.Pad("ОТКУДА", 12) + "ИТОГ",
		Empty:   "История пуста: сюда попадут новые проверки этого сайта, из tim, окна и по расписанию"}
	for _, e := range list {
		when, kind := ui.Pad(e.Asked.Local().Format("02.01 15:04"), 14), ui.Pad(kindNames[e.Kind], 12)
		l, text := outcome(e)
		row := tui.BoardRow{ID: fmt.Sprint(e.Kind, e.Asked.UnixNano(), e.At.UnixNano()), Card: eventCard(e)}
		mark := ""
		if len(e.Changes) > 0 {
			mark = ui.Dim(" изм.")
		}
		row.Cells = when + kind + level.Lamp(l, ui.Clip(text, 20)) + mark
		row.Long = when + kind + ui.Pad(fromNames[e.From], 12) + level.Lamp(l, ui.Clip(text, 28)) + mark
		b.Rows = append(b.Rows, row)
	}
	return b
}

// eventScreen: запись целиком. В журнале она уже не поменяется, перечитывать нечего.
func eventScreen(host string, c *tui.Card) tui.Screen {
	return tui.NewPage(tui.PageOpts{Crumbs: []string{"Сайты", host, "История", c.Title}, Command: "tim site history " + host,
		Load: func(string, bool) tui.PageData {
			return tui.PageData{Status: c.Sub, Lines: func(w int) []string {
				out := append(tui.PageText(ui.Strong(host), w, 0), "")
				for _, f := range c.Facts {
					out = append(out, tui.PageFact(f.Label, f.Value, w)...)
				}
				return out
			}}
		}})
}

// outcome: чем кончилось. У общей проверки - ответ сайта, а без него худшее из измеренного с именем.
func outcome(e history.Event) (level.Level, string) {
	if len(e.Items) == 0 {
		return level.Skip, "не измерено"
	}
	if e.Kind != history.Check {
		return e.Items[0].Level, e.Items[0].Text
	}
	if i := slices.IndexFunc(e.Items, func(it history.Item) bool { return it.Name == siteName }); i >= 0 && e.Items[i].Level != level.Skip {
		return e.Items[i].Level, e.Items[i].Text
	}
	worst := slices.MaxFunc(e.Items, func(a, b history.Item) int { return int(a.Level) - int(b.Level) })
	if worst.Level == level.Skip {
		return level.Skip, "не измерено"
	}
	return worst.Level, worst.Name + ": " + worst.Text
}

func eventCard(e history.Event) *tui.Card {
	c := &tui.Card{Cut: true, Title: e.Asked.Local().Format("2006-01-02 15:04:05"), Sub: kindNames[e.Kind] + ", " + fromNames[e.From], Enter: "запись целиком"}
	for _, change := range e.Changes {
		c.Facts = append(c.Facts, tui.Fact{Label: "изменилось", Value: change})
	}
	for _, it := range e.Items {
		name := it.Name
		if name == kindNames[e.Kind] {
			name = "итог"
		}
		text := level.Lamp(it.Level, it.Text)
		if it.Level == level.Skip {
			text = level.Lamp(level.Skip, "не измерено")
		}
		if it.Level == level.Info {
			text = it.Text
		}
		c.Facts = append(c.Facts, tui.Fact{Label: name, Value: text + got(it)})
	}
	if late := e.At.Sub(e.Asked); late > time.Minute {
		c.Facts = append(c.Facts, tui.Fact{Label: "ответ", Value: "пришел через " + ui.Short(late)})
	}
	return c
}
