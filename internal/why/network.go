package why

import (
	"slices"
	"strings"
	"time"

	"github.com/TimurTurdyev/tim/internal/srvinfo"
	"github.com/TimurTurdyev/tim/internal/ui"
)

// history: журнал короче этого не скажет, бывает ли на сайте такая тишина обычно.
const history = 30 * time.Minute

// webs: кто может держать 443, кроме контейнера.
var webs = []string{"nginx", "apache2", "httpd", "caddy", "haproxy", "angie"}

// webDown: с сайтом не соединиться, и 443 на сервере никто не слушает.
func (j *judge) webDown() bool {
	j.a.Who = All
	if j.w.Nginx {
		return j.say("no-https", "nginx работает, но порт 443 не слушает: https на нем не настроен")
	}
	unit, e, many := "", srvinfo.WhyEvent{}, false
	for _, n := range webs {
		if state := j.w.Units[n+".service"]; state == "" || state == "active" {
			continue
		}
		x, _ := j.last(n + ".service")
		if x.Kind == srvinfo.Started {
			x = srvinfo.WhyEvent{}
		}
		many = many || unit != ""
		if unit == "" || x.At.After(e.At) {
			unit, e = n, x
		}
	}
	if b, ok := j.holdsPort("443"); ok && b.State != "running" && (unit == "" || b.Finished.After(e.At)) {
		return j.box(b)
	}
	switch at := e.At; {
	case unit == "" || many && at.IsZero():
		return j.say("no-https", "На сервере никто не слушает порт 443")
	case at.IsZero():
		j.say("web-down", "Не запущен "+unit+": порт 443 никто не слушает")
	case unit == "nginx" && j.w.Emerg.Text != "" && (e.Kind == srvinfo.StartFailed || e.Kind == srvinfo.Failed) && at.Sub(j.w.Emerg.At).Abs() < 15*time.Second:
		j.since(at)
		j.a.Proof = &Proof{Line: srvinfo.Redact(j.w.Emerg.Text), Source: "журнал nginx", At: j.w.Emerg.At}
		j.remote("проверить настройку", "nginx -t", "")
		return j.say("web-conf", "nginx не запустился: не принимает свою настройку")
	default:
		j.since(at)
		j.a.Proof = &Proof{Line: e.Unit + " " + happens[e.Kind], Source: "журнал системы", At: at}
		j.say("web-down", "Веб-сервер "+unit+" "+happens[e.Kind]+": порт 443 никто не слушает")
	}
	j.remote("запустить", "systemctl start", unit)
	return true
}

// since: сайт недоступен с at. Ответов с ошибкой при этом нет, считать нечего.
func (j *judge) since(at time.Time) {
	j.a.Outage = &Outage{From: at, Before: at}
}

// renewed: срок вышел у того, что показывает nginx, а на диске уже новый.
func (j *judge) renewed() bool {
	i := slices.IndexFunc(j.w.Certs, func(c srvinfo.WhyCert) bool {
		return j.r.Leaf != nil && c.Till.After(j.w.Now) && c.Till.Sub(j.r.Leaf.NotAfter).Abs() > time.Hour
	})
	switch {
	case j.a.Key == "cert-name" && i >= 0:
		j.fact("В настройке сайта указан другой сертификат, до " + j.w.Certs[i].Till.Local().Format("02.01.2006") + ": возможно, nginx не перечитал настройку")
		j.remote("попробовать перечитать настройки", "systemctl reload", "nginx")
	case j.a.Key == "cert-expired" && i >= 0:
		c := j.w.Certs[i]
		j.a.Proof = &Proof{Line: c.Path + " действует до " + c.Till.Local().Format("02.01.2006"), Source: "сертификат из настройки nginx", At: j.w.Now}
		j.remote("перечитать настройки", "systemctl reload", "nginx")
		return j.say("cert-reload", "Новый сертификат уже на сервере, но nginx показывает прежний, просроченный")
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
		j.todo("кого и за что забанили", "tim server "+j.alias+" --attacks")
		j.a.Proof = &Proof{Line: "твой адрес запрещает " + strings.Join(j.w.Bans, " и "), Source: "правила доступа", At: j.w.Now}
		return j.say("ban", "Сервер не пускает твой адрес: его запрещает "+j.w.Bans[0])
	}
	if l := j.log(); l != nil && l.Seen > 0 {
		silence := j.w.Now.Sub(l.SeenTil)
		j.fact("Последний чужой запрос дошел в " + stamp(l.SeenTil, j.a.Asked))
		switch {
		case !j.w.Shared && silence <= j.took+3*time.Second:
			j.a.Who = Me
			j.todo("проверить по шагам отсюда", "tim site steps "+j.r.Host)
			return j.say("here-only", "Отсюда с сайтом не соединиться, а другим сервер отвечает")
		case l.Recent >= 100 && l.SeenTil.Sub(l.SeenFrom) >= history && silence > max(3*l.Gap, 10*time.Second):
			j.a.Proof = &Proof{Line: "запросы шли без пауз дольше " + ui.Short(max(l.Gap, time.Second)) + ", теперь тишина " + ui.Short(silence), Source: l.Path, At: l.SeenTil}
			j.a.Who = Others
			j.since(l.SeenTil)
			return j.say("blocked", "Сервер работает, но запросы снаружи до него не доходят")
		}
	}
	j.todo("проверить по шагам отсюда", "tim site steps "+j.r.Host)
	return j.unsure("unreached", "Отсюда с сайтом не соединиться, хотя веб-сервер работает")
}
