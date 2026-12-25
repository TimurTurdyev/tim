package main

import (
	"slices"
	"strings"

	"github.com/TimurTurdyev/tim/internal/paths"
	"github.com/TimurTurdyev/tim/internal/ui"
	"github.com/TimurTurdyev/tim/internal/update"
	"github.com/TimurTurdyev/tim/report"
)

// copyView: окно tim в одном из мест этого Mac.
type copyView struct {
	Path    string `json:"path"`
	Show    string `json:"show"`
	Version string `json:"version"`
	Place   string `json:"place"`
	Note    string `json:"note,omitempty"`
}

// copiesTrouble: окно стоит не в одном месте или не в Программах; ok=false - все хорошо.
func copiesTrouble(list []update.Copy) (trouble, bool) {
	t, ok := update.Plan(list)
	if !ok {
		return trouble{}, false
	}
	out := trouble{ID: "mac:copies", From: fromMac, Level: report.Warn, Title: "tim", Fix: t.Outcome(),
		Text: "на этом Mac " + ui.Count(len(t.Drop)+1, "копия", "копии", "копий"), Why: "Обновляется одна, а открыться может другая, старая"}
	if len(t.Drop) == 0 {
		out.Text, out.Why = "открыт не из Программ", "Там его легко удалить вместе с загрузками"
	}
	if slices.ContainsFunc(list, t.Moves) {
		out.Fix += ". tim закроется и откроется заново"
	}
	if hint := t.Asks(); hint != "" {
		out.Fix += ". " + hint
	}
	var where []string
	for _, c := range list {
		out.Copies = append(out.Copies, copyView{Path: c.Path, Show: paths.Show(c.Path), Version: c.Version, Place: c.Place(), Note: c.Note()})
		if !c.Temporary() { // у временной копии путь каждый раз новый
			where = append(where, c.Path)
		}
	}
	slices.Sort(where)
	out.sign = strings.Join(where, "\n")
	return out, true
}

// keepOne оставляет одно окно. Если уходит папка, из которой запущено это, tim открывается заново из оставшейся.
func (a *desk) keepOne() {
	u := a.updates
	if !u.turn.TryLock() {
		a.say("Сначала закончится обновление")
		return
	}
	defer u.turn.Unlock()
	defer a.loadMac()
	list := u.copies()
	t, ok := update.Plan(list)
	if !ok {
		return
	}
	leaves := slices.ContainsFunc(list, func(c update.Copy) bool { return c.Path == u.bundle && t.Moves(c) })
	if leaves && (a.album.busy() || a.requests.busy()) {
		a.say("tim откроется заново: сначала закончи с картинками и запросами")
		return
	}
	err := u.tidy(t)
	// Встало ли оставшееся, решает его версия: убрать прежнее могло и не выйти.
	p, ok := update.Window(t.To)
	leaves = leaves && ok && p.Version == t.Keep.Version
	if leaves {
		u.bundle = t.To
	}
	switch {
	case err != nil && leaves:
		a.change(func(v *view) { v.Update.Latest, v.Update.State = t.Keep.Version, updateDone })
		a.result("Не все копии убраны", err.Error()+"\n\nТеперь перезапусти tim: кнопка слева внизу.")
		return
	case err != nil:
		a.result("Не все копии убраны", err.Error())
		return
	case leaves:
		u.reopenAt.Store(now())
		a.app.Quit()
		return
	}
	a.say("Осталось одно окно tim")
}

// showCopy показывает копию в Finder; путь - только из найденных.
func (a *desk) showCopy(path string) {
	if slices.ContainsFunc(a.updates.copies(), func(c update.Copy) bool { return c.Path == path }) {
		a.failed(a.app.Env.OpenFileManager(path, true))
	}
}
