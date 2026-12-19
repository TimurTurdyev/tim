package servers

import (
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/TimurTurdyev/tim/internal/app"
	"github.com/TimurTurdyev/tim/internal/level"
	"github.com/TimurTurdyev/tim/internal/tui"
	"github.com/TimurTurdyev/tim/internal/ui"
)

// ServersScreen: серверы из кэша последнего состояния - без входа по ssh на каждый; enter - экран
// сервера со сбором по ssh, r - собрать выбранный заново. Список читается при каждом обновлении: входы могли отключить.
func ServersScreen(env *app.Env, named []string) tui.Screen {
	return tui.NewBoard(tui.BoardOpts{
		Crumbs:  []string{"Серверы"},
		Static:  true,
		Every:   loginsEvery,
		Stamp:   LoginsStamp,
		Search:  true,
		Loading: "смотрю, что известно о серверах",
		Command: func(row *tui.BoardRow) string {
			if row == nil {
				return "tim servers"
			}
			return "tim server " + row.ID
		},
		Load:  func(bool) tui.BoardData { return serversData(listed(env, named)) },
		Enter: func(*tui.BoardRow) string { return "состояние по ssh, tim остаётся" },
		Actions: []tui.BoardAction{
			{Key: "enter", Label: "состояние", Do: func(row *tui.BoardRow) tui.Action { return tui.Action{Push: Screen(env, row.ID)} }},
			{Key: "s", Label: "ssh", Note: "закроет tim", Do: func(row *tui.BoardRow) tui.Action {
				return tui.Action{Exit: func() { env.After([]string{"ssh", row.ID}) }}
			}},
			{Key: "a", Label: "кто ломится", Do: func(row *tui.BoardRow) tui.Action {
				return tui.Action{Push: AttacksScreen(env, row.ID, 24*time.Hour)}
			}},
			{Key: "l", Label: "следить", Do: func(row *tui.BoardRow) tui.Action { return tui.Action{Push: followScreen(row.ID)} }},
			{Key: "K", Label: "входы SSH", Free: true, Do: func(*tui.BoardRow) tui.Action {
				return tui.Action{Push: LoginsScreen(env, "")}
			}},
			{Key: "r", Label: "обновить", Doing: "захожу по ssh", Free: true, Run: func(row *tui.BoardRow) (string, error) {
				if row == nil {
					return "", nil
				}
				if err := OffError(); err != nil && len(named) == 0 {
					return "", err
				}
				if len(named) == 0 && !slices.Contains(Targets(env, nil), Server{Alias: row.ID}) {
					return row.ID + " больше не опрашивается, список обновлен", nil
				}
				s := collect(Server{Alias: row.ID})
				if s.Err != "" {
					return "", ui.Errorf("%s: %s", row.ID, s.Err)
				}
				return row.ID + ": " + s.state(), nil
			}},
		},
	})
}

// listed: названные прямо спрашивают у ssh, остальные - из конфига.
func listed(env *app.Env, named []string) []Listed {
	if len(named) == 0 {
		return List()
	}
	var out []Listed
	for _, t := range Targets(env, named) {
		out = append(out, Listed{Server: t, Login: LoginOf(t.Alias), key: hostKey(t.Alias)})
	}
	return out
}

func serversData(targets []Listed) tui.BoardData {
	nameW := len("СЕРВЕР")
	for _, t := range targets {
		nameW = max(nameW, min(ui.Width(t.Alias), 26))
	}
	nameW += 2
	d := tui.BoardData{Columns: ui.Pad("СЕРВЕР", nameW) + ui.Pad("ОС", 20) + ui.Pad("РАБОТАЕТ", 10) + "НАХОДКИ"}
	d.Empty = "Серверов нет: tim берет их из ~/.ssh/config - добавь туда Host с адресом сервера"
	if err := OffError(); err != nil && len(targets) == 0 {
		d.Status, d.Empty = "✕ опрос остановлен", err.Error()
		return d
	}
	if AllOff() {
		d.Empty = "Все входы отключены. K - входы SSH, space вернет вход в опрос"
	}
	var oldest time.Time
	for _, t := range targets {
		s, at, ok := t.Last()
		if ok && (oldest.IsZero() || at.Before(oldest)) {
			oldest = at
		}
		d.Rows = append(d.Rows, serverRow(t.Server, s, at, ok, nameW))
	}
	d.Status = ui.Count(len(targets), "сервер", "сервера", "серверов")
	if !oldest.IsZero() {
		d.Status += " \u00b7 проверено " + ago(oldest)
	}
	return d
}

func ago(t time.Time) string {
	if time.Since(t) < time.Minute {
		return "только что"
	}
	return ui.Short(time.Since(t))
}

// serverRow: строка из кэша; в карточке - находки, диск и память, когда снято.
func serverRow(t Server, s serverState, at time.Time, ok bool, nameW int) tui.BoardRow {
	row := tui.BoardRow{ID: t.Alias}
	card := &tui.Card{Title: t.Alias, Sub: "ssh " + t.Alias}
	row.Card = card
	if !ok {
		row.Cells = ui.Fit(t.Alias, nameW-2) + "  " + ui.Dim("- не проверялся")
		card.Path = "не проверялся: enter соберёт состояние по ssh"
		return row
	}
	r := s.Report
	warn := 0
	var names []string
	for _, c := range s.Findings {
		if c.Level >= level.Warn {
			warn++
			names = append(names, c.Name)
		}
	}
	finds := ""
	if warn > 0 {
		finds = level.Lamp(s.level(), strconv.Itoa(warn))
	}
	row.Cells = ui.Fit(t.Alias, nameW-2) + "  " + ui.Fit(r.OS, 20) + ui.Pad(ui.Short(r.Uptime), 10) + finds
	card.Path = "проверялся " + ago(at)
	if len(names) > 0 {
		card.Facts = append(card.Facts, tui.Fact{Label: "находки", Value: level.Lamp(level.Warn, strings.Join(names, ", "))},
			tui.Fact{Label: "что делать", Value: ui.Dim("enter - экран сервера: у каждой находки там написано, что делать")})
	}
	var load []string
	if disk, ok := r.Root(); ok {
		load = append(load, fmt.Sprintf("диск %d%%", disk.Pct))
	}
	if r.MemTotal > 0 {
		load = append(load, fmt.Sprintf("память %d%%", (r.MemTotal-r.MemAvail)*100/r.MemTotal))
	}
	if len(load) > 0 {
		card.Facts = append(card.Facts, tui.Fact{Label: "занято", Value: strings.Join(load, " \u00b7 ")})
	}
	return row
}
