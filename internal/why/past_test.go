package why

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/TimurTurdyev/tim/internal/srvinfo"
	"github.com/TimurTurdyev/tim/report"
)

// slept: сервер, на котором сайт сейчас работает, а в 3 часа ночи десять минут отвечал ошибкой code.
func slept(code int, errs ...srvinfo.WhyError) *srvinfo.Why {
	w := prod()
	for i := range errs {
		errs[i].First = ago(9 * time.Hour)
	}
	w.Logs[0].Outages, w.Logs[0].Good = nil, map[string]time.Time{srvinfo.Main: ago(time.Second)}
	w.Logs[0].Past = &srvinfo.WhyPast{Since: ago(30 * time.Hour), Episodes: []srvinfo.WhyEpisode{{From: ago(9 * time.Hour), Last: ago(9*time.Hour - 10*time.Minute), End: ago(9*time.Hour - 10*time.Minute - time.Second),
		Before: ago(9*time.Hour + time.Second), Bad: 40, Codes: map[int]int{code: 40}, Clients: 12, Pages: 9, Home: true, Errors: errs}}}
	return w
}

func TestPast(t *testing.T) {
	const sock = "unix:/run/php/php8.2-fpm.sock"
	refused := func(n int) srvinfo.WhyError {
		return srvinfo.WhyError{Count: n, Addr: sock, Text: "[crit] connect() to " + sock + " failed (2: No such file or directory) while connecting to upstream"}
	}
	timeout := srvinfo.WhyError{Count: 40, Addr: sock, Text: "[error] upstream timed out (110: Connection timed out) while reading response header from upstream"}
	at := func(w *srvinfo.Why, unit, kind string, when time.Duration) {
		w.Events = append(w.Events, srvinfo.WhyEvent{At: ago(when), Kind: kind, Unit: unit + ".service"})
	}
	fall := func(w *srvinfo.Why) *srvinfo.WhyEpisode { return &w.Logs[0].Past.Episodes[0] }
	const start = 9 * time.Hour
	for name, c := range map[string]struct {
		w         func() *srvinfo.Why
		kind, key string
		sure      string
		say, not  string
	}{
		"php стоял": {func() *srvinfo.Why {
			w := slept(502, refused(40))
			at(w, "php8.2-fpm", srvinfo.Stopped, start+time.Second)
			at(w, "php8.2-fpm", srvinfo.Started, start-10*time.Minute)
			return w
		}, Down, "backend", Seen, "снова запущен в", "никто не отвечал"},
		"ошибок в журнале меньше, чем плохих ответов": {func() *srvinfo.Why { return slept(502, refused(3)) }, Down, "backend", Near, "похоже", "собирает страницы"},
		"чьи ошибки, не видно": {func() *srvinfo.Why {
			e := refused(400)
			e.Near = true
			return slept(502, e)
		}, Down, "backend", Near, "похоже", "собирает страницы"},
		"ошибка не о том коде": {func() *srvinfo.Why { return slept(500, timeout) }, Down, "", Unknown, "не нашел", "не успевало"},
		"журнал ошибок молчит": {func() *srvinfo.Why { return slept(500) }, Down, "", Unknown, "не нашел", ""},
		"перед сбоем запускалась копия базы": {func() *srvinfo.Why {
			w := slept(504, timeout)
			w.Jobs = []srvinfo.WhyJob{{At: ago(start + 40*time.Second), Name: "mysqldump", Who: "root"}, {At: ago(start + 5*time.Minute), Name: "certbot"}}
			return w
		}, Down, "slow", Seen, "запущен mysqldump (cron, root)", "certbot"},
		"копия базы была после сбоя": {func() *srvinfo.Why {
			w := slept(504, timeout)
			w.Jobs = []srvinfo.WhyJob{{At: ago(start - time.Minute), Name: "mysqldump", Who: "root"}}
			return w
		}, Down, "slow", Seen, "Приложение не успевало ответить", "mysqldump"},
		"ошибка у части запросов": {func() *srvinfo.Why {
			w := slept(504, timeout)
			fall(w).Good = 400
			return w
		}, Partly, "slow", Seen, "ошибка у части запросов", "не работал"},
		"одну страницу открывал один человек": {func() *srvinfo.Why {
			w := slept(500)
			fall(w).Sole, fall(w).Clients = true, 1
			return w
		}, OnePage, "", Unknown, "адрес не показываю", "клиенту"},
		"nginx стоял": {func() *srvinfo.Why {
			w := slept(502)
			w.Logs[0].Past.Episodes = nil
			at(w, "nginx", srvinfo.Stopped, start)
			at(w, "nginx", srvinfo.Started, start-time.Minute)
			return w
		}, WebOff, "web-down", Seen, "остановлен", ""},
		"сервер перезагружали": {func() *srvinfo.Why {
			w := slept(502)
			w.Logs[0].Past.Episodes = nil
			at(w, "nginx", srvinfo.Stopped, start)
			at(w, "nginx", srvinfo.Started, start-time.Minute)
			w.Boot = ago(start - 40*time.Second)
			return w
		}, Reboot, "reboot", Seen, "Сервер перезагружался", "Веб-сервер nginx"},
		"запросы не доходили": {func() *srvinfo.Why {
			w := slept(502)
			w.Logs[0].Past.Episodes = nil
			w.Logs[0].Past.Quiet = []srvinfo.WhySpan{{From: ago(start), To: ago(start - 5*time.Minute)}}
			return w
		}, Silence, "silence", Near, "похоже, сервер был недоступен", "клиенту"},
	} {
		t.Run(name, func(t *testing.T) {
			r := opened()
			r.Started = ago(3 * time.Second)
			d := Past(Glance(Views{Site: "shop.example.com", First: r}, asked), r, *c.w(), Visit{Alias: "prod", Took: 3 * time.Second})
			raw, _ := json.Marshal(d.Page())
			all := string(raw)
			if len(d.Falls) != 1 {
				t.Fatalf("сбоев %d: %s", len(d.Falls), all)
			}
			if f := d.Falls[0]; f.Kind != c.kind || f.Key != c.key || f.Sure != c.sure || !strings.Contains(all, c.say) || c.not != "" && strings.Contains(all, c.not) {
				t.Errorf("%q, %q, %q; жду %q, %q, %q, с \"%s\" и без \"%s\"\n%s", f.Kind, f.Key, f.Sure, c.kind, c.key, c.sure, c.say, c.not, all)
			}
			if technical.MatchString(strings.ReplaceAll(d.Letter, "shop.example.com", "")) {
				t.Errorf("техническое в письме: %s", d.Letter)
			}
		})
	}
}

