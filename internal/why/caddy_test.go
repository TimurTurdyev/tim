package why

import (
	"context"
	"crypto/x509"
	"encoding/json"
	"errors"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/TimurTurdyev/tim/internal/reach"
	"github.com/TimurTurdyev/tim/internal/srvinfo"
	"github.com/TimurTurdyev/tim/report"
)

const noAnswer = "dial tcp 127.0.0.1:3000: connect: connection refused -> http://127.0.0.1:3000"

// caddied: здоровый сервер с Caddy. Журнала запросов у сайта нет: так по умолчанию.
func caddied() *srvinfo.Why {
	w := prod()
	w.Web, w.WebUnit, w.PortBy, w.Logs = srvinfo.Caddy, "caddy", "caddy", nil
	w.ErrorsSince = ago(48 * time.Hour)
	w.Units = map[string]string{"caddy.service": "active", "shopapp.service": "active"}
	w.Backends = []srvinfo.WhyBackend{{Addr: "127.0.0.1:3000", State: "listen", Program: "node", Unit: "shopapp.service"}}
	w.Unread = []srvinfo.WhyUnread{{What: srvinfo.WhyRequests, Why: srvinfo.Turned}}
	return w
}

// keeping: все время съемки наш запрос стоял у приложения на адресе where.
func keeping(where string) srvinfo.WhyWatch {
	x := srvinfo.WhyWatch{End: srvinfo.WatchOurs, Lasted: 10 * time.Second, Where: where}
	for i := range 30 {
		x.Ticks = append(x.Ticks, srvinfo.WhyTick{At: time.Duration(i) * 300 * time.Millisecond, PID: 700, Threads: 2, Name: "python3", Doing: "other"})
	}
	return x
}

