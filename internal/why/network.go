package why

import (
	"cmp"
	"net/netip"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/TimurTurdyev/tim/internal/reach"
	"github.com/TimurTurdyev/tim/internal/srvinfo"
	"github.com/TimurTurdyev/tim/internal/ui"
)

// history: журнал короче этого не скажет, бывает ли на сайте такая тишина обычно.
const history = 30 * time.Minute

// day: за сколько скрипт читает журналы.
const day = 24 * time.Hour

// webs: кто может держать 443.
var webs = []string{"nginx", "apache2", "httpd", "caddy", "haproxy", "angie", "docker"}

// heavy: с такой ошибкой веб-сервер не принимает новых соединений.
var heavy = regexp.MustCompile(`\[(?:crit|alert|emerg)\]|worker_connections|Too many open files`)

// portTaken: порт занят - словами nginx и Caddy, потом Apache.
var portTaken = regexp.MustCompile(`:(\d+)(?: failed \(98:|: bind: address already in use)|AH00072: .*:(\d+)\b`)

// webDown: с сайтом не соединиться, и 443 на сервере никто не слушает.
func (j *judge) webDown() bool {
	j.a.Who = All
	unit, e := "", srvinfo.WhyEvent{}
	for _, n := range webs {
		if state := j.w.Units[n+".service"]; state == "" || state == "active" {
			continue
		}
		if x, _ := j.last(n + ".service"); x.Kind == srvinfo.Started || !j.then(x.At) {
			j.fact(n + " не запущен")
		} else if unit == "" || x.At.After(e.At) {
			unit, e = n, x
		}
	}
	if b, ok := j.holdsPort("443"); ok && b.Finished.After(e.At) && (b.State == "restarting" || j.fell(b)) {
		return j.box(b)
	}
	l := j.log()
	if unit == "" && j.w.WebOn {
		for _, s := range j.others() { // 443 мог держать и тот, о ком tim не знает
			j.fact(s)
		}
		if j.w.Block == "exact" || l != nil && l.Seen > 0 {
			return j.say("no-443", j.web()+" работает, но порт 443 на сервере больше никто не слушает")
		}
		return j.say("no-https", j.web()+" работает, но порт 443 не слушает: https на нем не настроен")
	}
	if unit == "" {
		return j.say("web-down", "На сервере никто не слушает порт 443")
	}
	blank := j.lastGood().IsZero()
	if j.fallen(unit, e, "порт 443 никто не слушает"); j.w.WebOn && blank {
		j.a.Sure = Near // ответов сайта журнал не помнит, и держал ли 443 именно он, не видно
		if j.w.Block == "plain" {
			j.fact("В " + j.web() + " этот сайт записан только для http: https за него принимал " + unit + " или он не настроен вовсе")
		}
		return true
	}
	j.since(e.At)
	return true
}

// fallen: служба unit остановилась или не запустилась; so - что из этого следует.
func (j *judge) fallen(unit string, e srvinfo.WhyEvent, so string) bool {
	if emerg := j.w.Emerg; unit == j.w.WebUnit && j.emerged(e) {
		if j.taken() {
			return true
		}
		j.a.Proof = &Proof{Line: srvinfo.Redact(emerg.Text), Source: "журнал " + j.web(), At: emerg.At}
		if j.w.Web == srvinfo.Apache && !confish.MatchString(emerg.Text) {
			return j.say("web-down", j.web()+" не запустился: "+so)
		}
		j.check()
		return j.say("web-conf", j.web()+" не запустился: не принимает свою настройку")
	}
	j.a.Proof = &Proof{Line: e.Unit + " " + happens[e.Kind], Source: "журнал системы", At: e.At}
	j.remote("запустить", "systemctl start", unit)
	if unit != "docker" {
		unit = "Веб-сервер " + unit
	}
	return j.say("web-down", unit+" "+happens[e.Kind]+": "+so)
}

// emerged: последнее, что было с веб-сервером, - неудачный запуск, и причина известна.
func (j *judge) emerged(e srvinfo.WhyEvent) bool {
	return j.w.Emerg.Text != "" && (e.Kind == srvinfo.StartFailed || e.Kind == srvinfo.Failed) && e.At.Sub(j.w.Emerg.At).Abs() < slack
}

// occupied: какой порт помешал веб-серверу запуститься.
func (j *judge) occupied() string {
	if m := portTaken.FindStringSubmatch(j.w.Emerg.Text); m != nil {
		return cmp.Or(m[1], m[2])
	}
	return ""
}

// taken: веб-сервер не запустился, потому что его порт занял кто-то другой.
func (j *judge) taken() bool {
	port := j.occupied()
	e, _ := j.last(j.w.WebUnit + ".service")
	if port == "" || j.w.WebOn || !j.emerged(e) && j.w.Web != srvinfo.Caddy {
		return false
	}
	j.a.Who = All
	if j.emerged(e) {
		j.since(e.At)
	}
	text := j.web() + " не запустился: порт " + port + " занят"
	if by := j.holder(); by != "" && port == "443" {
		text += ", его держит " + by
	}
	j.a.Proof = &Proof{Line: srvinfo.Redact(j.w.Emerg.Text), Source: "журнал " + j.web(), At: j.w.Emerg.At}
	j.remote("посмотреть, кто его занял", "ss -tlnp", "")
	return j.say("port-taken", text)
}

