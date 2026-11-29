package servers

import (
	"fmt"

	"github.com/TimurTurdyev/tim/internal/app"
	"github.com/TimurTurdyev/tim/internal/health"
	"github.com/TimurTurdyev/tim/internal/level"
	"github.com/TimurTurdyev/tim/internal/srvinfo"
	"github.com/TimurTurdyev/tim/internal/ui"
)

// Known: беды серверов из кэша последнего состояния, без входа по ssh. Новое с прошлого раза -
// отдельной проблемой: перемена важнее вечной находки.
func Known(env *app.Env) health.Known {
	targets := Targets(env, nil)
	k := health.Known{Total: len(targets)}
	for _, t := range targets {
		s, at, ok := saved(t.Alias)
		if !ok {
			k.Objects = append(k.Objects, health.Object{Name: t.Alias})
			continue
		}
		k.Seen(at)
		k.Objects = append(k.Objects, health.Object{Name: t.Alias, At: at, Facts: facts(s.Report)})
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

// facts: система и ресурсы сервера; чего в отчете нет - пустым.
func facts(r srvinfo.Report) []health.Fact {
	disk, memory, uptime := "", "", ""
	if d, ok := r.Root(); ok {
		disk = fmt.Sprintf("%d%%", d.Pct)
	}
	if r.MemTotal > 0 {
		memory = fmt.Sprintf("%d%%", (r.MemTotal-r.MemAvail)*100/r.MemTotal)
	}
	if r.Uptime > 0 {
		uptime = ui.Short(r.Uptime)
	}
	return []health.Fact{{Name: "диск", Text: disk}, {Name: "память", Text: memory}, {Name: "ОС", Text: r.OS}, {Name: "работает", Text: uptime}}
}
