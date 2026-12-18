package sites

import (
	"context"
	"errors"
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

// netsUnread: по именам и адресам обхода нет, а входит ли адрес в сети as:, проверка не смотрит.
const netsUnread = "Среди имен и адресов обхода VPN нет, сети as: не сверялись"

// stepsSaved: последняя проверка по шагам и последний удачный ответ каждого шага. От общей проверки лежит отдельно.
type stepsSaved struct {
	Last *reach.Result         `json:"last"`
	Good map[string]reach.Step `json:"good"`
}

// lostError: ответ получен, но записан не везде. card - в карточке остался прежний, log - в истории его нет.
type lostError struct{ card, log error }

func (e lostError) Error() string {
	if e.card != nil && e.log != nil && e.card.Error() == e.log.Error() {
		return e.card.Error()
	}
	return errors.Join(e.card, e.log).Error()
}

// logError: только то, что не попало в журнал.
func logError(err error) error {
	if e, ok := errors.AsType[lostError](err); ok {
		return e.log
	}
	return err
}

// lost: nil, если записано все.
func lost(card, log error) error {
	if card == nil && log == nil {
		return nil
	}
	return lostError{card, log}
}

func stepsDir() string { return paths.State("steps") }

// Forget: сайт убран из списка. Ответы на заданные раньше вопросы больше не нужны, даже если его добавят снова.
func Forget(host string) error { return health.Forget(host, stepsDir()) }

// keepRow запоминает проверку сайта. В журнал идет сам ответ, а не то, что останется в карточке вместе с прежним.
// since - когда прочитан список, из которого взят сайт.
func keepRow(row health.Row, from string, since time.Time) error {
	at := time.Now()
	card := health.SaveRowsSince([]health.Row{row}, since)
	e := history.Event{Kind: history.Check, From: from, Asked: row.Get("сайт").At, At: at}
	for _, c := range row.Checks {
		it := history.Item{Name: c.Name, Level: c.Level, Text: c.Text}
		if c.By != "" {
			it.Text += " после перенаправления на " + c.By
		}
		if !c.At.IsZero() && c.At.Before(e.Asked.Add(-time.Minute)) {
			it.Got = &c.At
		}
		if c.Unread != "" {
			it.Text += ", DNS ответил не на все"
		}
		e.Items = append(e.Items, it)
	}
	return lost(card, history.Add(row.Name, since, e))
}

// Steps проверяет сайт по шагам и запоминает итог, не трогая общую проверку и ее давность. Остановленная ничего не
// меняет. since - когда прочитан cfg.
func Steps(ctx context.Context, cfg *config.Config, since time.Time, host, from string, onStep func(reach.Step)) (*reach.Result, error) {
	return stepsUntil(ctx, cfg, since, host, from, onStep, func() bool { return ctx.Err() == nil })
}

// stepsUntil: commit решает уже под замком записи, писать ли. После его согласия остановить нельзя.
func stepsUntil(ctx context.Context, cfg *config.Config, since time.Time, host, from string, onStep func(reach.Step), commit func() bool) (*reach.Result, error) {
	r := reach.Run(ctx, host, reach.Options{OnStep: onStep, Rule: func(peer netip.Addr) string { return bypassRule(cfg.Hosts, host, peer) }})
	// Остановить могли и после последнего ответа.
	if r.Canceled || ctx.Err() != nil || !slices.Contains(siteHosts(cfg, nil), host) {
		return r, nil
	}
	return r, saveSteps(r, from, since, commit)
}

func saveSteps(r *reach.Result, from string, since time.Time, commit func() bool) error {
	if runner.DryRun {
		return nil
	}
	e := history.Event{Kind: history.Steps, From: from, Asked: r.Started, At: r.Ended, Items: []history.Item{{Name: "по шагам", Level: r.Level, Text: r.Text}}}
	if r.Way != nil && r.Way.Iface != "" {
		e.Items = append(e.Items, history.Item{Name: "маршрут", Level: level.Info, Text: r.Step(reach.Route).Text})
	}
	unlock, err := cache.Hold(stepsDir())
	if err != nil {
		return lost(err, err)
	}
	if !commit() {
		unlock()
		return nil
	}
	path := cache.Path(stepsDir(), r.Host)
	old, _ := cache.Load[stepsSaved](path)
	if !history.Removed(r.Host, since) && (old.Value.Last == nil || old.Value.Last.Started.Before(r.Started)) {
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
	return lost(err, history.Add(r.Host, since, e))
}

// LastSteps: последняя проверка по шагам и последний ответ каждого шага - без сети. Тексты прежней версии обещали
// больше, чем проверено, и заменяются только при показе.
func LastSteps(host string) (*reach.Result, map[string]reach.Step) {
	e, ok := cache.Load[stepsSaved](cache.Path(stepsDir(), host))
	if !ok {
		return nil, nil
	}
	if last := e.Value.Last; last != nil {
		if s := last.Step(reach.Route); s.Rule == "Обход VPN не настроен, сети as: не сверялись" {
			s.Rule = netsUnread
		}
		if s := last.Step(reach.TCP); strings.HasPrefix(s.Note, "Ответил ") {
			s.Note = "Адрес соединения: " + strings.TrimPrefix(s.Note, "Ответил ")
		}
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
			return "Обход VPN настроен: " + t.Value
		}
	}
	if nets {
		return netsUnread
	}
	return "Обход VPN не настроен"
}
