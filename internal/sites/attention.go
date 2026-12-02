package sites

import (
	"slices"
	"strings"

	"github.com/TimurTurdyev/tim/internal/config"
	"github.com/TimurTurdyev/tim/internal/health"
	"github.com/TimurTurdyev/tim/internal/level"
	"github.com/TimurTurdyev/tim/internal/ui"
)

// Known: беды сайтов и новое у их доменов из кэша. Сеть не трогается: главный открывается сразу.
func Known(cfg *config.Config) health.Known {
	hosts := siteHosts(cfg, nil)
	k := health.Known{Total: len(hosts)}
	saved := map[string]health.Saved{}
	for _, s := range health.SavedRows() {
		saved[s.Name] = s
	}
	for _, host := range slices.Sorted(slices.Values(hosts)) {
		s, ok := saved[host]
		s.Row = s.Shown()
		if !ok || s.Get("сайт").Level == level.Skip {
			k.Objects = append(k.Objects, health.Object{Name: host})
			continue
		}
		k.Seen(s.At)
		k.Objects = append(k.Objects, health.Object{Name: host, At: s.At, Facts: facts(s.Row)})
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

// facts: ответ, сроки и почта сайта без бед - те уже названы. Проверки нет или она не удалась (DNS не
// ответил, реестр не отдал срок) - данных нет.
func facts(r health.Row) []health.Fact {
	var out []health.Fact
	for _, f := range []struct{ check, name string }{
		{"сайт", "ответ"}, {"сертификат", "сертификат"}, {"домен", "домен"}, {"почта", "почта"},
	} {
		switch c := r.Get(f.check); {
		case c.Level < level.Warn && c.Incomplete():
			out = append(out, health.Fact{Name: f.name})
		case c.Level < level.Warn:
			if !c.At.IsZero() {
				c.Text += " (" + ui.Ago(c.At) + ")"
			}
			out = append(out, health.Fact{Name: f.name, Text: c.Text})
		}
	}
	return out
}
