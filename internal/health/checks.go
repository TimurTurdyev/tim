package health

import (
	"cmp"
	"errors"
	"fmt"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/TimurTurdyev/tim/internal/guard"
	"github.com/TimurTurdyev/tim/internal/inspect"
	"github.com/TimurTurdyev/tim/internal/level"
	"github.com/TimurTurdyev/tim/internal/ui"
)

// Пороги обхода. Собраны здесь, а не разбросаны по проверкам, чтобы их было видно и можно было проверить.
const (
	CertWarnDays   = 21
	CertBadDays    = 7
	DomainWarnDays = 30
	DomainBadDays  = 10
)

// ownPage: сайт отправил на свою же страницу. Какую, не говорим: в пути бывают ключи.
const ownPage = "другую страницу этого же сайта"

// SiteCheck переводит ответ сайта в уровень. Ошибка запроса хуже любого кода.
func SiteCheck(status int, err error) Check {
	c := Check{Name: "сайт", Level: level.OK}
	if err != nil {
		c.Level, c.Text, c.Detail = level.Bad, "нет ответа", "сайт не отвечает: "+ui.ShortErr(err)
		if inspect.TimedOut(err) {
			c.Detail = "сайт не ответил за " + ui.Short(inspect.Timeout)
		}
		return c
	}
	c.Text = strconv.Itoa(status)
	switch {
	case status >= 500:
		c.Level, c.Detail = level.Bad, fmt.Sprintf("сайт отвечает %d", status)
	case status >= 400:
		c.Level, c.Detail = level.Warn, fmt.Sprintf("сайт отвечает %d", status)
	}
	return c
}

// MailCheck переводит оценку почты домена в уровень.
func MailCheck(verdict level.Level, reasons []string) Check {
	c := Check{Name: "почта", Level: verdict}
	switch verdict {
	case level.Skip:
		c.Text = "-"
	case level.Bad:
		c.Text = "плохо"
	case level.Warn:
		c.Text = "неполно"
	default:
		c.Level, c.Text = level.OK, "ок"
	}
	if c.Level >= level.Warn && len(reasons) > 0 {
		c.Detail = "почта: " + strings.Join(reasons, "; ")
	}
	return c
}

// Site запрашивает сайт и оценивает ответ.
func Site(url string) Check {
	at := time.Now()
	page, err := inspect.HTTP(url)
	c := SiteOf(url, page, err)
	c.At = at
	return c
}

// SiteOf: то же по уже полученному ответу.
func SiteOf(site string, page *inspect.Page, err error) Check {
	if page != nil && page.Guard != nil {
		return guarded(page.Guard)
	}
	if by := answeredBy(site, page, err); by != "" {
		return elsewhere(site, by, page, err)
	}
	if err != nil {
		c := SiteCheck(0, err)
		c.Fix = "на каком шаге рвется - DNS, соединение, TLS: tim site steps " + strings.TrimPrefix(site, "https://")
		return c
	}
	c := SiteCheck(page.Status, nil)
	switch {
	case page.Status >= 500:
		c.Fix = "ошибка на сервере сайта" + whyLine(site)
	case page.Status >= 400:
		c.Fix = "куда ведет и что отвечает: tim http " + site + " -L"
	}
	return c
}

// guarded: сам сайт за защитой не виден, поэтому это ни хорошо, ни плохо.
func guarded(g *guard.Seen) Check {
	c := Check{Name: "сайт", Level: level.Info, Text: "защита " + g.Name, Detail: g.Said() + ", сам сайт отсюда не виден", Fix: "открыть сайт в браузере"}
	if g.Wall {
		c.Level = level.Warn
	}
	return c
}

// whyLine: site бывает адресом с путем, а команда ждет имя. Другой порт и http она не разбирает.
func whyLine(site string) string {
	host, _, _ := strings.Cut(strings.TrimPrefix(site, "https://"), "/")
	if strings.Contains(host, ":") {
		return ""
	}
	return ", найти причину: tim why " + host
}

// answeredBy: другой адрес, на котором закончилось перенаправление. Путь и параметры не называются: в них бывают ключи.
func answeredBy(from string, page *inspect.Page, err error) string {
	last := ""
	var failed *url.Error
	switch {
	case page != nil:
		last = page.Final
	case errors.As(err, &failed):
		last = failed.URL
	}
	a, err1 := url.Parse(from)
	b, err2 := url.Parse(last)
	if err1 != nil || err2 != nil || b.Host == "" || a.Scheme == b.Scheme && strings.EqualFold(a.Host, b.Host) && cmp.Or(a.Path, "/") == cmp.Or(b.Path, "/") && a.RawQuery == b.RawQuery {
		return ""
	}
	if a.Scheme == b.Scheme && strings.EqualFold(a.Host, b.Host) {
		return ownPage
	}
	if strings.EqualFold(a.Host, b.Host) {
		return b.Host + " по " + b.Scheme
	}
	return b.Host
}