func TestCaddyInside(t *testing.T) {
	const caa = "HTTP 403 urn:ietf:params:acme:error:caa - CAA record for shop.example.com prevents issuance"
	hung, noTLS, refusal := stopped(reach.HTTP, context.DeadlineExceeded), stopped(reach.TLS, errors.New("remote error: tls: internal error")), stopped(reach.TCP, syscall.ECONNREFUSED)
	expired := stopped(reach.TLS, errors.New("x509"))
	expired.Leaf = &x509.Certificate{NotAfter: ago(48 * time.Hour), DNSNames: []string{"shop.example.com"}}
	muted := srvinfo.WhyUnread{What: srvinfo.WhyErrors, Why: "muted"}
	failed := func(w *srvinfo.Why, text string) {
		w.WebOn, w.Port, w.PortBy, w.Units["caddy.service"] = false, "silent", "", "failed"
		w.Emerg = srvinfo.WhyNote{At: ago(time.Minute), Text: text}
		w.Events = []srvinfo.WhyEvent{{At: ago(time.Minute), Kind: srvinfo.Failed, Unit: "caddy.service"}}
	}
	for name, c := range map[string]struct {
		r         *reach.Result
		set       func(w *srvinfo.Why)
		key, sure string
		who       string
		say, not  string
	}{
		"приложение не слушает": {code5(502), func(w *srvinfo.Why) {
			mine(w, "127.0.0.1:3000", noAnswer)
			w.Backends = up("127.0.0.1:3000 silent")
			w.Hurt = 2
		}, "silent", Seen, Others, "По адресу 127.0.0.1:3000 никто не отвечает", "nginx"},
		"второй адрес жив, но Caddy к нему сам не уходит": {code5(502), func(w *srvinfo.Why) {
			mine(w, "127.0.0.1:3000", noAnswer)
			w.Backends = up("127.0.0.1:3000 silent", "127.0.0.1:3001 listen")
		}, "silent", Seen, Nobody, "По адресу 127.0.0.1:3000 никто не отвечает", ""},
		"ошибки спрятаны, а порт пуст": {code5(502), func(w *srvinfo.Why) {
			w.Unread = append(w.Unread, muted)
			w.Backends = up("127.0.0.1:3000 silent")
		}, "silent", Seen, Nobody, "handle_errors", "не записал"},
		"ошибки спрятаны, порт занят": {code5(502), func(w *srvinfo.Why) {
			w.Unread = append(w.Unread, muted)
		}, "unknown", Unknown, Nobody, "handle_errors в настройке прячет его", "не записал"},
		"500 отдало приложение": {code5(500), func(*srvinfo.Why) {}, "unknown", Unknown, Nobody, "Caddy своей ошибки на наш запрос не записал: код 500 отдало приложение", "за сутки"},
		"чужая ошибка на другой странице": {code5(500), func(w *srvinfo.Why) {
			mine(w, "127.0.0.1:3000", noAnswer)
			w.Errors[0].Mine = false
		}, "unknown", Unknown, Nobody, "Причину не нашел", "никто не отвечает"},
		"404 не в журнале ошибок": {code5(404), func(*srvinfo.Why) {}, "unknown", Unknown, Nobody, "О кодах 4xx Caddy", "отдало приложение"},
		"сокет закрыт": {code5(502), func(w *srvinfo.Why) {
			mine(w, "unix:/run/shop/app.sock", "dial unix /run/shop/app.sock: connect: permission denied -> http://unix:/run/shop/app.sock")
		}, "socket", Seen, Nobody, "Caddy не пускают к приложению", ""},
		"приложение отвечает не по HTTP": {code5(502), func(w *srvinfo.Why) {
			mine(w, "127.0.0.1:3000", "net/http: HTTP/1.x transport connection broken: malformed HTTP response -> http://127.0.0.1:3000")
		}, "garbled", Seen, Nobody, "не по HTTP", ""},
		"приложение не отвечает, журнала запросов нет": {hung, func(*srvinfo.Why) {}, "slow", Near, Nobody, "улики нет", ""},
		"не отвечает, а порт пуст":                     {hung, func(w *srvinfo.Why) { w.Backends = up("127.0.0.1:3000 silent") }, "unknown", Unknown, Nobody, "", "приняло запрос"},
		"код задан в настройке":                        {code5(503), func(w *srvinfo.Why) { w.SelfCode = "503" }, "self", Seen, Nobody, "Caddy сам отвечает ошибкой 503", ""},
		"в настройке задан другой код":                 {code5(502), func(w *srvinfo.Why) { w.SelfCode = "503" }, "unknown", Unknown, Nobody, "", "сам отвечает"},
		"503 на пустой порт Caddy не отдает": {code5(503), func(w *srvinfo.Why) {
			w.Unread = append(w.Unread, muted)
			w.Backends = up("127.0.0.1:3000 silent")
		}, "unknown", Unknown, Nobody, "Причину не нашел", "никто не"},
		"такой код бывает и по условию": {code5(502), func(w *srvinfo.Why) {
			w.Unread, w.SelfMaybe = append(w.Unread, muted), []string{"502"}
			w.Backends = up("127.0.0.1:3000 silent")
		}, "unknown", Unknown, Nobody, "правило, которое само отвечает ошибкой", "никто не"},
		"перед приложением служба входа": {hung, func(w *srvinfo.Why) {
			w.Backends = up("127.0.0.1:3001 listen", "127.0.0.1:3000 listen")
		}, "unknown", Unknown, Nobody, "127.0.0.1:3001, 127.0.0.1:3000. Кто из них молчит, не видно", "приложение приняло"},
		"то же, и запрос виден в журнале": {hung, func(w *srvinfo.Why) {
			w.Logs = []srvinfo.WhyLog{{Path: "/var/log/caddy/shop.log", Lines: 100, Sorted: true, Own: 1, OwnLast: ago(time.Second), OwnHit: ago(time.Second), OwnCode: 499}}
			w.Backends = up("127.0.0.1:3001 listen", "127.0.0.1:3000 silent")
		}, "hang", Seen, Nobody, "Кто из них молчит, не видно", "риложение приняло"},
		"съемка видит, что молчит служба входа": {hung, func(w *srvinfo.Why) {
			w.Backends = up("127.0.0.1:3001 listen", "127.0.0.1:3000 listen")
			w.Watch = keeping("*:3001")
		}, "slow", Seen, Nobody, "Запрос держит программа python3 на 127.0.0.1:3001", "Кто из них"},
		"съемка видит, что молчит приложение, журнала нет": {hung, func(w *srvinfo.Why) { w.Watch = keeping("127.0.0.1:3000") }, "slow", Seen, Nobody, "Ее собирает приложение python3", "улики нет"},
		"съемка узнала запрос, а адрес не из настройки": {hung, func(w *srvinfo.Why) {
			w.Backends = up("127.0.0.1:3001 listen", "127.0.0.1:3000 listen")
			w.Watch = keeping("127.0.0.1:9000")
		}, "slow", Seen, Nobody, "Кто из них молчит, не видно", "Запрос держит"},
		"журнал короче суток": {code5(502), func(w *srvinfo.Why) {
			mine(w, "127.0.0.1:3000", noAnswer)
			other := w.Errors[0]
			other.Mine, other.Count, other.First = false, 40, ago(10*time.Minute)
			w.Errors, w.Backends, w.ErrorsSince = append(w.Errors, other), up("127.0.0.1:3000 silent"), ago(10*time.Minute)
		}, "silent", Seen, Nobody, "40 раз с ", "впервые"},
		"сайт записан только для http": {noTLS, func(w *srvinfo.Why) { w.Block = "plain" }, "no-https", Seen, All, "https для него не включен", "нет такого сайта"},
		"nginx стоит, а в Caddy только http": {refusal, func(w *srvinfo.Why) {
			w.Port, w.PortBy, w.Block = "silent", "", "plain"
			happened(w, "nginx", srvinfo.StartFailed, time.Minute)
		}, "web-down", Near, All, "https за него принимал nginx или он не настроен вовсе", ""},
		"сертификат не дали": {noTLS, func(w *srvinfo.Why) {
			w.Refused = srvinfo.WhyRefused{First: ago(time.Hour), Last: ago(time.Minute), Text: caa, Whole: caa}
		}, "cert-none", Seen, All, "запись CAA", ""},
		"сертификат не дали, а на диске есть годный": {noTLS, func(w *srvinfo.Why) {
			w.Refused = srvinfo.WhyRefused{First: ago(time.Hour), Last: ago(time.Minute), Text: caa, Whole: caa}
			w.Certs = []srvinfo.WhyCert{{Path: "/var/lib/caddy/shop.crt", Till: asked.AddDate(0, 1, 0)}}
		}, "handshake", Unknown, Nobody, "", "не смог получить"},
		"такого сайта в настройке нет": {noTLS, func(w *srvinfo.Why) { w.Names, w.Block, w.Backends = nil, "default", nil }, "no-site", Unknown, Nobody, "нет такого сайта", "клиенту"},
		"настройка не прочитана":       {noTLS, func(w *srvinfo.Why) { w.Conf, w.Names, w.Block, w.Backends = "none", nil, "", nil }, "handshake", Unknown, Nobody, "", "нет такого сайта"},
		"сертификат не продлился": {expired, func(w *srvinfo.Why) {
			w.Refused = srvinfo.WhyRefused{First: ago(time.Hour), Last: ago(time.Minute), Renew: true, Text: "HTTP 429 rateLimited", Whole: "HTTP 429 rateLimited"}
		}, "cert-expired", Seen, All, "не смог его продлить: центр сертификатов временно отказывает", "certbot"},
		"опечатка в настройке": {refusal, func(w *srvinfo.Why) { failed(w, "/etc/caddy/Caddyfile:2: unrecognized directive: reverse_proxi") }, "web-conf", Seen, All, "caddy validate", "nginx"},
		"порт 80 занят": {refusal, func(w *srvinfo.Why) {
			failed(w, "http app module: start: listening on :80: listen tcp :80: bind: address already in use")
		}, "port-taken", Seen, All, "Caddy не запустился: порт 80 занят", "validate"},
		"порт 443 занял другой веб-сервер": {noTLS, func(w *srvinfo.Why) {
			failed(w, "http app module: start: listening on :443: listen tcp :443: bind: address already in use")
			w.Port, w.PortBy = "listen", "nginx"
		}, "port-taken", Seen, All, "Caddy не запустился: порт 443 занят, его держит nginx", ""},
		"новую настройку не принял": {code5(502), func(w *srvinfo.Why) {
			mine(w, "127.0.0.1:3000", noAnswer)
			w.Backends = up("127.0.0.1:3000 silent")
			w.Reload = srvinfo.WhyNote{At: ago(time.Hour), Text: "/etc/caddy/Caddyfile:2: unrecognized directive: reverse_proxi"}
		}, "silent", Seen, Nobody, "не принял новую настройку и работает с прежней", ""},
	} {
		t.Run(name, func(t *testing.T) {
			w := caddied()
			c.set(w)
			c.r.Started = ago(3 * time.Second)
			a, _ := Outside(Views{Site: "shop.example.com", First: c.r, Public: public(report.Bad, "", oldIP)}, asked)
			a = Inside(a, c.r, *w, Visit{Alias: "prod", Took: 3 * time.Second})
			raw, _ := json.Marshal(a.Page())
			all := string(raw)
			if a.Key != c.key || a.Sure != c.sure || a.Who != c.who || !strings.Contains(all, c.say) || c.not != "" && strings.Contains(all, c.not) {
				t.Errorf("%q, %q, %q; жду %q, %q, %q, с \"%s\" и без \"%s\"\n%s", a.Key, a.Sure, a.Who, c.key, c.sure, c.who, c.say, c.not, all)
			}
			if letter := strings.ReplaceAll(a.Letter, "shop.example.com", ""); technical.MatchString(letter) || strings.Contains(strings.ToLower(letter), "caddy") {
				t.Errorf("техническое в письме: %s", a.Letter)
			}
		})
	}
}

