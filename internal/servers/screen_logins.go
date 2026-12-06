package servers

import (
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/TimurTurdyev/tim/internal/app"
	"github.com/TimurTurdyev/tim/internal/paths"
	"github.com/TimurTurdyev/tim/internal/sshconf"
	"github.com/TimurTurdyev/tim/internal/tui"
	"github.com/TimurTurdyev/tim/internal/ui"
)

// loginsEvery: как быстро экран замечает правку из окна, другого терминала или редактора.
const loginsEvery = 2 * time.Second

// LoginsScreen: входы SSH по серверам; about - только входы на ту же машину, что и этот.
func LoginsScreen(env *app.Env, about string) tui.Screen {
	crumbs := []string{"Серверы", "Входы SSH"}
	if about != "" {
		crumbs = []string{"Серверы", about, "Входы SSH"}
	}
	find := func(row *tui.BoardRow) (Login, bool) {
		list, _ := Logins()
		i := slices.IndexFunc(list, func(l Login) bool { return l.Alias == row.ID })
		if i < 0 {
			return Login{}, false
		}
		return list[i], true
	}
	return tui.NewBoard(tui.BoardOpts{
		Crumbs: crumbs, Search: true, Every: loginsEvery, Stamp: LoginsStamp, Loading: "читаю ~/.ssh/config",
		Command: func(row *tui.BoardRow) string { return "tim servers logins" },
		Load:    func(bool) tui.BoardData { return loginsData(about) },
		Actions: []tui.BoardAction{
			{Key: "space", Label: "в опрос или из него", Doing: "меняю",
				When: func(row *tui.BoardRow) bool { return !GitHost(row.ID) },
				Run: func(row *tui.BoardRow) (string, error) {
					off := !Off(row.ID)
					if err := SetOff(row.ID, off); err != nil {
						return "", err
					}
					if off {
						return row.ID + " отключен в tim; " + restOf(row.ID), nil
					}
					return row.ID + " снова в опросе", nil
				}},
			{Key: "o", Label: "редактор", Note: "закроет tim", Do: func(row *tui.BoardRow) tui.Action {
				return tui.Action{Exit: func() { env.After([]string{"servers", "logins", "open", row.ID}) }}
			}},
			{Key: "i", Label: "поправить", Note: "закроет tim", Do: func(row *tui.BoardRow) tui.Action {
				if l, ok := find(row); ok && l.Hand != "" {
					return byHand(row.ID, l.Hand)
				}
				return tui.Action{Exit: func() { env.After([]string{"servers", "logins", "edit", row.ID}) }}
			}},
			{Key: "x", Label: "убрать", Do: func(row *tui.BoardRow) tui.Action { return askRemove(row.ID) }},
		},
	})
}

func byHand(alias, why string) tui.Action {
	return tui.Action{Run: func() (string, error) {
		return "", ui.Errorf("%s правят руками: %s; o откроет файл на строке", alias, why)
	}}
}

// askRemove: окно с точной разницей; согласие действует только на нее.
func askRemove(alias string) tui.Action {
	p, err := sshconf.Remove(alias)
	if err != nil {
		return tui.Action{Run: func() (string, error) { return "", err }}
	}
	lines := []string{"Алиас исчезнет из этого файла. Ключи и сам сервер не меняются.", ""}
	for _, d := range p.Diff {
		lines = append(lines, ui.Bad(ui.Clip(diffLine(d), 70)))
	}
	return tui.Action{Confirm: &tui.Dialog{Title: "Убрать " + alias + " из ~/.ssh/config", Lines: lines, OK: "Убрать запись", Danger: true,
		Note: "Сначала копия в " + paths.Show(paths.State("ssh-backup")),
		Then: &tui.Action{Run: func() (string, error) {
			done, err := RemoveLogin(alias, p.Code)
			if err != nil {
				return "", err
			}
			return alias + " убран из ~/.ssh/config, прежний файл скопирован.\n\nВернуть - он встанет целиком, более поздние правки пропадут:\n" + done.Restore, nil
		}}}}
}

