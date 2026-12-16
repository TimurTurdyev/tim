package sites

import (
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/TimurTurdyev/tim/internal/app"
	"github.com/TimurTurdyev/tim/internal/cache"
	"github.com/TimurTurdyev/tim/internal/config"
	"github.com/TimurTurdyev/tim/internal/health"
	"github.com/TimurTurdyev/tim/internal/inspect"
	"github.com/TimurTurdyev/tim/internal/level"
	"github.com/TimurTurdyev/tim/internal/notify"
	"github.com/TimurTurdyev/tim/internal/par"
	"github.com/TimurTurdyev/tim/internal/paths"
	"github.com/TimurTurdyev/tim/internal/runner"
	"github.com/TimurTurdyev/tim/internal/schedule"
	"github.com/TimurTurdyev/tim/internal/servers"
	"github.com/TimurTurdyev/tim/internal/ui"
	"github.com/TimurTurdyev/tim/internal/view"
	"github.com/TimurTurdyev/tim/report"
)

// Итог обхода - одно сообщение: только новое со степенью ✕ или ▲ с прошлого уведомления. Уведомление
// каждое утро "всё в порядке" или с теми же строками быстро приучает его не читать.

// seriousCols: колонки, где ▲ - повод написать; git - дело рабочего стола, сервер пишет свои строки.
var seriousCols = []string{"сайт", "сертификат", "почта", "домен", "секреты", "зависимости"}

// alert: строка уведомления и её ключ - по ключу понятно, что о ней уже писали, даже если числа в ней сменились.
type alert struct{ key, line string }

// roundDomains: регистрируемые домены сайтов - для наблюдения записей и выпусков сертификатов.
func roundDomains(hosts []string) []string {
	var out []string
	for _, h := range hosts {
		if base := inspect.Registrable(h); !slices.Contains(out, base) {
			out = append(out, base)
		}
	}
	return out
}

// watchDomains: записи доменов обхода сравниваются с прошлым разом, без quiet - и выпуски сертификатов.
func watchDomains(domains []string, quiet bool) {
	par.Map(domains, 4, func(d string) domainWatch { return watchDomain(d, quiet) })
}

// watchOutsides: имена и порты доменов обхода снаружи - только ночью: это десятки запросов на домен.
func watchOutsides(env *app.Env, domains []string) {
	par.Map(domains, 2, func(d string) bool { watchOutside(env, d); return true })
}

func roundAlerts(rows []health.Row, domains, aliases []string) []alert {
	var out []alert
	for _, r := range rows {
		for _, c := range r.Checks {
			f := c.Finding()
			if f.Level == level.Bad && f.Area != "сервер" || f.Level == level.Warn && slices.Contains(seriousCols, f.Area) {
				out = append(out, alert{r.Name + "|" + f.Area + "|" + f.Text, mark(f.Level) + " " + r.Name + ": " + f.Why})
			}
		}
	}
	for _, a := range aliases {
		for _, l := range servers.RoundLines(a) {
			key := l
			if strings.Contains(l, "не отвечает") {
				key = "miss " + a
			}
			out = append(out, alert{key, l})
		}
	}
	for _, d := range domains {
		if news := domainNews(d); len(news) > 0 {
			l := "▲ " + d + ": " + strings.Join(news, ", ")
			out = append(out, alert{l, l})
		}
	}
	return out
}

func mark(l level.Level) string {
	if l == level.Bad {
		return "✕"
	}
	return "▲"
}

// notifyRound: только то, о чём ещё не писали; написанное, которое ушло, забывается - вернётся, напишем снова.
func notifyRound(cfg *config.Config, rows []health.Row, domains, aliases []string, blind error) {
	all := roundAlerts(rows, domains, aliases)
	if blind != nil {
		all = append([]alert{{"blind", mark(level.Bad) + " серверы не проверены: " + blind.Error()}}, all...)
	}
	path := cache.Path(paths.State("notified"), "round")
	sent, _ := cache.Load[[]string](path)
	var fresh []string
	keys := make([]string, 0, len(all))
	for _, a := range all {
		keys = append(keys, a.key)
		if !slices.Contains(sent.Value, a.key) {
			fresh = append(fresh, a.line)
		}
	}
	if !runner.DryRun {
		_ = cache.Store(path, keys, 0o600)
	}
	if len(fresh) == 0 {
		return
	}
	title := fmt.Sprintf("tim · обход %s · %s", time.Now().Format("15:04"), roundScope(rows, domains, aliases))
	schedule.Notify(title, strings.Join(fresh[:min(3, len(fresh))], "\n"))
	if len(notify.Configured(cfg.Notify)) == 0 {
		return
	}
	if err := notify.Send(cfg.Notify, title, strings.Join(fresh, "\n")+"\nоткрыть: tim"); err != nil {
		ui.Println(ui.Warn("уведомление не ушло: " + err.Error()))
	}
}

func roundScope(rows []health.Row, domains, aliases []string) string {
	var parts []string
	if n := len(aliases); n > 0 {
		parts = append(parts, ui.Count(n, "сервер", "сервера", "серверов"))
	}
	if n := len(domains); n > 0 {
		parts = append(parts, ui.Count(n, "домен", "домена", "доменов"))
	}
	if sites := len(rows) - len(aliases); sites > 0 {
		parts = append(parts, ui.Count(sites, "сайт", "сайта", "сайтов"))
	}
	return strings.Join(parts, ", ")
}

// notifyStatus: куда уходит итог обхода.
func notifyStatus(cfg *config.Config) error {
	where := notify.Configured(cfg.Notify)
	r := report.Report{Schema: "tim.notify/1", Data: struct {
		Targets []string `json:"targets"`
	}{append([]string{}, where...)}}
	if len(where) == 0 {
		r.Blocks = []report.Block{report.Note("итог обхода - только уведомлением системы; Telegram и ntfy - раздел [notify] в конфиге, пример: tim notify --help")}
	} else {
		r.Blocks = []report.Block{report.Facts{{Key: "итог обхода уходит", Value: strings.Join(where, ", ") + " и уведомлением системы"}}}
	}
	return view.Show(r, view.AsJSON)
}

// notifyTest: пробное сообщение.
func notifyTest(cfg *config.Config) error {
	where := notify.Configured(cfg.Notify)
	if len(where) == 0 {
		return ui.Errorf("слать некуда: в конфиге нет [notify] с telegram и chat или ntfy")
	}
	if runner.DryRun {
		ui.Println(ui.Dim("dry-run: пробное сообщение в " + strings.Join(where, ", ") + " не отправлено"))
		return nil
	}
	if err := notify.Send(cfg.Notify, "tim · проверка уведомлений", "так будет выглядеть итог обхода\nоткрыть: tim"); err != nil {
		return ui.Errorf("не ушло: %v", err)
	}
	ui.Println(ui.Label("ушло: ") + strings.Join(where, ", "))
	return nil
}
