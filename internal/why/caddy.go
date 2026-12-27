package why

import (
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/TimurTurdyev/tim/internal/reach"
	"github.com/TimurTurdyev/tim/internal/srvinfo"
	"github.com/TimurTurdyev/tim/internal/ui"
	"github.com/TimurTurdyev/tim/report"
)

// caddySigns: приметы Caddy. Его строки начинаются сразу с ошибки, без уровня впереди.
var caddySigns = []sign{
	{re: regexp.MustCompile(`^(?:dialing backend: )?dial .*(?i:too many open files)`), key: "limit", text: "{web} достиг предела открытых файлов"},
	{re: regexp.MustCompile(`^(?:dialing backend: )?dial (?:tcp|unix).*connect: (?:connection refused|no such file or directory)`), key: "backend"},
	{re: regexp.MustCompile(`^(?:dialing backend: )?dial unix.*connect: resource temporarily unavailable`), key: "busy", text: "Все процессы приложения заняты, очередь полна"},
	{re: regexp.MustCompile(`^(?:dialing backend: )?dial unix.*connect: permission denied`), key: "socket", text: "{web} не пускают к приложению: нет прав на сокет"},
	{re: regexp.MustCompile(`^(?:dialing backend: )?dial (?:tcp|udp|unix)`), key: "upstream", text: "{web} не достучался до приложения"},
	{re: regexp.MustCompile(`timeout awaiting response headers|^read (?:tcp|unix) .*i/o timeout`), key: "slow", text: "Приложение не успевает ответить"},
	{re: regexp.MustCompile(`^(?:unexpected )?EOF$|^(?:read|write) (?:tcp|unix) .*broken pipe|^aborting with incomplete response`), key: "broke", text: "Приложение оборвало ответ"},
	{re: regexp.MustCompile(`^no upstreams available`), key: "pool", text: "{web} считает все адреса приложения сбойными и временно ничего им не передает"},
	{re: regexp.MustCompile(`^(?:tls: |x509: |remote error: tls: )`), key: "inner-tls", text: "{web} не может установить защищенное соединение с приложением"},
	{re: regexp.MustCompile(`transport connection broken: malformed HTTP|^malformed HTTP`), key: "garbled", text: "Приложение отвечает не по HTTP"},
	{re: regexp.MustCompile(`^(?:invalid byte in chunk length|malformed chunked encoding|too much data|chunked line too long)`), key: "visitor"},
	{re: regexp.MustCompile(`^status \d+ \(caddyhttp\.StaticError`), key: "self", text: "{web} сам отвечает ошибкой: так задано в его настройке"},
}

// refusals: почему сертификата нет, по словам центра сертификатов или самого Caddy. Первое совпадение и есть ответ.
var refusals = []struct {
	re   *regexp.Regexp
	text string
}{
	{regexp.MustCompile(`rateLimited|HTTP 429`), "центр сертификатов временно отказывает, слишком много запросов"},
	{regexp.MustCompile(`acme:error:caa\b`), "запись CAA в DNS домена не разрешает этому центру его выпускать"},
	{regexp.MustCompile(`no solvers available`), "на маску его выдают только с проверкой через DNS, а она не настроена"},
	{regexp.MustCompile(`performing request: .*(?:dial tcp|lookup |i/o timeout|TLS handshake|context deadline exceeded)`), "сервер не достучался до центра сертификатов"},
	{regexp.MustCompile(`serverInternal|HTTP 5\d\d`), "центр сертификатов отвечает ошибкой"},
	{regexp.MustCompile(`acme:error:dns\b|NXDOMAIN|DNS problem|No valid IP addresses`), "центр сертификатов не нашел адрес сайта в DNS"},
	{regexp.MustCompile(`acme:error:connection\b`), "центр сертификатов не достучался до сайта, а для проверки ему нужны порты 80 и 443"},
	{regexp.MustCompile(`acme:error:(?:unauthorized|incorrectResponse|tls)\b`), "проверку домена принял кто-то другой, а не этот Caddy"},
}

// refusal: чем объяснили отказ в сертификате; пусто - не понять.
func (j *judge) refusal() string {
	for _, r := range refusals {
		if r.re.MatchString(j.w.Refused.Whole) {
			return ": " + r.text
		}
	}
	return ""
}

func (j *judge) proofOfRefusal() {
	j.a.Proof = &Proof{Line: j.w.Refused.Text, Source: "журнал " + j.web(), At: j.w.Refused.Last}
}

