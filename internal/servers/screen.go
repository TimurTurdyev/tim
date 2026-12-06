package servers

import (
	"strconv"
	"strings"
	"time"

	"github.com/TimurTurdyev/tim/internal/app"
	"github.com/TimurTurdyev/tim/internal/baseline"
	"github.com/TimurTurdyev/tim/internal/health"
	"github.com/TimurTurdyev/tim/internal/level"
	"github.com/TimurTurdyev/tim/internal/srvinfo"
	"github.com/TimurTurdyev/tim/internal/tui"
	"github.com/TimurTurdyev/tim/internal/ui"
)

// newPrefix: у строки нового ID начинается с него - по нему space отмечает своим.
const newPrefix = "new "

// Screen: сервер как место - вкладки Состояние, Сайты, Пользователи, Входы. Вкладка читает сервер, когда её
// открыли.
func Screen(env *app.Env, target string) tui.Screen {
	x := &explorer{target: target}
	return tui.NewTabs([]string{"Серверы", target},
		[]tui.Tab{stateTab(env, target), sitesTab(env, x), usersTab(target, x), loginsTab(env, target)}, 0)
}

// stateTab: состояние - итог и ресурсы одной строкой, ниже находки от срочных к спокойным.
// Последнее известное состояние видно сразу, свежее приходит по ssh следом.
func stateTab(env *app.Env, target string) tui.Tab {
	// Без записи в кэше первая загрузка уже сходила на сервер: свежая сразу за ней берет тот же ответ.
	var first *tui.BoardData
	return tui.NewBoard(tui.BoardOpts{
		Crumbs:  []string{"Серверы", target},
		Tab:     "Состояние",
		Loading: "захожу по ssh на " + target + ", только чтение",
		Refresh: true,
		Command: func(*tui.BoardRow) string { return "tim server " + target },
		Palette: func() (string, []tui.CommandEntry) { return recipePalette(env, target) },
		Load: func(fresh bool) tui.BoardData {
			if !fresh {
				if s, at, ok := saved(target); ok {
					return stateData(s, at)
				}
			}
			if first != nil {
				d := *first
				first = nil
				return d
			}
			s := collect(Server{Alias: target})
			d := failedData
			if s.Err == "" {
				d = func(s serverState) tui.BoardData { return stateData(s, time.Now()) }
			}
			out := d(s)
			if !fresh {
				first = &out
			}
			return out
		},
		Actions: []tui.BoardAction{
			{Key: "enter", Label: "отчёт", Free: true, Do: func(*tui.BoardRow) tui.Action { return env.Result([]string{"server", target}) }},
			{Key: "c", Label: "проверить", Free: true, Doing: "глубокая проверка " + target + ": файлы сайтов и системы, около минуты",
				Run: func(*tui.BoardRow) (string, error) {
					d, err := runDeep(target)
					if err != nil {
						return "", err
					}
					return "глубокая проверка: " + srvinfo.EvaluateDeep(d)[0].Detail, nil
				}},
			{Key: "s", Label: "ssh", Free: true, Do: func(*tui.BoardRow) tui.Action {
				return tui.Action{Exit: func() { env.After([]string{"ssh", target}) }}
			}},
			{Key: "a", Label: "кто ломится", Free: true, Do: func(*tui.BoardRow) tui.Action {
				return tui.Action{Push: AttacksScreen(env, target, 24*time.Hour)}
			}},
			{Key: "t", Label: "трафик", Free: true, Do: func(*tui.BoardRow) tui.Action {
				return tui.Action{Push: TrafficScreen(env, target, 24*time.Hour)}
			}},
			{Key: "K", Label: "входы SSH", Free: true, Do: func(*tui.BoardRow) tui.Action {
				return tui.Action{Push: LoginsScreen(env, target)}
			}},
			{Key: "space", Label: "отметить своим", Doing: "отмечаю своим",
				When: func(row *tui.BoardRow) bool { return strings.HasPrefix(row.ID, newPrefix) },
				Run: func(row *tui.BoardRow) (string, error) {
					kind, key, _ := strings.Cut(strings.TrimPrefix(row.ID, newPrefix), " ")
					return "отмечено своим, больше не новое", baseline.Accept(object(target), kind, key)
				}},
		},
	}).(tui.Tab)
}

// findingRow: находка строкой; что делать - раскрывается под ней на месте.
func findingRow(c health.Check) tui.BoardRow {
	row := tui.BoardRow{ID: c.Name + " " + c.Text,
		Cells: ui.Pad(level.Lamp(c.Level, ui.Clip(findingName(c), 22)), 25) + c.Detail}
	if c.Fix != "" {
		row.Inline = "что делать: " + c.Fix
	}
	return row
}

// findingName: предмет находки - порт с номером, остальное - именем проверки.
func findingName(c health.Check) string {
	if c.Name != "порт" {
		return c.Name
	}
	if nums := strings.Fields(c.Text); len(nums) > 1 && isNumber(nums[1]) {
		return "порты " + strings.Join(nums, ", ")
	}
	return "порт " + c.Text
}

func isNumber(s string) bool {
	_, err := strconv.Atoi(s)
	return err == nil
}