// Без журнала запросов нельзя сказать ни "сбоев не было", ни сколько сайт лежал, но свои ошибки Caddy помнит.
func TestCaddyPast(t *testing.T) {
	look := func(w *srvinfo.Why) (Day, string) {
		r := opened()
		r.Started = ago(3 * time.Second)
		d := Past(Glance(Views{Site: "shop.example.com", First: r}, asked), r, *w, Visit{Alias: "prod", Took: 3 * time.Second})
		return d, d.Text + "\n" + strings.Join(d.Facts, "\n")
	}
	w := caddied()
	d, all := look(w)
	if d.Level != report.Skip || !strings.Contains(all, "журнал запросов сайта выключен") || strings.Contains(all, "сбоев не было") || !strings.Contains(all, "Своих ошибок Caddy за сутки не записал") {
		t.Errorf("тихо: %q %s", d.Level, all)
	}
	turned := w.Unread
	w.Unread = []srvinfo.WhyUnread{{What: srvinfo.WhyRequests + " journal:caddy", Why: srvinfo.TimedOut}}
	if _, all = look(w); strings.Contains(all, "сбоев не было") || !strings.Contains(all, "прочитан не до конца") {
		t.Errorf("журнал службы не дочитан: %s", all)
	}
	w.Unread, w.Odd = turned, 6
	if _, all = look(w); !strings.Contains(all, "только на испорченные запросы роботов, 6 раз") {
		t.Errorf("ошибки вызвали роботы: %s", all)
	}
	w.ErrorsSince = ago(time.Hour)
	if _, all = look(w); strings.Contains(all, "за сутки") || !strings.Contains(all, "откуда помнит журнал") {
		t.Errorf("журнал помнит только час: %s", all)
	}
	w.ErrorsSince = time.Time{}
	if _, all = look(w); strings.Contains(all, "не записал") || !strings.Contains(all, "нет ни одной строки Caddy") {
		t.Errorf("журнал пуст: %s", all)
	}
	w.ErrorsSince = ago(48 * time.Hour)
	w.Unread = append(w.Unread, srvinfo.WhyUnread{What: srvinfo.WhyErrors, Why: "muted"})
	if _, all = look(w); strings.Contains(all, "не записал") {
		t.Errorf("журнал ошибок молчит по настройке: %s", all)
	}
	w = caddied()
	w.Errors = []srvinfo.WhyError{{First: ago(3 * time.Hour), Last: ago(2 * time.Hour), Count: 40, Addr: "127.0.0.1:3000", Text: noAnswer}}
	if d, all = look(w); d.Level != report.Warn || !strings.Contains(d.Text, "Caddy записал 40 ошибок с ") || !strings.Contains(all, "сколько это длилось, не видно") || strings.Contains(all, "сайт не работал") {
		t.Errorf("ошибки были: %q %s", d.Level, all)
	}
	// Битое тело запроса Caddy возвращает кодом 502, и сбоем сайта это не было.
	w = caddied()
	bad := srvinfo.WhyEpisode{From: ago(time.Hour), Last: ago(time.Hour), Bad: 10, Codes: map[int]int{502: 10}, Clients: 2, Pages: 3,
		Errors: []srvinfo.WhyError{{First: ago(time.Hour), Last: ago(time.Hour), Count: 10, Text: "invalid byte in chunk length"}}}
	w.Logs = []srvinfo.WhyLog{{Path: "/var/log/caddy/shop.log", Lines: 100, Sorted: true, Past: &srvinfo.WhyPast{Since: ago(20 * time.Hour), Episodes: []srvinfo.WhyEpisode{bad}}}}
	if d, all = look(w); len(d.Falls) != 0 || !strings.Contains(all, "сбоев не было") {
		t.Errorf("робот с битыми запросами: %s", all)
	}
	w.Logs[0].Past.Episodes[0].Bad = 100
	if d, _ = look(w); len(d.Falls) != 1 {
		t.Errorf("настоящий сбой пропал")
	}
}