// uncertified: рукопожатие не проходит, потому что у Caddy нет сертификата для этого имени.
func (j *judge) uncertified() bool {
	if j.w.Web != srvinfo.Caddy || !j.w.WebOn || j.holder() != "" {
		return false
	}
	if j.w.Block == "plain" {
		j.a.Who = All
		return j.say("no-https", "В "+j.web()+" этот сайт записан только для http, а https для него не включен")
	}
	if j.w.Conf == "files" && len(j.w.Names) == 0 {
		return j.unsure("no-site", "На сервере "+j.Alias+" в "+j.web()+" нет такого сайта, поэтому и сертификата для него нет")
	}
	if j.w.Refused.Last.IsZero() || j.w.Refused.Renew || slices.ContainsFunc(j.w.Certs, func(c srvinfo.WhyCert) bool { return c.Till.After(j.w.Now) }) {
		return false
	}
	j.proofOfRefusal()
	j.a.Who = All
	return j.say("cert-none", j.web()+" не смог получить сертификат сайта"+j.refusal())
}

// unrenewed: просроченный сертификат Caddy должен был продлить сам и не смог.
func (j *judge) unrenewed() bool {
	if j.w.Refused.Last.IsZero() || j.a.Key != "cert-expired" {
		return false
	}
	j.proofOfRefusal()
	j.a.Text += ". " + j.web() + " не смог его продлить" + j.refusal()
	return true
}

// itself: эту страницу Caddy закрывает сам, приложение ни при чем.
func (j *judge) itself() bool {
	n := j.w.SelfCode
	if j.kind != code || n == "" || n != strconv.Itoa(j.r.Status) || j.w.Lost.How != "" { // о 404 точнее скажет refused
		return false
	}
	j.a.Proof = &Proof{Line: "на эту страницу " + j.web() + " всегда отвечает кодом " + n, Source: "настройка " + j.web(), At: j.w.Now}
	return j.say("self", j.web()+" сам отвечает ошибкой "+n+": так задано в его настройке")
}

// awaited: Caddy ждет приложение без предела и ничего об этом не пишет. Без журнала запросов улики не будет, поэтому это
// только похоже на причину: сервер тот самый, приложение слушает, а ответа нет. Улика бывает от съемки.
func (j *judge) awaited() bool {
	if j.w.Web != srvinfo.Caddy || j.kind != hang || j.log() != nil || j.holder() != "" || !j.tied() || len(j.w.Backends) == 0 ||
		slices.ContainsFunc(j.w.Backends, func(b srvinfo.WhyBackend) bool { return b.State != "listen" }) {
		return false
	}
	if j.oneOf() {
		if j.fact(j.whichOne()); j.keeper() == "" {
			return false
		}
	}
	j.say("slow", "Приложение приняло запрос и не ответило за "+ui.Short(reach.Usual.HTTP))
	if j.sighted() {
		return true
	}
	j.a.Sure = Near
	j.fact(j.web() + " о таком ожидании ничего не пишет, а журнал запросов у сайта не ведется: улики нет")
	return true
}

// oneOf: запрос проходит через несколько программ по очереди: первой бывает служба входа, и молчать может любая.
func (j *judge) oneOf() bool { return j.w.Web == srvinfo.Caddy && len(j.w.Backends) > 1 }

func (j *judge) whichOne() string {
	var list []string
	for _, b := range j.w.Backends {
		list = append(list, strings.TrimPrefix(b.Addr, "unix:"))
	}
	said := "Кто из них молчит, не видно"
	if to := j.keeper(); to != "" {
		said = "Запрос стоит у " + to
	}
	return "За ответом " + j.web() + " ходит по нескольким адресам: " + strings.Join(list, ", ") + ". " + said
}

// mayRefuse: такой код веб-сервер может отдать и сам, по условию из своей настройки.
func (j *judge) mayRefuse() bool {
	return slices.Contains(j.w.SelfMaybe, "any") || slices.Contains(j.w.SelfMaybe, strconv.Itoa(j.r.Status))
}