// check: чем проверить настройку веб-сервера.
func (j *judge) check() {
	switch j.w.Web {
	case srvinfo.Nginx:
		j.remote("проверить настройку", "nginx -t", "")
	case srvinfo.Apache:
		j.remote("проверить настройку", "apachectl configtest", "")
	case srvinfo.Caddy:
		j.remote("проверить настройку", "-H -u caddy caddy validate --config /etc/caddy/Caddyfile", "")
	}
}

// asleep: ошибку отдает кто-то впереди, а веб-сервер, в котором настроен сайт, остановился. Был ли он за ним, не видно,
// поэтому это только похоже на причину.
func (j *judge) asleep(by string) bool {
	if j.taken() {
		return true
	}
	e, _ := j.last(j.w.WebUnit + ".service")
	state := j.w.Units[j.w.WebUnit+".service"]
	if by != "" && by != "haproxy" { // caddy или docker могли его заменить
		return false
	}
	if j.w.WebOn || state == "" || state == "active" || j.kind == code && j.r.Status < 500 || len(j.w.Names) == 0 || j.w.Block == "default" ||
		e.Kind == "" || e.Kind == srvinfo.Started || j.w.Now.Sub(e.At) > day || !j.then(e.At) {
		return false
	}
	j.fallen(j.w.WebUnit, e, "этот сайт настроен в нем, а ошибку отдает кто-то перед ним")
	j.a.Sure = Near
	return true
}

// away: сайт открывали по адресу, которого у этого сервера нет. known=false - сверить не с чем.
func (j *judge) away() (addr string, known bool) {
	have := slices.Clone(j.Login)
	for _, s := range j.w.Addrs {
		if a, err := netip.ParseAddr(s); err == nil {
			have = append(have, a.Unmap())
		}
	}
	to := j.r.Addrs
	if j.r.Peer != "" {
		to = []string{j.r.Peer}
	}
	for _, s := range to {
		a, err := netip.ParseAddr(s)
		if a = a.Unmap(); err != nil {
			continue
		}
		if slices.Contains(have, a) {
			return "", true
		}
		if slices.ContainsFunc(have, func(h netip.Addr) bool { return outer(h) && h.Is4() == a.Is4() }) {
			addr, known = s, true
		}
	}
	return addr, known
}

// outer: адрес виден из интернета. 100.64.0.0/10 раздают провайдеры и сети вроде Tailscale.
func outer(a netip.Addr) bool {
	return a.IsGlobalUnicast() && !a.IsPrivate() && !netip.MustParsePrefix("100.64.0.0/10").Contains(a)
}

// closed: с сайтом не соединиться. Сначала сверяем адрес: журналы чужой машины об этом ничего не скажут.
func (j *judge) closed(silent bool) bool {
	if addr, _ := j.away(); addr != "" {
		return j.unsure("not-here", "У сервера "+j.Alias+" нет адреса "+addr+", на который ведет сайт: похоже, соединение принимает другая машина")
	}
	if j.a.Open {
		return j.unsure("flaky", "Сайт открывается не всегда: одна попытка соединиться не прошла, другая прошла")
	}
	switch {
	case j.taken(), j.crowded():
		return true
	case j.r.Stop == reach.TLS:
		return j.handshake()
	case silent:
		return j.webDown()
	}
	return j.unreached()
}

// handshake: порт отвечает, а рукопожатие не проходит. По журналу запросов такое не разобрать: старые соединения живут и дальше.
func (j *judge) handshake() bool {
	if j.uncertified() {
		return true
	}
	for _, e := range j.w.Errors {
		if heavy.MatchString(e.Text) && j.w.Now.Sub(e.Last) < fresh {
			j.fact("В журнале ошибок " + j.web() + ": " + named(e))
			break
		}
	}
	if l := j.log(); l != nil && l.Seen > 0 && !j.w.SoftLog {
		j.fact("Последний чужой запрос по https дошел в " + stamp(l.SeenTil, j.a.Asked))
	}
	j.todo("проверить по шагам отсюда", "tim site steps "+j.r.Host)
	return j.unsure("handshake", "Сервер принимает соединение, а защищенное рукопожатие на нем не проходит")
}

// others: службы, о которых tim ничего не знает, остановленные к началу сбоя.
func (j *judge) others() (out []string) {
	for _, x := range j.w.Events {
		name := strings.TrimSuffix(x.Unit, ".service")
		if e, _ := j.last(x.Unit); e == x && x.Kind != srvinfo.Started && !slices.Contains(webs, name) && j.then(x.At) && len(out) < 2 {
			out = append(out, name+" "+happens[x.Kind]+" в "+stamp(x.At, j.a.Asked))
		}
	}
	return out
}

