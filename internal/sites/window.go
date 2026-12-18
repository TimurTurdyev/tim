package sites

import (
	"fmt"
	"os"
	"time"

	"github.com/TimurTurdyev/tim/internal/config"
	"github.com/TimurTurdyev/tim/internal/health"
	"github.com/TimurTurdyev/tim/internal/history"
	"github.com/TimurTurdyev/tim/internal/level"
	"github.com/TimurTurdyev/tim/internal/par"
)

// Hosts: сайты из конфига, которые можно проверить снаружи.
func Hosts(cfg *config.Config) []string { return siteHosts(cfg, nil) }

// Stamp меняется вместе с конфигом, проверками и журналом: по нему видно, что показанное устарело.
func Stamp() string {
	out := fmt.Sprint(health.Stamp().UnixNano(), history.Stamp().UnixNano())
	for _, path := range []string{config.Path(), stepsDir()} {
		if st, err := os.Stat(path); err == nil {
			out += fmt.Sprint(" ", st.ModTime().UnixNano(), st.Size())
		}
	}
	return out
}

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
// ответа не было, остается прошлой. since - когда прочитан список: кого убрали, пока подходила очередь, не спрашивает.
// fn зовется из разных горутин, err - ответ есть, но в журнал он не записан.
func Each(hosts []string, since time.Time, from string, fn func(host string, err error)) {
	var shared DomainChecks
	par.Map(hosts, par.Limit, func(h string) struct{} {
		if history.Removed(h, since) {
			fn(h, nil)
			return struct{}{}
		}
		fn(h, logError(keepRow(SiteRow(h, &shared), from, since)))
		return struct{}{}
	})
}