// elsewhere: беда не у сайта, а там, куда он отправляет. Уровень прежний - человек сайта так и не увидит.
func elsewhere(site, by string, page *inspect.Page, err error) Check {
	c := Check{}
	if err != nil {
		c = SiteCheck(0, err)
		c.Detail = "перенаправляет на " + by + ", а там нет ответа"
	} else if c = SiteCheck(page.Status, nil); c.Level == level.OK {
		return c
	} else {
		c.Detail = fmt.Sprintf("перенаправляет на %s, а там %d", by, page.Status)
	}
	if by == ownPage && err == nil && page.Status >= 500 {
		c.By, c.Fix = by, "ошибка на сервере сайта"+whyLine(site)
		return c
	}
	c.By, c.Fix = by, "куда ведет сайт: tim http "+site+" -L"
	return c
}

// Cert проверяет срок и пригодность сертификата.
func Cert(host string) Check {
	at := time.Now()
	info, err := inspect.Cert(host, "443")
	c := CertOf(host, info, err)
	c.At = at
	return c
}

// CertOf: то же по уже полученному сертификату.
func CertOf(host string, info *inspect.CertInfo, err error) Check {
	if err != nil {
		why := ui.ShortErr(err)
		if inspect.TimedOut(err) {
			why = "сервер не ответил за " + ui.Short(inspect.Timeout) + ", какой у него сертификат, неизвестно"
		}
		return Check{Name: "сертификат", Level: level.Bad, Text: "не получен", Detail: "сертификат не получен: " + why,
			Fix: "где обрывается - tim site steps " + host}
	}
	c := Deadline("сертификат", info.Leaf().NotAfter, CertWarnDays, CertBadDays)
	if c.Level >= level.Warn {
		c.Fix = "продлить: certbot renew на сервере или в панели хостинга; Let's Encrypt продлевает сам, если продление настроено"
	}
	if info.VerifyErr != nil {
		c.Level = level.Bad
		c.Detail = "сертификат не проходит проверку: " + ui.ShortErr(info.VerifyErr)
		c.Fix = "цепочка неполная или сертификат на другое имя: tim cert " + host
	}
	return c
}

// Mail проверяет записи почты домена.
func Mail(domain string) Check {
	return MailOf(domain, inspect.MailCheck(domain, inspect.DKIMSelectors))
}

// MailOf: то же по уже полученным записям.
func MailOf(domain string, m *inspect.Mail) Check {
	c := mailOfParts(m.Parts())
	c.At = m.At
	if c.Level >= level.Warn {
		c.Fix = "что добавить в DNS - tim mail " + domain
		if c.Unread != "" {
			c.Fix = "DNS ответил не на все, повтори - tim mail " + domain
		}
	}
	return c
}

// mailOfParts: проверка по частям, свежим и прежним; At - самый новый ответ.
func mailOfParts(parts []inspect.Part) Check {
	c := MailCheck(inspect.Judge(parts))
	c.Parts = parts
	var unread, old []string
	var retry Retry
	for _, p := range parts {
		if p.At.After(c.At) {
			c.At = p.At
		}
		if p.Level == level.Skip {
			unread = append(unread, p.Name)
		}
		if !p.Old() {
			continue
		}
		old = append(old, p.Name)
		if retry.Since.IsZero() || p.At.Before(retry.Since) {
			retry.Since = p.At
		}
		if p.Miss.After(retry.At) {
			retry.At = p.Miss
		}
	}
	c.Unread = strings.Join(unread, ", ")
	if retry.Unread = strings.Join(old, ", "); len(old) > 0 {
		c.Retry = &retry
	}
	return c
}

// DomainReg проверяет, до каких пор оплачен домен.
func DomainReg(domain string) Check {
	at := time.Now()
	c := RegOf(Registration(domain))
	c.At = at
	if c.Level != level.Skip {
		c.At = RegistrationAt(domain) // ответ мог быть вчерашним
	}
	return c
}

// RegOf: то же по уже полученной регистрации.
func RegOf(d *inspect.Domain, err error) Check {
	if err != nil || d.Expires.IsZero() {
		return Check{Name: "домен", Level: level.Skip, Text: "-"}
	}
	c := Deadline("регистрация домена", d.Expires, DomainWarnDays, DomainBadDays)
	c.Name = "домен"
	if c.Level >= level.Warn {
		c.Fix = "продлить у регистратора"
		if d.Registrar != "" {
			c.Fix += " " + d.Registrar
		}
		c.Fix += "; включи автопродление, если оно есть"
	}
	return c
}