// since: сайт недоступен с at. Ответов с ошибкой при этом нет, считать нечего.
func (j *judge) since(at time.Time) {
	j.a.Outage = &Outage{From: at, Before: at}
}

// renewed: срок вышел у того, что показывает веб-сервер, а на диске уже новый.
func (j *judge) renewed() bool {
	if j.w.PortBy != j.w.WebUnit { // сертификат показал кто-то другой, и наша настройка о нем не говорит
		return j.a.Key != ""
	}
	switch addr, known := j.away(); {
	case addr != "":
		j.fact("У сервера " + j.Alias + " нет адреса " + addr + ", с которого пришел этот сертификат: его показала другая машина")
		return j.a.Key != ""
	case !known:
		j.fact("Этот сертификат пришел с адреса " + j.r.Peer + ", а есть ли такой у сервера " + j.Alias + ", не видно")
		return j.a.Key != ""
	}
	if l := j.r.Leaf; l != nil && (j.a.Key == "cert-expired" || j.a.Key == "cert-early") && !j.w.Now.Before(l.NotBefore) && !j.w.Now.After(l.NotAfter) {
		j.a.Letter, j.a.Sure, j.a.Who = "", Near, Me
		j.a.Key, j.a.Text = "clock", "По часам сервера сертификат действует: похоже, неверно идут часы этого компьютера"
		return true
	}
	if j.a.Open || j.a.Key == "cert-early" {
		return true
	}
	i := slices.IndexFunc(j.w.Certs, func(c srvinfo.WhyCert) bool {
		return j.r.Leaf != nil && c.Till.After(j.w.Now) && c.Till.Sub(j.r.Leaf.NotAfter).Abs() > time.Hour
	})
	switch {
	case j.a.Key == "cert-name" && i >= 0:
		j.fact("В настройке сайта указан другой сертификат, до " + j.w.Certs[i].Till.Local().Format("02.01.2006") + ": возможно, " + j.web() + " не перечитал настройку")
		j.remote("попробовать перечитать настройки", "systemctl reload", j.w.WebUnit)
	case j.a.Key == "cert-expired" && i >= 0:
		c := j.w.Certs[i]
		j.a.Proof = &Proof{Line: c.Path + " действует до " + c.Till.Local().Format("02.01.2006"), Source: "сертификат из настройки " + j.web(), At: j.w.Now}
		j.remote("перечитать настройки", "systemctl reload", j.w.WebUnit)
		return j.say("cert-reload", "Новый сертификат уже на сервере, но "+j.web()+" показывает прежний, просроченный")
	case j.unrenewed():
	case j.a.Key == "cert-expired" && slices.ContainsFunc(j.w.Certs, func(c srvinfo.WhyCert) bool { return strings.Contains(c.Path, "/letsencrypt/") }):
		j.remote("посмотреть, почему он не продлился", "certbot renew --dry-run", "")
	}
	return j.a.Key != ""
}

// unreached: с сервером не соединиться, а порт на нем слушают. Тишину сравниваем с самой долгой обычной паузой: на
// небольшом сайте и четверть часа без людей ничего не значит.
func (j *judge) unreached() bool {
	if len(j.w.Bans) > 0 {
		j.a.Who = Me
		j.todo("кого и за что забанили", "tim server "+j.Alias+" --attacks")
		j.a.Proof = &Proof{Line: "твой адрес запрещает " + strings.Join(j.w.Bans, " и "), Source: "правила доступа", At: j.w.Now}
		return j.say("ban", "Сервер не пускает твой адрес: его запрещает "+j.w.Bans[0])
	}
	if l := j.log(); l != nil && l.Seen > 0 {
		silence := j.w.Now.Sub(l.SeenTil)
		if !j.w.SoftLog {
			j.fact("Последний чужой запрос по https дошел в " + stamp(l.SeenTil, j.a.Asked))
		}
		switch {
		case !j.w.Shared && j.w.Now.Sub(l.SiteTil) <= j.Took+3*time.Second:
			j.a.Who = Me
			j.todo("проверить по шагам отсюда", "tim site steps "+j.r.Host)
			return j.say("here-only", "Отсюда с сайтом не соединиться, а другим сервер отвечает")
		case !j.w.SoftLog && l.Recent >= 100 && l.SeenTil.Sub(l.SeenFrom) >= history && silence > max(3*l.Gap, 10*time.Second):
			j.a.Proof = &Proof{Line: "запросы шли без пауз дольше " + ui.Short(max(l.Gap, time.Second)) + ", теперь тишина " + ui.Short(silence), Source: l.Path, At: l.SeenTil}
			j.a.Who = Others
			j.since(l.SeenTil)
			return j.say("blocked", "Сервер работает, но запросы снаружи до него не доходят")
		}
	}
	j.todo("проверить по шагам отсюда", "tim site steps "+j.r.Host)
	return j.unsure("unreached", "Отсюда с сайтом не соединиться, хотя веб-сервер работает")
}