// Запрос к PHP Caddy не обрывает, даже если посетитель ушел: оставшийся наш, только если ответа tim не дождался.
func TestCaddyKept(t *testing.T) {
	hung, late := stopped(reach.HTTP, context.DeadlineExceeded), code5(200)
	late.First = 5 * time.Second
	for name, c := range map[string]struct {
		end   string
		kept  bool
		again *reach.Result
		want  bool
	}{
		"остался, ответа не было":                         {srvinfo.WatchKept, true, hung, true},
		"остался, а ответ пришел":                         {srvinfo.WatchKept, true, late, false},
		"кончился с ответом, рядом чужой":                 {srvinfo.WatchOurs, true, late, true},
		"ушли без ответа, а кончился не тот, что остался": {srvinfo.WatchOurs, true, hung, false},
		"кончился вместе с уходом":                        {srvinfo.WatchOurs, false, hung, true},
	} {
		w := caddied()
		w.Watch = keeping("127.0.0.1:3000")
		w.Watch.End, w.Watch.Kept = c.end, c.kept
		if got := newJudge(&Answer{Asked: asked}, hung, *w, Visit{Tries: Tries{Again: c.again}}).sighted(); got != c.want {
			t.Errorf("%s: %v, жду %v", name, got, c.want)
		}
	}
}
