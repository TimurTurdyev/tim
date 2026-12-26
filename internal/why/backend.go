package why

import (
	"net/netip"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/TimurTurdyev/tim/internal/srvinfo"
)

var digits = regexp.MustCompile(`(\d)\.?(\d+)`)

// backend: по адресу addr никто не отвечает - чей он и что с ним стало.
func (j *judge) backend(addr string) bool {
	if pool := j.w.Pools[addr]; len(pool) > 0 { // в журнале бывает имя upstream вместо адреса
		addr = pool[0]
		if i := slices.IndexFunc(pool, func(a string) bool { return j.silent(a) }); i >= 0 {
			addr = pool[i]
		}
	}
	if !j.here(addr) {
		if _, err := netip.ParseAddrPort(addr); err != nil {
			return j.say("silent", "nginx не нашел ни одного живого сервера за "+addr)
		}
		return j.say("upstream", "nginx не достучался до "+addr+", что там - отсюда не видно")
	}
	unit := j.unitOf(addr)
	switch b, ok := j.boxAt(addr); {
	case !ok:
	case b.State != "exited" && (b.State != "created" || unit == ""), b.State == "exited" && j.stoppedThen(b):
		return j.box(b)
	case b.State == "exited":
		j.fact("С этим портом есть контейнер " + b.Name + ", но остановился он не к началу сбоя, а в " + stamp(b.Finished, j.a.Asked))
	}
	if unit == "" {
		return j.say("silent", "По адресу "+strings.TrimPrefix(addr, "unix:")+" никто не отвечает")
	}
	return j.unit(unit)
}

func (j *judge) unit(unit string) bool {
	name, state := strings.TrimSuffix(unit, ".service"), j.w.Units[unit]
	look := func() {
		if srvinfo.UnitName(name) {
			j.todo("посмотреть его журнал", "tim server "+j.alias+" --run unit "+name)
		}
	}
	e, stale := j.last(unit)
	if state == "active" || state == "" && (e.Kind == "" || e.Kind == srvinfo.Started) {
		look()
		return j.say("silent", name+" не принимает соединения")
	}
	j.remote("запустить", "systemctl start", name)
	k, killed := j.killed(unit)
	switch {
	case stale:
		return j.say("down", "После перезагрузки сервера в "+stamp(j.w.Boot, j.a.Asked)+" не запустился "+name)
	case e.Kind == srvinfo.OutOfMemory || e.Result == "oom-kill":
		if killed {
			j.fact(k.Text)
		}
		j.todo("кого еще останавливало ядро", "tim server "+j.alias+" --run oom")
		if killed && k.Limit {
			return j.say("memory", "Не запущен "+name+": превысил свой предел памяти, и ядро его остановило")
		}
		return j.say("memory", "Не запущен "+name+": серверу не хватило памяти, и ядро его остановило")
	case e.Kind == "" || e.Kind == srvinfo.Started:
		return j.say("down", "Не запущен "+name)
	case e.Kind != srvinfo.Stopped:
		look()
	}
	return j.say("down", "Не запущен "+name+": "+happens[e.Kind]+" в "+stamp(e.At, j.a.Asked))
}

// boxAt: контейнер, который принимает запросы по addr. Старые остановленные с тем же портом - в последнюю очередь.
func (j *judge) boxAt(addr string) (srvinfo.WhyBox, bool) {
	host, port := split(addr)
	for _, b := range j.w.Boxes {
		if slices.Contains(b.Addrs, host) {
			return b, true
		}
	}
	return j.holdsPort(port)
}

func (j *judge) holdsPort(port string) (best srvinfo.WhyBox, ok bool) {
	weight := func(b srvinfo.WhyBox) int { return slices.Index([]string{"exited", "restarting", "running"}, b.State) }
	for _, b := range j.w.Boxes {
		if port == "" || !slices.Contains(b.Ports, port) {
			continue
		}
		if !ok || weight(b) > weight(best) || weight(b) == weight(best) && b.Finished.After(best.Finished) {
			best, ok = b, true
		}
	}
	return best, ok
}

// stoppedThen: контейнер остановился между последним хорошим ответом и первой ошибкой, значит, он и работал до сбоя.
func (j *judge) stoppedThen(b srvinfo.WhyBox) bool {
	const slack = 10 * time.Second
	from := time.Time{}
	if j.a.Outage != nil {
		from = j.a.Outage.From
	} else {
		for _, e := range j.w.Errors {
			if e.Addr != "" && (from.IsZero() || e.First.Before(from)) {
				from = e.First
			}
		}
	}
	good := j.lastGood()
	if good.IsZero() {
		good = j.w.Now.Add(-24 * time.Hour)
	}
	return !b.Finished.IsZero() && !from.IsZero() && !b.Finished.After(from.Add(slack)) && !b.Finished.Before(good.Add(-slack))
}

