package servers

import (
	"github.com/TimurTurdyev/tim/internal/app"
	"github.com/TimurTurdyev/tim/internal/health"
	"github.com/TimurTurdyev/tim/internal/level"
)

// Known: беды серверов из кэша последнего состояния, без входа по ssh. Новое с прошлого раза -
// отдельной проблемой: перемена важнее вечной находки.
func Known(env *app.Env) health.Known {
	targets := Targets(env, nil)
	k := health.Known{Total: len(targets)}
	for _, t := range targets {
		s, at, ok := saved(t.Alias)
		if !ok {
			continue
		}
		k.Seen(at)
		for _, news := range pendingWords(t.Alias) {
			k.Issues = append(k.Issues, health.Issue{Object: t.Alias, At: at, News: true,
				Check: health.Check{Name: "новое", Level: level.Warn, Text: news}})
		}
		for _, c := range s.Findings {
			if c.Level >= level.Warn {
				k.Issues = append(k.Issues, health.Issue{Object: t.Alias, Check: c, At: at})
			}
		}
	}
	return k
}
