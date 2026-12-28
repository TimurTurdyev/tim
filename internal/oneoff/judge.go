package oneoff

import (
	"crypto/x509"
	"errors"
	"fmt"
	"net"
	"net/netip"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/TimurTurdyev/tim/internal/health"
	"github.com/TimurTurdyev/tim/internal/inspect"
	"github.com/TimurTurdyev/tim/internal/reach"
	"github.com/TimurTurdyev/tim/internal/ui"
	"github.com/TimurTurdyev/tim/report"
)

const day = "02.01.2006"

func (l *Look) judge(now time.Time) {
	l.settle()
	for i, t := range l.Speed {
		if t.State == Asking {
			l.Speed[i].State = Skipped
		}
	}
	l.Verdict = l.site(now)
	l.Notes = l.notes(now)
	l.Parts, l.Tabs = l.parts(), l.tabs()
}

// settle: "имени нет" верно, только если ни один ответ этому не противоречит. Иначе такой ответ - не знание, а вопрос.
func (l *Look) settle() {
	gone, there := false, false
	for _, r := range l.Records {
		gone = gone || r.missing
		there = there || !r.missing && (r.State == Found || r.State == Absent)
	}
	l.Missing, l.Split = gone && !there, gone && there
	if !l.Split {
		return
	}
	for i, r := range l.Records {
		if r.missing {
			l.Records[i].State, l.Records[i].Why = Unknown, "DNS сказал, что такого имени нет, а на другой вопрос ответил"
		}
	}
}

func bad(key, text, why, fix string) Verdict {
	return Verdict{Level: report.Bad, Key: key, Sure: true, Text: text, Why: why, Fix: fix}
}

func unsure(key string, l report.Level, text, why, fix string) Verdict {
	return Verdict{Level: l, Key: key, Text: text, Why: why, Fix: fix}
}

// site: открывается ли сайт, а если нет - на чем все кончилось.
func (l *Look) site(now time.Time) Verdict {
	a, aaaa, cname := l.record("A"), l.record("AAAA"), l.record("CNAME")
	switch {
	case l.Missing:
		fix := "Проверить написание имени, срок регистрации домена и серверы DNS у регистратора"
		if l.Zone != "" && l.Zone != l.Host {
			fix = "Добавить имя в DNS домена " + Show(l.Zone) + ": запись A с адресом сервера или CNAME"
		}
		return bad("missing", "Такого имени нет в DNS", "Публичный DNS отвечает, что имя "+l.Show+" не существует. Открыть по нему сайт нельзя", fix)
	case len(l.addrs()) > 0 && len(l.public()) == 0 && (a.State == Unknown || aaaa.State == Unknown):
		return unsure("unknown", report.Warn, "Открывается ли сайт, узнать не удалось: DNS ответил не на все", "Найден только внутренний адрес, а про остальные ответа не было. Внешний адрес у сайта может быть", "Повторить проверку")
	case len(l.addrs()) > 0 && len(l.public()) == 0:
		return bad("inner", "В DNS указан внутренний адрес: из интернета сайт по нему не открыть", "Такой адрес работает только внутри своей сети. Соединяться с ним проверка не стала",
			"Указать в записи A внешний адрес сервера сайта")
	case len(l.addrs()) > 0:
		return l.https(now)
	case l.Split && (a.State == Unknown || aaaa.State == Unknown):
		return unsure("split", report.Warn, "DNS отвечает об этом имени противоречиво", "На один вопрос он говорит, что имени нет, на другой - что оно есть. Адрес сайта так узнать не удалось",
			"Повторить проверку позже. Если повторится, сверить записи на всех серверах DNS домена")
	case a.refused || aaaa.refused:
		return unsure("dns-error", report.Warn, "Адрес сайта узнать не удалось: DNS отвечает ошибкой", "Публичный DNS не смог получить записи имени. Так бывает, когда серверы DNS домена не отвечают или сломана его подпись DNSSEC",
			"Проверить у регистратора серверы DNS домена и подпись DNSSEC, потом повторить проверку")
	case a.State == Unknown || aaaa.State == Unknown:
		return unsure("unknown", report.Skip, "Открывается ли сайт, узнать не удалось: DNS не ответил", "Ответа про адреса не было. Это может быть связь этого компьютера, а не сайт", "Проверить свою сеть и повторить проверку")
	case len(cname.Values) > 0 || a.Via != "":
		to := a.Via
		if len(cname.Values) > 0 {
			to = cname.Values[0].Text
		}
		return bad("cname", "CNAME ведет туда, где нет адреса", "Имя указывает на "+Show(to)+", а адреса у него в DNS нет",
			"Исправить CNAME или вернуть сервис, на который он указывает")
	}
	return bad("noaddr", "В DNS нет адреса сайта", "Записей A и AAAA у имени нет", "Добавить запись A с адресом сервера сайта")
}

