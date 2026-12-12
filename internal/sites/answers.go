package sites

import (
	"errors"
	"slices"
	"strings"
	"time"

	"github.com/TimurTurdyev/tim/internal/health"
	"github.com/TimurTurdyev/tim/internal/inspect"
	"github.com/TimurTurdyev/tim/internal/level"
	"github.com/TimurTurdyev/tim/internal/netinfo"
	"github.com/TimurTurdyev/tim/report"
)

// Что стало с ответом разбора в карточке сайта.
const (
	Taken    = "taken"   // записан
	Newer    = "newer"   // в карточке уже есть ответ новее
	Partial  = "partial" // ответили не на все, недостающее осталось прежним
	Unknown  = "unknown" // не ответили, осталось прежнее
	certPort = "443"     // этот порт смотрит проверка сайта
	mailName = "почта"
	certName = "сертификат"
)

// Answer: ответ явного разбора на одну из проверок сайта, той же меркой. Domain - он о домене и годится всем его
// сайтам, Host - только об этом имени.
type Answer struct {
	Domain string       `json:"domain,omitempty"`
	Host   string       `json:"host,omitempty"`
	Check  health.Check `json:"check"`
}

// answerer: данные отчета, из которых можно обновить карточки сайтов.
type answerer interface{ answers() []Answer }

// certError: сертификат не получен. Для карточки это тоже ответ.
type certError struct {
	error
	cert certJSON
}

// Kept: что стало с проверкой сайта после разбора.
type Kept struct {
	Host  string
	Check health.Check
	State string
}

func (e certError) answers() []Answer { return e.cert.answers() }

func (a Answer) answers() []Answer { return []Answer{a} }

func (rows mailRows) answers() []Answer {
	out := make([]Answer, 0, len(rows))
	for _, r := range rows {
		out = append(out, Answer{Domain: r.Domain, Check: r.check})
	}
	return out
}

func (c certJSON) answers() []Answer {
	if c.Port != certPort {
		return nil
	}
	return []Answer{{Host: c.Host, Check: c.check}}
}

func (list certList) answers() []Answer {
	var out []Answer
	for _, c := range list {
		out = append(out, c.answers()...)
	}
	return out
}

func (r *Report) answers() []Answer { return r.found }

func (d domainData) answers() []Answer { return d.found }

func (a Answer) about(host string) bool {
	if a.Domain != "" {
		return sameName(MailDomain(host), a.Domain)
	}
	return sameName(host, a.Host)
}

func sameName(a, b string) bool {
	return strings.EqualFold(strings.TrimSuffix(a, "."), strings.TrimSuffix(b, "."))
}

// Answers: чем отчет или ошибка команды обновляет карточки; у несопоставимых отчетов ничего нет.
func Answers(r *report.Report, err error) []Answer {
	if e, ok := errors.AsType[certError](err); ok {
		return e.answers()
	}
	if r == nil {
		return nil
	}
	if d, ok := r.Data.(answerer); ok {
		return d.answers()
	}
	return nil
}

func mailAnswer(domain string, m *inspect.Mail) Answer {
	return Answer{Domain: domain, Check: health.MailOf(domain, m)}
}

// regAnswer: регистрация домена с временем, когда ее отдал реестр. Срок отдают не все зоны: тогда это не отказ, а
// просто нечего обновлять.
func regAnswer(domain string, d *inspect.Domain, err error) []Answer {
	c := health.RegOf(d, err)
	c.At = health.RegistrationAt(domain)
	switch {
	case err == nil && c.Level == level.Skip:
		return nil
	case err != nil || time.Since(c.At) > health.CacheTTL:
		c = health.RegOf(nil, errors.New("реестр не ответил"))
		c.At = time.Now()
	}
	return []Answer{{Domain: domain, Check: c}}
}

// Keep запоминает ответы у сайтов, чья проверка смотрит то же самое. asked - когда спросили.
func Keep(hosts []string, answers []Answer, asked time.Time) []Kept {
	var out []Kept
	for _, a := range answers {
		for _, h := range hosts {
			if !a.about(h) {
				continue
			}
			k := Kept{Host: h, Check: health.SaveCheck(h, a.Check, asked), State: Taken}
			switch {
			case a.Check.Level == level.Skip && len(a.Check.Parts) == 0:
				k.State = Unknown
			case a.Check.Unread != "":
				k.State = Partial
			case k.Check.At.After(a.Check.At):
				k.State = Newer
			}
			out = append(out, k)
		}
	}
	return out
}

// Asked: про какие сайты и какую их проверку спрашивает команда; пустое имя проверки - сразу про несколько.
func Asked(args, hosts []string) (check string, about []string) {
	if len(args) < 2 || slices.Contains(args, "--twins") {
		return "", nil
	}
	i := slices.IndexFunc(args[1:], func(a string) bool { return !strings.HasPrefix(a, "-") })
	if i < 0 {
		return "", nil
	}
	host, port := netinfo.HostPort(args[i+1], certPort)
	a := Answer{Host: host}
	switch args[0] {
	case "mail":
		check, a = mailName, Answer{Domain: host}
	case "cert":
		if port != certPort {
			return "", nil
		}
		check = certName
	case "domain":
		a = Answer{Domain: MailDomain(host)}
	case "site":
	default:
		return "", nil
	}
	return check, slices.DeleteFunc(slices.Clone(hosts), func(h string) bool { return !a.about(h) })
}
