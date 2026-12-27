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
	if !j.here(addr) {
		return j.say("upstream", j.web()+" не достучался до "+addr+", что там - отсюда не видно")
	}
	unit := j.unitOf(addr)
	at := slices.IndexFunc(j.w.Backends, func(b srvinfo.WhyBackend) bool { return b.Addr == addr })
	listens := at >= 0 && j.w.Backends[at].State == "listen" && (j.w.Units[unit] == "" || j.w.Units[unit] == "active")
	switch b, ok := j.boxAt(addr); {
	case listens && (!ok || b.State != "restarting"):
		return j.say("silent", "По адресу "+strings.TrimPrefix(addr, "unix:")+" никто не отвечал, а сейчас там уже слушают: приложение перезапускается или только что поднялось")
	case !ok:
	case b.State != "exited" && (b.State != "created" || unit == ""), j.fell(b):
		return j.box(b)
	case b.State == "exited" && j.lastGood().IsZero():
		j.fact("С этим портом есть контейнер " + b.Name + ", остановился он в " + stamp(b.Finished, j.a.Asked) + ", а когда начался сбой, не видно")
	case b.State == "exited":
		j.fact("С этим портом есть контейнер " + b.Name + ", но остановился он не к началу сбоя, а в " + stamp(b.Finished, j.a.Asked))
	}
	path, sock := strings.CutPrefix(addr, "unix:")
	if sock && unit != "" && j.w.Units[unit] == "active" && at >= 0 && j.w.Backends[at].Socket == "no" {
		name := strings.TrimSuffix(unit, ".service")
		j.remote("посмотреть, какие сокеты есть", "ss -xlp", "")
		return j.say("silent", "Сокета "+path+" нет, хотя "+name+" работает: в его настройке указан другой")
	}
	if e, ok := j.fall("docker.service"); ok && unit == "" && !sock && j.w.Units["docker.service"] != "active" {
		j.remote("запустить", "systemctl start", "docker")
		return j.say("silent", "По адресу "+path+" никто не отвечает, а docker "+happens[e.Kind]+" в "+stamp(e.At, j.a.Asked))
	}
	if unit == "" {
		return j.say("silent", "По адресу "+path+" никто не отвечает")
	}
	return j.unit(unit)
}

// fell: контейнер остановился к началу сбоя. Или его запускали уже во время сбоя, и он остановился снова.
func (j *judge) fell(b srvinfo.WhyBox) bool {
	from := j.began()
	return b.State == "exited" && (j.then(b.Finished) || !from.IsZero() && b.Started.After(from))
}

// fall: остановка или падение службы к началу сбоя, даже если потом ее пробовали поднять. Остановку systemd пишет в конце,
// а отвечать служба перестает раньше.
func (j *judge) fall(unit string) (srvinfo.WhyEvent, bool) {
	from := j.began()
	i := slices.IndexFunc(j.w.Events, func(e srvinfo.WhyEvent) bool {
		return e.Unit == unit && e.Kind != srvinfo.Started && (j.then(e.At) || !from.IsZero() && e.At.After(from) && e.At.Sub(from) <= 90*time.Second)
	})
	if i < 0 {
		return srvinfo.WhyEvent{}, false
	}
	return j.w.Events[i], true
}

// peers: адреса того же приложения. В журнале бывает имя upstream вместо адреса, а localhost - это сразу два адреса.
func (j *judge) peers(addr string) (out []string) {
	host, port := split(addr)
	for _, b := range j.w.Backends {
		h, p := split(b.Addr)
		same := b.Addr == addr || h == addr || p == port && loop(h) && loop(host)
		for name, pool := range j.w.Pools {
			same = same || slices.Contains(pool, b.Addr) && (name == addr || slices.Contains(pool, addr))
		}
		if same {
			out = append(out, b.Addr)
		}
	}
	return out
}

func loop(host string) bool {
	return host == "localhost" || host == "::1" || strings.HasPrefix(host, "127.")
}

// spared: на addr никого нет, но рядом то же приложение слушает, и веб-сервер ушел бы туда. Caddy сам не уходит.
func (j *judge) spared(addr string) bool {
	return j.w.Web != srvinfo.Caddy && j.silent(addr) && slices.ContainsFunc(j.peers(addr), func(a string) bool {
		return slices.ContainsFunc(j.w.Backends, func(b srvinfo.WhyBackend) bool { return b.Addr == a && b.State == "listen" })
	})
}

// dead: веб-сервер отдает запросы только туда, где никто не слушает; первый такой адрес.
func (j *judge) dead() string {
	if len(j.w.Backends) == 0 || slices.ContainsFunc(j.w.Backends, func(b srvinfo.WhyBackend) bool { return b.State != "silent" }) {
		return ""
	}
	return j.w.Backends[0].Addr
}

func (j *judge) unit(unit string) bool {
	name, state := strings.TrimSuffix(unit, ".service"), j.w.Units[unit]
	look := func() {
		if srvinfo.UnitName(name) {
			j.todo("посмотреть его журнал", "tim server "+j.Alias+" --run unit "+name)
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
		j.todo("кого еще останавливало ядро", "tim server "+j.Alias+" --run oom")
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
	case killed && b.Finished.Sub(k.At).Abs() < slack:
		j.fact(k.Text)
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
	if !strings.Contains(sock, "php") && !strings.Contains(sock, "fpm") { // puma и gunicorn тоже слушают сокеты
		return ""
	}
	fpm := slices.DeleteFunc(known, func(u string) bool { // notify@php8.2-fpm.service - не PHP, а сообщение о нем
		name, _, _ := strings.Cut(u, "@")
		return !strings.Contains(name, "fpm")
	})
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
	return strings.HasPrefix(addr, "unix:") || loop(host) || slices.Contains(j.w.Addrs, host) || j.bridged(host) ||
		slices.ContainsFunc(j.w.Boxes, func(b srvinfo.WhyBox) bool { return slices.Contains(b.Addrs, host) })
}

// bridged: адрес из сети контейнеров. У остановленного контейнера своего адреса уже нет, остается только мост docker.
func (j *judge) bridged(host string) bool {
	a, err := netip.ParseAddr(host)
	if err != nil || !a.Is4() || len(j.w.Boxes) == 0 {
		return false
	}
	return slices.ContainsFunc(j.w.Addrs, func(s string) bool {
		b, err := netip.ParseAddr(s)
		if err != nil || !b.Is4() || !b.IsPrivate() {
			return false
		}
		x, y := a.As4(), b.As4()
		return y[0] == 172 && y[2] == 0 && y[3] == 1 && x[0] == y[0] && x[1] == y[1]
	})
}

// split: у сокета порта нет.
func split(addr string) (host, port string) {
	i := strings.LastIndexByte(addr, ':')
	if i < 0 || strings.HasPrefix(addr, "unix:") {
		return addr, ""
	}
	return strings.Trim(addr[:i], "[]"), addr[i+1:]
}