// unwritten: Caddy пишет о своих ошибках 5xx всегда, и раз записи о нашем запросе нет, код отдал не он.
func (j *judge) unwritten() bool {
	switch {
	case j.w.Web != srvinfo.Caddy || !j.w.WebOn || j.holder() != "" || !j.tied():
		return false
	case j.r.Status < 500:
		j.fact("О кодах 4xx " + j.web() + " в журнал ошибок не пишет")
		return true
	case j.blindErrors():
		return false
	}
	j.fact(j.web() + " своей ошибки на наш запрос не записал: код " + strconv.Itoa(j.r.Status) + " отдало приложение или правило в его настройке")
	if slices.ContainsFunc(j.w.Backends, func(b srvinfo.WhyBackend) bool { return strings.Contains(b.Program+b.Unit, "fpm") }) {
		j.fact("Ошибок PHP " + j.web() + " не видит: они попадают в файл, только если в php.ini задан error_log")
	}
	return true
}

// caddyFacts: обстоятельства, о которых у других веб-серверов говорит журнал запросов.
func (j *judge) caddyFacts() {
	if j.w.Web != srvinfo.Caddy {
		return
	}
	if e := j.w.Reload; j.w.WebOn && !e.At.IsZero() {
		j.fact("В " + stamp(e.At, j.a.Asked) + " " + j.web() + " не принял новую настройку и работает с прежней: " + e.Text)
	}
	if j.kind == code && j.a.Sure != Seen && j.mayRefuse() {
		j.fact("В настройке " + j.web() + " есть правило, которое само отвечает ошибкой, но выполнено ли его условие, отсюда не видно")
	}
	if !j.answered() || j.log() != nil {
		return
	}
	if j.a.Who == Nobody && j.w.Hurt > 0 && j.a.Sure == Seen {
		j.a.Who = Others
	}
	for _, e := range j.w.Errors {
		if j.a.Proof != nil && !e.Mine && alike(e.Text, j.a.Proof.Line) {
			text, from := j.times(e.Count), j.w.ErrorsSince
			if !from.After(j.w.Now.Add(-day)) {
				text += ", впервые в " + stamp(e.First, j.a.Asked)
			} else if e.First.Sub(from) > time.Minute {
				text = ui.Count(e.Count, "раз", "раза", "раз") + ", впервые в " + stamp(e.First, j.a.Asked) + ", а журнал прочитан только с " + stamp(from, j.a.Asked)
			}
			j.fact("Другие запросы получили то же: " + text)
		}
	}
	if j.a.Key == "silent" || j.a.Key == "upstream" {
		for _, s := range j.others() {
			j.fact(s)
		}
	}
}

// caddyDay: журнала запросов у Caddy по умолчанию нет, но свои ошибки он пишет всегда.
func (d *Day) caddyDay(j *judge) {
	if j.w.Web != srvinfo.Caddy || j.log() != nil {
		return
	}
	n, first, last := 0, j.w.Now, j.w.Now.Add(-day)
	for _, e := range j.w.Errors {
		n += e.Count
		if e.First.Before(first) {
			first = e.First
		}
		if e.Last.After(last) {
			last = e.Last
		}
	}
	switch {
	case n > 0 && d.Level == report.Skip:
		d.Level = report.Warn
		d.Text = j.web() + " записал " + ui.Count(n, "ошибку", "ошибки", "ошибок") + " с " + stamp(first, d.Asked) + " до " + stamp(last, d.Asked)
		d.Facts = append(d.Facts, "Журнал запросов у сайта не ведется, поэтому падал ли он целиком и сколько это длилось, не видно")
	case n == 0 && !j.blindErrors():
		since := "за сутки"
		switch from := j.w.ErrorsSince; {
		case from.IsZero():
			d.Facts = append(d.Facts, "В журнале нет ни одной строки "+j.web()+": были ли ошибки, по нему не видно")
			return
		case from.After(j.w.Now.Add(-day)):
			since = "с " + stamp(from, d.Asked) + ", откуда помнит журнал,"
		}
		said := "Своих ошибок " + j.web() + " " + since + " не записал"
		if j.w.Odd > 0 {
			said = "Ошибки " + j.web() + " " + since + " записал только на испорченные запросы роботов, " + ui.Count(j.w.Odd, "раз", "раза", "раз")
		}
		d.Facts = append(d.Facts, said+", а коды, которые отдало приложение, он не пишет")
	}
	for _, e := range j.w.Errors[:min(5, len(j.w.Errors))] {
		text := named(e)
		if i := signOf(e); i >= 0 {
			text += ". " + j.was(signs[i], e, srvinfo.WhyEpisode{From: e.First, Last: e.Last})
		}
		d.Facts = append(d.Facts, ui.Count(e.Count, "раз", "раза", "раз")+" с "+stamp(e.First, d.Asked)+" до "+stamp(e.Last, d.Asked)+": "+text)
	}
}
