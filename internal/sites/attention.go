package sites

import (
	"slices"
	"strings"

	"github.com/TimurTurdyev/tim/internal/config"
	"github.com/TimurTurdyev/tim/internal/health"
	"github.com/TimurTurdyev/tim/internal/level"
)

// Known: беды сайтов и новое у их доменов из кэша. Сеть не трогается: главный открывается сразу.
func Known(cfg *config.Config) health.Known {
	hosts := siteHosts(cfg, nil)
	k := health.Known{Total: len(hosts)}
	for _, s := range health.SavedRows() {
		if !slices.Contains(hosts, s.Name) || s.Get("сайт").Level == level.Skip {
			continue
		}
		k.Seen(s.At)
		for _, c := range s.Checks {
			if c.Level >= level.Warn {
				k.Issues = append(k.Issues, health.Issue{Object: s.Name, Check: c, At: s.At})
			}
		}
	}
	for _, d := range roundDomains(hosts) {
		for _, news := range domainNews(d) {
			k.Issues = append(k.Issues, health.Issue{Object: d, News: true,
				Check: health.Check{Name: "новое", Level: level.Warn, Text: news}})
		}
	}
	return k
}

// DomainAttention: домены сайтов с неотмеченным новым - "lpack-spb.ru: сменилась запись MX". Из
// хранилища, без сети: наблюдает обход и вкладки домена.
func DomainAttention(cfg *config.Config) []health.Alert {
	var out []health.Alert
	for _, d := range roundDomains(siteHosts(cfg, nil)) {
		if news := domainNews(d); len(news) > 0 {
			out = append(out, health.Alert{Level: level.Warn, Text: d + ": " + strings.Join(news, ", ")})
		}
	}
	return out
}