func (j *judge) box(b srvinfo.WhyBox) bool {
	k, killed := j.killed(b.ID)
	switch {
	case b.State == "running":
		j.remote("посмотреть его журнал", "docker logs --tail 50", b.Name)
		return j.say("silent", "Контейнер "+b.Name+" работает, но его порт не отвечает")
	case b.State == "restarting":
		j.remote("посмотреть, почему он падает", "docker logs --tail 50", b.Name)
		return j.say("crash", "Контейнер "+b.Name+" падает и перезапускается")
	case b.State == "paused":
		j.remote("продолжить", "docker unpause", b.Name)
		return j.say("down", "Контейнер "+b.Name+" поставлен на паузу")
	case b.Finished.IsZero():
		j.remote("запустить", "docker start", b.Name)
		return j.say("down", "Контейнер "+b.Name+" создан, но не запускался")
	case b.Memory || killed && b.Finished.Sub(k.At).Abs() < 10*time.Second:
		if killed {
			j.fact(k.Text)
		}
		j.remote("запустить", "docker start", b.Name)
		return j.say("memory", "Не запущен контейнер "+b.Name+": ему не хватило памяти, и ядро его остановило")
	}
	j.remote("запустить", "docker start", b.Name)
	return j.say("down", "Не запущен контейнер "+b.Name+": остановился в "+stamp(b.Finished, j.a.Asked)+", код "+strconv.Itoa(b.Code))
}

func (j *judge) silent(addr string) bool {
	return slices.ContainsFunc(j.w.Backends, func(b srvinfo.WhyBackend) bool { return b.Addr == addr && b.State == "silent" })
}

// last: что случилось со службой после ее последнего запуска; stale - это было еще до перезагрузки сервера.
func (j *judge) last(unit string) (e srvinfo.WhyEvent, stale bool) {
	for _, x := range j.w.Events {
		switch {
		case x.Unit != unit:
		case x.Kind == srvinfo.Started:
			e = x
		case e.Kind == srvinfo.OutOfMemory && x.Kind != srvinfo.StartFailed || e.Kind == srvinfo.Failed && x.Kind == srvinfo.Stopped:
			// остановку после падения и нехватки памяти пишет сам systemd
		default:
			e = x
		}
	}
	return e, !e.At.IsZero() && e.At.Before(j.w.Boot) && j.w.Units[unit] != "active"
}

func (j *judge) killed(group string) (srvinfo.WhyKill, bool) {
	for i := len(j.w.Kills) - 1; i >= 0 && group != ""; i-- {
		if strings.Contains(j.w.Kills[i].Group, group) {
			return j.w.Kills[i], true
		}
	}
	return srvinfo.WhyKill{}, false
}

// unitOf: служба, которая слушает addr. Когда ее нет, имя подсказывает сокет: php8.2-fpm.sock, php82.sock.
func (j *judge) unitOf(addr string) string {
	for _, b := range j.w.Backends {
		if b.Addr == addr && b.Unit != "" {
			return b.Unit
		}
	}
	sock, ok := strings.CutPrefix(addr, "unix:")
	if !ok {
		return ""
	}
	known := []string{}
	for u := range j.w.Units {
		known = append(known, u)
	}
	for _, e := range j.w.Events {
		known = append(known, e.Unit)
	}
	slices.Sort(known)
	known = slices.Compact(known)
	base := strings.TrimSuffix(sock[strings.LastIndexByte(sock, '/')+1:], ".sock")
	if slices.Contains(known, base+".service") {
		return base + ".service"
	}
	fpm := slices.DeleteFunc(known, func(u string) bool { return !strings.Contains(u, "fpm") })
	if v := digits.FindStringSubmatch(sock); v != nil {
		fpm = slices.DeleteFunc(fpm, func(u string) bool { m := digits.FindStringSubmatch(u); return m == nil || m[1]+m[2] != v[1]+v[2] })
	}
	if len(fpm) == 1 {
		return fpm[0]
	}
	return ""
}

// here: адрес этой же машины или контейнера на ней.
func (j *judge) here(addr string) bool {
	host, _ := split(addr)
	return strings.HasPrefix(addr, "unix:") || strings.HasPrefix(host, "127.") || host == "localhost" || host == "::1" || slices.Contains(j.w.Addrs, host) ||
		slices.ContainsFunc(j.w.Boxes, func(b srvinfo.WhyBox) bool { return slices.Contains(b.Addrs, host) })
}

// split: у сокета порта нет.
func split(addr string) (host, port string) {
	i := strings.LastIndexByte(addr, ':')
	if i < 0 || strings.HasPrefix(addr, "unix:") {
		return addr, ""
	}
	return strings.Trim(addr[:i], "[]"), addr[i+1:]
}