func loginsData(about string) tui.BoardData {
	list, err := Logins()
	d := tui.BoardData{Columns: ui.Pad("ВХОД", 20) + ui.Pad("ПОЛЬЗОВАТЕЛЬ", 14) + "В TIM", Empty: "В ~/.ssh/config нет записей Host"}
	if err != nil {
		d.Status, d.Empty = "✕ не читается", err.Error()
		return d
	}
	if i := slices.IndexFunc(list, func(l Login) bool { return l.Alias == about }); i >= 0 && list[i].Address() != "" {
		same := list[i].Address()
		list = slices.DeleteFunc(list, func(l Login) bool { return l.Address() != same })
	}
	groups := map[string][]Login{}
	var order []string
	for _, l := range list {
		g := l.group()
		if groups[g] == nil {
			order = append(order, g)
		}
		groups[g] = append(groups[g], l)
	}
	off := 0
	for _, g := range order {
		for _, l := range groups[g] {
			if l.Off {
				off++
			}
			d.Rows = append(d.Rows, loginRow(l, g+" · "+strconv.Itoa(len(groups[g]))))
		}
	}
	d.Status = ui.Count(len(list), "вход", "входа", "входов")
	if off > 0 {
		d.Status += ", отключено " + strconv.Itoa(off)
	}
	return d
}

func (l Login) group() string {
	switch {
	case l.Git:
		return "git"
	case l.Address() == "":
		return "адрес знает только ssh"
	case l.Port == "22":
		return l.Host
	}
	return l.Host + ":" + l.Port
}

func loginRow(l Login, group string) tui.BoardRow {
	mark := map[string]string{"опрашивается": ui.Label("● опрашивается"), "отключен": ui.Dim("○ отключен")}[l.role()]
	if mark == "" {
		mark = ui.Dim("  " + l.role())
	}
	card := &tui.Card{Title: l.Alias, Sub: l.role(), Path: sshconf.Place(l.Line), Facts: []tui.Fact{{Label: "вход", Value: l.where()}}}
	if l.Off {
		card.About = []string{"Отключен только опрос в tim. Сам ssh и tim ssh " + l.Alias + " работают."}
	}
	if l.Hand != "" {
		card.Facts = append(card.Facts, tui.Fact{Label: "правка", Value: "руками: " + l.Hand})
	} else if l.HandDrop != "" {
		card.Facts = append(card.Facts, tui.Fact{Label: "убрать", Value: "руками: " + l.HandDrop})
	}
	for _, n := range l.Notes {
		card.Facts = append(card.Facts, tui.Fact{Label: "учти", Value: n})
	}
	return tui.BoardRow{ID: l.Alias, Group: group, Card: card, Find: l.Alias + " " + l.where(),
		Cells: ui.Pad(ui.Clip(l.Alias, 19), 20) + ui.Pad(ui.Clip(firstNonEmpty(l.User, "-"), 13), 14) + mark}
}

// askLogin: новые значения того, что в записи есть.
func askLogin(alias string) (host, user, port string, err error) {
	list, err := Logins()
	if err != nil {
		return
	}
	i := slices.IndexFunc(list, func(l Login) bool { return l.Alias == alias })
	if i < 0 {
		return "", "", "", ui.Errorf("в ~/.ssh/config нет записи %s: tim servers logins", alias)
	}
	if list[i].Hand != "" {
		return "", "", "", ui.Errorf("%s правят руками: %s. Открыть на строке: tim servers logins open %s", alias, list[i].Hand, alias)
	}
	for _, f := range []struct {
		key, title string
		to         *string
	}{{"hostname", "Адрес", &host}, {"user", "Пользователь", &user}, {"port", "Порт", &port}} {
		if old, ok := list[i].Own[f.key]; ok {
			if *f.to, err = tui.Input(f.title, old); err != nil {
				return "", "", "", app.PickErr(err, "значение", nil)
			}
			*f.to = strings.TrimSpace(*f.to)
		}
	}
	return
}