func (l *Look) https(now time.Time) Verdict {
	w := l.web
	switch {
	case w == nil || w.Canceled:
		return unsure("unknown", report.Skip, "Открывается ли сайт, узнать не удалось: проверка не уложилась в срок", "", "Повторить проверку")
	case w.Proxy:
		return unsure("unknown", report.Skip, "Открывается ли сайт, не проверено: запросы идут через прокси", "Для этого адреса задан прокси. Идти мимо него проверка не стала", "Открыть сайт в браузере")
	case w.Stop == "":
		return l.answer(w)
	case inspect.TimedOut(w.Err):
		return l.late(w)
	case errors.Is(w.Err, syscall.ENETUNREACH), errors.Is(w.Err, syscall.EHOSTUNREACH):
		return unsure("unknown", report.Skip, "Открывается ли сайт, узнать не удалось: до сервера нет пути", "С этого компьютера до адреса сайта не добраться. Для других сетей это ничего не значит", "Повторить проверку из другой сети")
	case w.Stop == reach.TCP && errors.Is(w.Err, syscall.ECONNREFUSED):
		return bad("refused", "Сервер не принял соединение по HTTPS", "На порт 443 пришел отказ", "Запустить веб-сервер и проверить, что он слушает 443 и его не закрывает файрвол")
	case w.Stop == reach.TLS && l.Cert != nil:
		return l.broken(w.Err, now)
	case w.Stop == reach.TLS:
		return bad("tls", "Защищенное соединение установить не удалось", "Сервер оборвал или не понял рукопожатие TLS", "Проверить настройку HTTPS на сервере: для этого имени должен быть сайт с сертификатом")
	case w.Stop == reach.HTTP:
		return bad("cut", "Сервер закрыл соединение без ответа", "Соединение и сертификат в порядке, дело в самом сайте или его сервере", "Посмотреть журнал ошибок веб-сервера")
	}
	return unsure("unknown", report.Warn, "Соединиться с сайтом не удалось", "", "Повторить проверку")
}

// late: не дождались. Через VPN соединение принимает сам VPN, поэтому винить сайт рано.
func (l *Look) late(w *reach.Result) Verdict {
	level := report.Bad
	why := map[string]string{reach.TCP: "Сервер не ответил на соединение за 5 с", reach.TLS: "Соединение есть, но сертификат не пришел за 5 с",
		reach.HTTP: "Соединение и сертификат в порядке, но сайт не ответил за 10 с"}[w.Stop]
	fix := "Проверить, что сервер включен и файрвол пускает на порт 443. Если у других открывается, повторить проверку из другой сети"
	if w.Stop == reach.HTTP {
		fix = "Посмотреть нагрузку и журнал ошибок на сервере сайта"
	}
	if l.Tunnel && w.Stop != reach.HTTP {
		level = report.Warn
	}
	return unsure("late", level, "Сайт не ответил вовремя", why, fix)
}

func (l *Look) broken(err error, now time.Time) Verdict {
	var inv x509.CertificateInvalidError
	var host x509.HostnameError
	const warned = "Браузер в таком случае показывает предупреждение"
	switch {
	case now.After(l.Cert.Till):
		return bad("cert-expired", "Сертификат сайта просрочен", warned+". Сертификат действовал до "+l.Cert.Till.Local().Format(day), "Выпустить сертификат заново и проверить, почему он не продлился сам")
	case now.Before(l.Cert.From):
		return bad("cert-early", "Сертификат сайта еще не действует", warned+". Сертификат начнет действовать "+l.Cert.From.Local().Format(day), "Проверить часы на сервере и поставить действующий сертификат")
	case errors.As(err, &host):
		return bad("cert-name", "Сертификат выдан на другое имя", warned+". В сертификате нет имени "+l.Show, "Выпустить сертификат для "+l.Show+" и указать его в настройке этого сайта")
	case errors.As(err, &inv):
		return bad("cert-bad", "Сертификат не прошел проверку", warned, "Поставить сертификат от известного центра")
	}
	return bad("cert-unknown", "Подлинность сертификата не подтвердилась", warned+". Он выпущен неизвестным центром, или сервер отдает его без промежуточных сертификатов",
		"Поставить сертификат от известного центра вместе со всей цепочкой")
}

