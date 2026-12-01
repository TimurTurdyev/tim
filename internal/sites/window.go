package sites

import (
	"strings"
	"time"

	"github.com/TimurTurdyev/tim/internal/config"
	"github.com/TimurTurdyev/tim/internal/health"
	"github.com/TimurTurdyev/tim/internal/inspect"
	"github.com/TimurTurdyev/tim/internal/level"
	"github.com/TimurTurdyev/tim/internal/par"
	"github.com/TimurTurdyev/tim/report"
)

// Hosts: сайты из конфига, которые можно проверить снаружи.
func Hosts(cfg *config.Config) []string { return siteHosts(cfg, nil) }

// Last: последняя проверка сайта и когда она была - без сети. Без времени и с false - сам сайт еще не проверяли,
// но почта его домена может быть уже разобрана.
func Last(host string) (health.Row, time.Time, bool) {
	s, ok := health.SavedRow(host)
	if !ok || s.Get("сайт").Level == level.Skip {
		return s.Row, time.Time{}, false
	}
	return s.Shown(), s.At, true
}

// MailAnswer: итог разбора почты домена, тот же, что дает проверка сайта.
type MailAnswer struct {
	Domain string       `json:"domain"`
	Check  health.Check `json:"check"`
}

// MailAnswers: итоги почты из отчета tim mail; у других отчетов их нет.
func MailAnswers(r *report.Report) []MailAnswer {
	switch d := r.Data.(type) {
	case MailAnswer:
		return []MailAnswer{d}
	case mailRows:
		out := make([]MailAnswer, 0, len(d))
		for _, r := range d {
			out = append(out, MailAnswer{r.Domain, r.check})
		}
		return out
	}
	return nil
}

func mailAnswer(domain string, m *inspect.Mail) MailAnswer {
	return MailAnswer{domain, health.MailOf(domain, m)}
}

// KeepMail запоминает разбор почты у тех сайтов, чья проверка смотрит этот же домен.
func KeepMail(hosts []string, answers []MailAnswer) {
	for _, a := range answers {
		for _, h := range hosts {
			if strings.EqualFold(MailDomain(h), strings.TrimSuffix(a.Domain, ".")) {
				health.SaveCheck(h, a.Check)
			}
		}
	}
}

// Each проверяет сайты и отдает каждый по готовности: медленный не держит остальных. Проверка, на которую
// ответа не было, остается прошлой. fn зовется из разных горутин.
func Each(hosts []string, fn func(health.Row)) {
	var shared DomainChecks
	par.Map(hosts, par.Limit, func(h string) struct{} {
		r := SiteRow(h, &shared)
		health.SaveRows([]health.Row{r})
		if kept, _, ok := Last(h); ok {
			r = kept
		}
		fn(r)
		return struct{}{}
	})
}
