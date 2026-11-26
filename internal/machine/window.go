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
	pids := holders(r.Listener)
	done, err := closeRow(r, false)
	if err != nil || r.Container != nil {
		return done, err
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