// "Сбоев не было" говорим, только когда ответы сайта были видны.
func TestPastBlind(t *testing.T) {
	look := func(w *srvinfo.Why) Day {
		r := opened()
		r.Started = ago(3 * time.Second)
		return Past(Glance(Views{Site: "shop.example.com", First: r}, asked), r, *w, Visit{Alias: "prod", Took: 3 * time.Second})
	}
	clean := func() *srvinfo.Why {
		w := slept(500)
		w.Logs[0].Past.Episodes = nil
		return w
	}
	if d := look(clean()); d.Level != report.OK || !strings.Contains(d.Text, "За сутки сбоев не было") {
		t.Errorf("тихие сутки: %q %s", d.Level, d.Text)
	}
	w := clean()
	w.Logs[0].Past.Since = ago(2 * time.Hour)
	if d := look(w); !strings.Contains(d.Text, "откуда помнит журнал") {
		t.Errorf("журнал короче суток: %s", d.Text)
	}
	w = clean()
	w.Shared = true
	if d := look(w); d.Level != report.Skip || strings.Contains(d.Text, "не было") {
		t.Errorf("общий журнал без имени сайта: %q %s", d.Level, d.Text)
	}
	w = clean()
	w.Logs = nil
	if d := look(w); d.Level != report.Skip || strings.Contains(d.Text, "не было") {
		t.Errorf("журнала нет: %q %s", d.Level, d.Text)
	}
}
