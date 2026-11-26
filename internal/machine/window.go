package machine

import (
	"cmp"
	"slices"
	"time"

	"github.com/TimurTurdyev/tim/internal/netinfo"
	"github.com/TimurTurdyev/tim/internal/procs"
	"github.com/TimurTurdyev/tim/internal/runner"
	"github.com/TimurTurdyev/tim/internal/sysinfo"
	"github.com/TimurTurdyev/tim/internal/ui"
)

// Why: почему процесс считается забытым; пусто - не забыт.
func (r PortRow) Why() string {
	if !r.Forgotten(ForgottenAfter) {
		return ""
	}
	return forgottenWhy(r)
}

// Engine: порт держит сам Docker или OrbStack, а не контейнер: его остановка погасила бы все контейнеры.
func (r PortRow) Engine() bool {
	return r.Container == nil && sysinfo.DockerProxy(r.Proc.Command)
}

// Neighbours: чужие процессы на том же порту - слушают его на другом адресе. Остановка строки их не трогает.
func (r PortRow) Neighbours() []procs.Proc {
	if len(r.Listener.PIDs) < 2 {
		return nil
	}
	info := procs.Info(r.Listener.PIDs)
	var out []procs.Proc
	for _, pid := range strangers(r.Listener.PID, r.Listener.PIDs, info) {
		out = append(out, info[pid])
	}
	return out
}

// strangers: кто из держащих порт не родня main - не предок, не потомок и не такой же воркер.
func strangers(main string, pids []string, info map[string]procs.Proc) []string {
	kin := map[string]bool{main: true}
	for grown := true; grown; {
		grown = false
		for _, pid := range pids {
			if kin[pid] {
				continue
			}
			p := info[pid]
			related := kin[p.PPID] || p.Args != "" && p.Args == info[main].Args
			for k := range kin {
				related = related || info[k].PPID == pid
			}
			if related {
				kin[pid], grown = true, true
			}
		}
	}
	return slices.DeleteFunc(slices.Clone(pids), func(pid string) bool { return kin[pid] })
}

// Stop без вопросов: r - строка, которую видел человек. С тех пор порт мог занять другой процесс, поэтому
// список снимается заново. Перезапустил родитель - останавливается и он, как в tim port <n> kill.
func Stop(r PortRow) (string, error) {
	now := PortsFull(nil)
	i := slices.IndexFunc(now, r.same)
	switch {
	case i < 0:
		return "", ui.Errorf("порт %s уже держит другой процесс или никто, ничего не остановлено", r.Port)
	case now[i].Engine():
		return "", ui.Errorf("это движок контейнеров, его остановка погасила бы их все")
	}
	r = now[i]
	alien := strangers(r.Listener.PID, r.Listener.PIDs, procs.Info(r.Listener.PIDs))
	r.Listener.PIDs = slices.DeleteFunc(slices.Clone(r.Listener.PIDs), func(pid string) bool { return slices.Contains(alien, pid) })
	pids := holders(r.Listener)
	done, err := closeRow(r, false)
	if err != nil || r.Container != nil {
		return done, err
	}
	if len(alien) > 0 { // порт остается занят соседом, смотрим, кто его держит
		time.Sleep(time.Second)
		l, _ := netinfo.PortBusy(r.Port)
		if slices.ContainsFunc(l.PIDs, func(pid string) bool { return slices.Contains(pids, pid) }) {
			return "", ui.Errorf("процесс %s не послушался", r.Listener.PID)
		}
		return done, nil
	}
	fresh, again, ok := respawned(r.Port, pids, 2*time.Second)
	if ok {
		if !signalable(again.PPID) {
			parent := procs.Info([]string{again.PPID})[again.PPID]
			return "", ui.Errorf("порт %s поднят заново, его перезапускает %s: останови саму службу", r.Port, cmp.Or(shortCommand(parent), "система"))
		}
		if _, err := runner.Quiet("kill", append([]string{"-TERM", again.PPID}, fresh...)...); err != nil {
			return "", err
		}
		time.Sleep(time.Second)
	}
	if l, busy := netinfo.PortBusy(r.Port); busy {
		return "", ui.Errorf("порт %s еще занят (pid %s): процесс не послушался", r.Port, l.PID)
	}
	return done, nil
}

// same: та же строка в свежем списке - тот же процесс с той же командой на том же порту.
func (r PortRow) same(o PortRow) bool {
	return o.Port == r.Port && o.Listener.PID == r.Listener.PID && o.Args == r.Args && o.Kind == r.Kind
}
