package sites

import (
	"context"
	"net/netip"
	"slices"
	"strings"
	"time"

	"github.com/TimurTurdyev/tim/internal/cache"
	"github.com/TimurTurdyev/tim/internal/config"
	"github.com/TimurTurdyev/tim/internal/health"
	"github.com/TimurTurdyev/tim/internal/history"
	"github.com/TimurTurdyev/tim/internal/level"
	"github.com/TimurTurdyev/tim/internal/netinfo"
	"github.com/TimurTurdyev/tim/internal/paths"
	"github.com/TimurTurdyev/tim/internal/reach"
	"github.com/TimurTurdyev/tim/internal/runner"
)

// stepsSaved: последняя проверка по шагам и последний удачный ответ каждого шага. От общей проверки лежит отдельно.
type stepsSaved struct {
	Last *reach.Result         `json:"last"`
	Good map[string]reach.Step `json:"good"`
}

// keepRow запоминает проверку сайта. В журнал идет сам ответ, а не то, что останется в карточке вместе с прежним.
func keepRow(row health.Row, from string) error {
	at := time.Now()
	health.SaveRows([]health.Row{row})
	e := history.Event{Kind: history.Check, From: from, Asked: row.Get("сайт").At, At: at}
	for _, c := range row.Checks {
		it := history.Item{Name: c.Name, Level: c.Level, Text: c.Text}
		if c.Unread != "" {
			it.Text += ", DNS ответил не на все"
		}
		e.Items = append(e.Items, it)
	}
	return history.Add(row.Name, e)
}

// Steps проверяет сайт по шагам и запоминает итог, не трогая общую проверку и ее давность. Остановленная ничего не
// меняет.
func Steps(ctx context.Context, cfg *config.Config, host, from string, onStep func(reach.Step)) (*reach.Result, error) {
	r := reach.Run(ctx, host, reach.Options{OnStep: onStep, Rule: func(peer netip.Addr) string { return bypassRule(cfg.Hosts, host, peer) }})
	if r.Canceled || !slices.Contains(siteHosts(cfg, nil), host) {
		return r, nil
	}
	return r, saveSteps(r, from)
}

func saveSteps(r *reach.Result, from string) error {
	if runner.DryRun {
		return nil
	}
	e := history.Event{Kind: history.Steps, From: from, Asked: r.Started, At: r.Ended, Items: []history.Item{{Name: "по шагам", Level: r.Level, Text: r.Text}}}
	if r.Way != nil && r.Way.Iface != "" {
		e.Items = append(e.Items, history.Item{Name: "маршрут", Level: level.Info, Text: r.Step(reach.Route).Text})
	}
	unlock, err := cache.Hold(paths.State("steps"))
	if err != nil {
		return err
	}
	path := cache.Path(paths.State("steps"), r.Host)
	old, _ := cache.Load[stepsSaved](path)
	if !history.Removed(r.Host, r.Started) && (old.Value.Last == nil || old.Value.Last.Started.Before(r.Started)) {
		now := stepsSaved{Last: r, Good: map[string]reach.Step{}}
		for _, id := range reach.Order {
			if s, ok := old.Value.Good[id]; ok {
				now.Good[id] = s
			}
			if s := r.Step(id); s.State == reach.Done {
				now.Good[id] = *s
			}
		}
		err = cache.Store(path, now, 0o600)
	}
	unlock()
	if err != nil {
		return err
	}
	return history.Add(r.Host, e)
}

// LastSteps: последняя проверка по шагам и последний ответ каждого шага - без сети.
func LastSteps(host string) (*reach.Result, map[string]reach.Step) {
	e, ok := cache.Load[stepsSaved](cache.Path(paths.State("steps"), host))
	if !ok {
		return nil, nil
	}
	return e.Value.Last, e.Value.Good
}

// bypassRule: что говорит конфиг об обходе VPN для этого имени и адреса. Настройка, а не факт: куда соединение ушло на
// деле, знает только маршрут.
func bypassRule(hosts []config.Host, host string, peer netip.Addr) string {
	nets := false
	for _, h := range hosts {
		t, err := netinfo.ParseTarget(h.Addr)
		if err != nil {
			continue
		}
		hit := false
		switch t.Kind {
		case netinfo.KindDomain:
			hit = strings.EqualFold(t.Value, host)
		case netinfo.KindHost:
			hit = t.Value == peer.String()
		case netinfo.KindNet:
			p, err := netip.ParsePrefix(t.Value)
			hit = err == nil && p.Contains(peer)
		case netinfo.KindAS:
			nets = true
		}
		if hit {
			return "обход VPN настроен: " + t.Value
		}
	}
	if nets {
		return "обхода VPN для этого имени и адреса нет, сети целиком (as:) не сверялись"
	}
	return "обход VPN для этого адреса не настроен"
}