func (l *Look) answer(w *reach.Result) Verdict {
	n, code := w.Status, strconv.Itoa(w.Status)
	v := Verdict{Key: "open " + code, Sure: true}
	switch g := w.Guard; {
	case g != nil && g.Wall:
		v.Key = "wall " + g.Name
		v.Level, v.Text, v.Why = report.Warn, g.Said()+": код "+code, "Это отказ: так защита отвечает по адресу, стране или виду запроса. Сам сайт отсюда не виден, у посетителей он может открываться"
		v.Fix = "Открыть сайт в браузере. Если он закрыт и там, посмотреть правила защиты " + g.Name
	case g != nil:
		v.Key = "guard " + g.Name
		v.Level, v.Text, v.Why = report.Info, g.Said(), "Это проверка на робота, код "+code+". Браузер обычно проходит ее сам за пару секунд, а tim скрипты страниц не выполняет. Работает ли сам сайт, по этому ответу не узнать"
		v.Fix = "Открыть сайт в браузере"
	case n >= 500:
		v.Key = "error " + code
		v.Level, v.Text, v.Why = report.Bad, "Сервер ответил ошибкой "+code, "Соединение и сертификат в порядке, ошибку отдал сам сайт или то, что стоит перед ним"
		v.Fix = "Посмотреть журнал ошибок сайта на сервере"
	case n == 401 || n == 403 || n == 429:
		v.Key = "denied " + code
		v.Level, v.Text, v.Why = report.Warn, "Сервер не пустил проверку: код "+code, "Так отвечают и сломанные права на сервере, и защита от роботов. В браузере сайт может открываться"
		v.Fix = "Открыть сайт в браузере. Если он закрыт и там, проверить права и правила доступа на сервере"
	case n == 404 || n == 410:
		v.Key = "nopage " + code
		v.Level, v.Text, v.Why = report.Warn, "По главному адресу страницы нет: код "+code, "Соединение и сертификат в порядке. Другие страницы проверка не открывала"
		v.Fix = "Проверить, что файлы сайта на месте и веб-сервер смотрит в нужную папку"
	case n >= 400:
		v.Key = "rejected " + code
		v.Level, v.Text, v.Why = report.Warn, "Сервер отклонил запрос: код "+code, "Соединение и сертификат в порядке. Почему отклонил, по одному коду не узнать"
		v.Fix = "Открыть сайт в браузере и посмотреть журнал веб-сервера за это время"
	case n >= 300 && n != 304:
		l.moved(w.Redirect, &v)
	default:
		v.Level, v.Text, v.Why = report.OK, "Главный адрес отвечает, код "+code, "Сертификат принят. Другие страницы сайта не проверялись"
	}
	return v
}

// moved: ответ отправил на другой адрес. Туда проверка не ходит, даже если это тот же сайт.
func (l *Look) moved(to string, v *Verdict) {
	u, err := url.Parse(to)
	if err != nil || u.Hostname() == "" {
		v.Key = "lost"
		v.Level, v.Text, v.Why = report.Warn, "Сервер отвечает перенаправлением без адреса", "Браузеру некуда идти"
		v.Fix = "Исправить правило перенаправления на сервере"
		return
	}
	host := strings.ToLower(plain(u.Hostname()))
	where, shown := host, Show(host)
	if p := u.Port(); p != "" && (u.Scheme != "https" || p != "443") && (u.Scheme != "http" || p != "80") {
		where, shown = net.JoinHostPort(host, p), net.JoinHostPort(shown, p)
	}
	v.Key = "moved " + u.Scheme + " " + where
	a, notAddr := netip.ParseAddr(host)
	switch {
	case notAddr == nil && !Public(a) || notAddr != nil && !strings.Contains(host, "."):
		v.Key = "home " + where
		v.Level, v.Text, v.Why = report.Bad, "Сайт отправляет на внутренний адрес "+shown, "Из интернета такой адрес недоступен"
		v.Fix = "Указать в настройках сайта его настоящее имя"
	case u.Scheme != "https":
		v.Key = "plain " + where
		v.Level, v.Text, v.Why = report.Warn, "Сервер отвечает, но переводит с https на незащищенный http://"+shown, "Дальше сайт открывается без шифрования. Туда проверка не ходила"
		v.Fix = "Перенаправлять на https"
	case where == l.Host:
		v.Level, v.Text, v.Why = report.OK, "Сервер отвечает и отправляет на другую страницу этого же сайта", "Саму страницу проверка не открывала"
	default:
		v.Level, v.Text, v.Why = report.OK, "Сервер отвечает и отправляет на "+shown, "Открывается ли сайт там, эта проверка не знает"
		if notAddr != nil && host != l.Host {
			v.Go = host
		}
	}
}

