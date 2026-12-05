package sites

import (
	"time"

	"github.com/TimurTurdyev/tim/internal/config"
	"github.com/TimurTurdyev/tim/internal/health"
	"github.com/TimurTurdyev/tim/internal/level"
	"github.com/TimurTurdyev/tim/internal/par"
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
