package machine

import (
	"slices"
	"strconv"
	"strings"
	"sync"

	"github.com/TimurTurdyev/tim/internal/procs"
	"github.com/TimurTurdyev/tim/internal/ui"
)

// asked: кто позвал tim. Человеку запретов нет.
var asked = sync.OnceValue(procs.Asked)

// spared: что агент останавливать не стал.
type spared struct {
	what string // чье это
	some bool   // остановить можно остальное
	self bool
}

// spare отделяет чужое: агент гасит свое и ничье, а работу другой открытой сессии не трогает. Среди совпавших
// есть свои - остаются только они. foreign - человек велел гасить и чужое.
func spare(pids []string, foreign bool) ([]string, *spared) {
	me := asked()
	if me == nil || len(pids) == 0 {
		return pids, nil
	}
	claims, agents := me.Claims(pids)
	stop, left := sift(pids, claims, foreign)
	if unseen := slices.DeleteFunc(slices.Clone(stop), func(pid string) bool { return claims[pid] != procs.Unknown }); len(unseen) > 0 {
		ui.Println(ui.Warn("кто запустил " + pidsText(unseen) + ", не видно: возможно, человек"))
	}
	if len(left) == 0 {
		return stop, nil
	}
	return stop, &spared{what: whose(left[0], claims, agents), some: len(stop) > 0, self: claims[left[0]] == procs.Self}
}

// sift: что остановить и что оставить.
func sift(pids []string, claims map[string]procs.Claim, foreign bool) (stop, left []string) {
	mine := false
	for _, pid := range pids {
		mine = mine || claims[pid] == procs.Mine
	}
	for _, pid := range pids {
		c := claims[pid]
		switch {
		case c == procs.Self, !foreign && (c == procs.Theirs || c == procs.Shared || mine && c != procs.Mine):
			left = append(left, pid)
		default:
			stop = append(stop, pid)
		}
	}
	return stop, left
}

func whose(pid string, claims map[string]procs.Claim, agents map[string]procs.Agent) string {
	switch claims[pid] {
	case procs.Self:
		return "pid " + pid + " держит эту же сессию"
	case procs.Theirs:
		return "pid " + pid + " поднял другой агент, он работает: " + AgentText(agents[pid])
	case procs.Shared:
		return "внутри pid " + pid + " работает другой агент"
	}
	return "pid " + pid + " не из этой сессии"
}

func (s *spared) err(what string) error {
	if s.self {
		return ui.Verdict{Msg: what + ": не остановлено, " + s.what}
	}
	return ui.Verdict{Msg: what + ": чужое не остановлено, " + s.what + ". Если так велел человек - добавь --foreign"}
}

// keepOwn: из процессов программы остаются те, что агенту можно закрыть. Урезанную программу закрываем сигналом:
// Cmd+Q закрыл бы ее целиком.
func keepOwn(a procs.App, foreign bool) (procs.App, *spared) {
	pids := make([]string, len(a.Procs))
	for i, p := range a.Procs {
		pids[i] = p.PID
	}
	stop, left := spare(pids, foreign)
	if left == nil {
		return a, nil
	}
	keep := " " + strings.Join(stop, " ") + " "
	out := procs.App{Name: a.Name, Main: a.Main}
	for _, p := range a.Procs {
		if strings.Contains(keep, " "+p.PID+" ") {
			out.Procs = append(out.Procs, p)
			out.RSS += p.RSS
			out.CPU += p.CPU
		}
	}
	return out, left
}

// mineOf: для --json: своя ли строка для позвавшего агента; nil - позвал человек.
func mineOf(rows []PortRow) map[string]bool {
	me := asked()
	if me == nil {
		return nil
	}
	var pids []string
	for _, r := range rows {
		if _, err := strconv.Atoi(r.Listener.PID); err == nil {
			pids = append(pids, r.Listener.PID)
		}
	}
	claims, _ := me.Claims(pids)
	out := map[string]bool{}
	for pid, c := range claims {
		out[pid] = c == procs.Mine
	}
	return out
}