// notes: замечания помимо главного. Отсутствие AAAA, CAA или почты сюда не попадает.
func (l *Look) notes(now time.Time) []Finding {
	var out []Finding
	add := func(area, text, fix, told string) { out = append(out, Finding{area, report.Warn, text, fix, told}) }
	if c := l.Cert; c != nil && c.Good {
		if days := ui.DaysUntil(c.Till, now); days <= health.CertWarnDays {
			add("сертификат", fmt.Sprintf("Сертификат кончается %s, осталось %s", c.Till.Local().Format(day), ui.Count(days, "день", "дня", "дней")), "Проверить, что он продлевается сам, или выпустить новый", "сертификат безопасности кончается "+c.Till.Local().Format(day)+", его пора продлить")
		}
	}
	if l.Split && len(l.addrs()) > 0 {
		add("dns", "DNS отвечает противоречиво: на часть вопросов говорит, что такого имени нет", "Повторить проверку позже. Если повторится, сверить записи на всех серверах DNS домена", "служба имен отвечает о сайте противоречиво, у части посетителей он может не открываться")
	}
	if all, good := len(l.addrs()), len(l.public()); good > 0 && good < all {
		add("dns", "Среди адресов сайта есть внутренний: у части посетителей сайт может не открываться", "Убрать внутренний адрес из DNS", "у части посетителей сайт может не открываться из-за лишнего адреса в настройках домена")
	}
	if l.Page != nil && l.Page.Closed {
		add("индексация", "Главная страница просит поисковики не показывать ее", "Если сайт должен быть в поиске, убрать noindex из robots в разметке или из заголовка X-Robots-Tag", "главная страница просит поисковики не показывать ее")
	}
	mx, txt := l.record("MX"), l.record("TXT")
	if l.DMARC.State == Absent && mx.accepts() && inspect.Registrable(l.Host) == l.Host {
		add(AreaMail, "Политики DMARC нет: что делать с подделками писем от этого имени, получателям не сказано", "Добавить TXT у _dmarc."+l.Show+", начать можно с v=DMARC1; p=none", "не задано, что делать с поддельными письмами от имени домена")
	}
	if txt.State == Unknown || txt.Via != "" {
		return out
	}
	list := make([]string, 0, len(txt.Values))
	for _, v := range txt.Values {
		list = append(list, v.Text)
	}
	spf, found := inspect.AnalyzeSPF(list)
	for _, f := range found {
		if f.Level < report.Warn || spf == "" && !mx.accepts() {
			continue
		}
		fix := "Исправить запись SPF: она одна, перечисляет свои почтовые серверы и кончается на ~all или -all"
		if spf == "" {
			fix = "Добавить запись SPF с серверами, которые шлют почту"
		}
		add(AreaMail, f.Text, fix, "в настройках домена неточность с почтой: письма от его имени могут попадать в спам")
	}
	return out
}

// accepts: почта на имя куда-то направлена.
func (r *Record) accepts() bool {
	return slices.ContainsFunc(r.Values, func(v Value) bool { return v.host != "" })
}

// owners: домены, которым принадлежат серверы, без повторов.
func (r *Record) owners() []string {
	var out []string
	for _, v := range r.Values {
		if v.host == "" {
			continue
		}
		if d := Show(inspect.Registrable(v.host)); !slices.Contains(out, d) {
			out = append(out, d)
		}
	}
	return out
}
