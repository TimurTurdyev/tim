package why

import (
	"context"
	"crypto/x509"
	"encoding/json"
	"errors"
	"net/netip"
	"regexp"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/TimurTurdyev/tim/internal/oneoff"
	"github.com/TimurTurdyev/tim/internal/reach"
	"github.com/TimurTurdyev/tim/internal/srvinfo"
	"github.com/TimurTurdyev/tim/report"
)

const (
	oldIP = "192.0.2.17"
	newIP = "192.0.2.18"
)

func code5(n int) *reach.Result {
	return &reach.Result{Host: "shop.example.com", Status: n, Text: "Сервер отвечает ошибкой", Level: report.Bad, Addrs: []string{oldIP}, Peer: oldIP}
}

func stopped(step string, err error) *reach.Result {
	return &reach.Result{Host: "shop.example.com", Stop: step, Err: err, Text: "Не открылся", Level: report.Bad, Addrs: []string{oldIP}, Peer: oldIP}
}

func opened() *reach.Result {
	return &reach.Result{Host: "shop.example.com", Status: 200, Text: "Открывается", Level: report.OK, Addrs: []string{oldIP}, Peer: oldIP}
}

func turned(cookie bool) *reach.Result {
	return &reach.Result{Host: "shop.example.com", Status: 302, Redirect: "https://shop.example.com", Next: "/", Cookie: cookie, Text: "Отправляет", Level: report.OK}
}

func public(level report.Level, key, addr string) *Public {
	p := &Public{Verdict: oneoff.Verdict{Key: key, Level: level, Text: "ответ публичного DNS", Why: "потому", Fix: "поправить"}}
	if addr != "" {
		p.Addrs = []netip.Addr{netip.MustParseAddr(addr)}
	}
	return p
}

func TestOutside(t *testing.T) {
	now := time.Date(2026, 12, 26, 12, 0, 0, 0, time.UTC)
	cert := func(till time.Time, name string) *reach.Result {
		r := stopped(reach.TLS, errors.New("x509"))
		r.Leaf = &x509.Certificate{NotBefore: till.AddDate(0, -3, 0), NotAfter: till, DNSNames: []string{name}}
		return r
	}
	expired, foreign := cert(now.AddDate(0, 0, -2), "shop.example.com"), cert(now.AddDate(0, 1, 0), "shop.example.com")
	timeout := stopped(reach.TCP, context.DeadlineExceeded)
	locked := code5(401)
	locked.Refusal = &reach.Refusal{Stock: "nginx", Auth: "basic"}
	elsewhere := opened()
	elsewhere.Peer = newIP
	both := func(level report.Level) *Public {
		p := public(level, "", oldIP)
		p.Addrs, p.Peer = append(p.Addrs, netip.MustParseAddr(newIP)), newIP
		return p
	}
	for name, c := range map[string]struct {
		v      Views
		key    string
		who    string
		inside bool
	}{
		"открыт": {Views{First: opened()}, "open", Nobody, false},
		"502":    {Views{First: code5(502), Public: public(report.Bad, "error", oldIP)}, "", Nobody, true},
		"502 через VPN, мимо него открылось": {Views{First: code5(502), Direct: opened(), Public: public(report.Bad, "error", oldIP)}, "", Nobody, true},
		"403 только через VPN":               {Views{First: code5(403), Direct: opened(), Again: code5(403), Public: public(report.Bad, "error", oldIP)}, "vpn", Me, false},
		"403 через VPN, а на повторе 502":    {Views{First: code5(403), Direct: opened(), Again: code5(502), Public: public(report.Bad, "error", oldIP)}, "", Nobody, true},
		"404 только через VPN":               {Views{First: code5(404), Direct: opened(), Again: code5(404), Public: public(report.Warn, "error", oldIP)}, "", Nobody, true},
		"обрыв через VPN повторился":         {Views{First: timeout, Direct: opened(), Again: stopped(reach.TLS, syscall.ECONNRESET), Public: public(report.Bad, "late", oldIP)}, "vpn", Me, false},
		"обрыв через VPN не повторился":      {Views{First: timeout, Direct: opened(), Again: opened(), Public: public(report.Bad, "late", oldIP)}, "", Nobody, true},
		"сайт под паролем":                   {Views{First: locked, Public: public(report.Warn, "error", oldIP)}, "password", Nobody, false},
		"старый адрес в hosts":               {Views{Pinned: true, First: timeout, Public: public(report.OK, "ok", newIP)}, "old-addr", Me, false},
		"имени нет нигде":                    {Views{First: stopped(reach.DNS, errors.New("no such host")), Public: public(report.Bad, "missing", "")}, "dns", All, false},
		"имени нет только здесь":             {Views{First: stopped(reach.DNS, errors.New("no such host")), Public: public(report.OK, "ok", newIP)}, "dns-here", Me, false},
		"DNS молчит везде":                   {Views{First: stopped(reach.DNS, context.DeadlineExceeded), Public: public(report.Warn, "unknown", "")}, "no-net", Nobody, false},
		"нет сети":                           {Views{First: stopped(reach.TCP, syscall.ENETUNREACH), Public: public(report.Skip, "unknown", "")}, "no-net", Nobody, false},
		"просрочен":                          {Views{First: expired, Public: public(report.Bad, "cert-expired", oldIP)}, "cert-expired", All, true},
		"подмена сертификата":                {Views{First: foreign, Direct: opened(), Public: public(report.OK, "ok", oldIP)}, "cert-here", Me, false},
		"просрочен, а мимо VPN тишина":       {Views{First: expired, Direct: stopped(reach.TCP, context.DeadlineExceeded), Public: public(report.Bad, "cert-expired", oldIP)}, "cert-expired", All, true},
		"другой адрес, но не из hosts":       {Views{First: timeout, Public: public(report.OK, "ok", newIP)}, "other-addr", Nobody, false},
		"другой адрес отвечает 502":          {Views{First: code5(502), Public: public(report.OK, "ok", newIP)}, "", Nobody, true},
		"просрочен на одном из двух":         {Views{First: expired, Public: &Public{Verdict: oneoff.Verdict{Level: report.OK}, Addrs: []netip.Addr{netip.MustParseAddr(oldIP), netip.MustParseAddr(newIP)}, Peer: newIP, GoodCert: true}}, "cert-expired", Part, true},
		"просрочен на одном из двух, VPN":    {Views{First: expired, Direct: elsewhere, Public: both(report.Bad)}, "cert-expired", All, true},
		"просрочен по забытому адресу":       {Views{First: expired, Public: &Public{Verdict: oneoff.Verdict{Level: report.Bad}, Addrs: []netip.Addr{netip.MustParseAddr(newIP)}, Peer: newIP, GoodCert: true}}, "other-addr", Nobody, false},
		"403 на одном адресе из двух, VPN":   {Views{First: code5(403), Direct: elsewhere, Again: code5(403), Public: both(report.Bad)}, "", Nobody, true},
		"отвечает через раз, VPN":            {Views{First: code5(403), Direct: opened(), Again: code5(403), Public: public(report.OK, "ok", oldIP)}, "", Nobody, true},
		"за одним адресом два сертификата":   {Views{First: expired, Public: &Public{Verdict: oneoff.Verdict{Level: report.OK}, Addrs: []netip.Addr{netip.MustParseAddr(oldIP)}, Peer: oldIP, GoodCert: true}}, "cert-expired", Part, true},
		"страница входа в сеть":              {Views{First: cert(now.AddDate(0, 1, 0), "wifi.cafe.test"), Public: public(report.Warn, "unknown", "")}, "portal", Nobody, false},
		"сертификат на другое имя":           {Views{First: cert(now.AddDate(0, 1, 0), "b.test"), Public: public(report.Bad, "", oldIP)}, "cert-name", All, true},
		"сертификат из будущего":             {Views{First: cert(now.AddDate(0, 6, 0), "shop.example.com"), Public: public(report.Bad, "", oldIP)}, "cert-early", Nobody, true},
		"имени нет здесь, а сайт лежит":      {Views{First: stopped(reach.DNS, errors.New("no such host")), Public: public(report.Bad, "error", newIP)}, "dns-here", Nobody, false},
		"403 на внутренней странице, VPN":    {Views{Inner: true, First: code5(403), Direct: opened(), Again: code5(403), Public: public(report.OK, "moved", oldIP)}, "vpn", Me, false},
		"со второй попытки":                  {Views{First: opened(), Blip: "Сервер оборвал TLS"}, "open", Nobody, false},
		"круг перенаправлений":               {Views{First: turned(false), Loop: true}, "loop", Nobody, false},
		"круг с cookie":                      {Views{First: turned(true), Loop: true}, "redirect", Nobody, false},
		"404":                                {Views{First: code5(404), Public: public(report.Warn, "error", oldIP)}, "", Nobody, true},
	} {
		t.Run(name, func(t *testing.T) {
			c.v.Site = "shop.example.com"
			a, inside := Outside(c.v, now)
			if a.Key != c.key || a.Who != c.who || inside != c.inside {
				t.Errorf("%q, %q, внутрь %v; жду %q, %q, %v\n%s", a.Key, a.Who, inside, c.key, c.who, c.inside, a.Text)
			}
		})
	}
}

// technical: чему не место в письме клиенту.
var technical = regexp.MustCompile(`php|nginx|mariadb|docker|shop-app|/var|/etc|\d+\.\d+\.\d+|SQLSTATE|error|UTC\D*$`)

var asked = time.Date(2026, 12, 26, 12, 0, 0, 0, time.UTC)

func ago(d time.Duration) time.Time { return asked.Add(-d) }

// prod: здоровый сервер, на котором у сайта минуту назад начались ошибки.
func prod() *srvinfo.Why {
	return &srvinfo.Why{Now: asked, Boot: ago(1000 * time.Hour), Addrs: []string{oldIP}, Web: srvinfo.Nginx, WebOn: true, WebUnit: "nginx", Port: "listen", PortBy: "nginx", Conf: "files", Block: "exact", Names: []string{"shop.example.com"},
		Root: "/var/www/shop/public", Units: map[string]string{"php8.2-fpm.service": "active", "mariadb.service": "active", "nginx.service": "active"},
		Disks: []srvinfo.WhyDisk{{Mount: "/", Free: 9 << 30, Inodes: 1e6}}, LogsOn: []string{"/"},
		Backends: []srvinfo.WhyBackend{{Addr: "unix:/run/php/php8.2-fpm.sock", Socket: "yes", State: "listen", Program: "php-fpm8.2", Unit: "php8.2-fpm.service"}},
		Logs: []srvinfo.WhyLog{{Path: "/var/log/nginx/shop.access.log", Lines: 900, Seen: 900, SeenFrom: ago(20 * time.Hour), SeenTil: ago(time.Second), SiteTil: ago(time.Second), Recent: 200, Gap: time.Minute, Own: 1, OwnLast: ago(time.Second), OwnHit: ago(time.Second), OwnCode: 502,
			Good: map[string]time.Time{srvinfo.Main: ago(62 * time.Second)}, Who: map[string]srvinfo.WhyWho{srvinfo.Main: {Bad: 7}},
			Outages: []srvinfo.WhyOutage{{Of: srvinfo.Main, From: ago(time.Minute), Last: ago(time.Second), Bad: 9, Before: ago(62 * time.Second), LastOK: ago(62 * time.Second)}}}}}
}

// mine: в журнале ошибок nginx есть строка от нашего же запроса.
func mine(w *srvinfo.Why, addr, text string) {
	w.Errors = append(w.Errors, srvinfo.WhyError{First: ago(time.Minute), Last: ago(time.Second), Count: 9, Mine: true, Addr: addr, Text: text})
}

// php: то же, но текст написало приложение.
func php(w *srvinfo.Why, text string) {
	mine(w, "unix:/run/php/php8.2-fpm.sock", "[error] "+text)
	w.Errors[len(w.Errors)-1].App = true
}

// up: адреса приложения и что на них, "адрес состояние".
func up(list ...string) (out []srvinfo.WhyBackend) {
	for _, l := range list {
		addr, state, _ := strings.Cut(l, " ")
		out = append(out, srvinfo.WhyBackend{Addr: addr, State: state})
	}
	return out
}

func happened(w *srvinfo.Why, unit, kind string, when time.Duration) {
	w.Units[unit+".service"] = "inactive"
	w.Events = append(w.Events, srvinfo.WhyEvent{At: ago(when), Kind: kind, Unit: unit + ".service"})
}

// silence: до сервера никто не доходит столько времени, и нашего запроса он не видел.
func silence(w *srvinfo.Why, d time.Duration) {
	w.Logs[0].Own, w.Logs[0].OwnHit, w.Logs[0].OwnLast, w.Logs[0].Outages, w.Logs[0].SeenTil, w.Logs[0].SiteTil = 0, time.Time{}, time.Time{}, nil, ago(d), ago(d)
}

// Сайт открылся, пока tim его проверял: "лежит" и "выключен" больше не говорим и клиенту не пишем.
func TestOpened(t *testing.T) {
	v := func(r *reach.Result) (Answer, *reach.Result) {
		r.Started = ago(3 * time.Second)
		a, inside := Outside(Views{Site: "shop.example.com", First: r, Public: public(report.OK, "ok", oldIP)}, asked)
		if !inside {
			t.Fatalf("на сервер не пошел: %+v", a)
		}
		return a, r
	}
	timeout := stopped(reach.TCP, context.DeadlineExceeded)
	a, r := v(timeout)
	if a := NoServer(a, r, "ssh молчит", true); a.Key == "dead" || a.Who != Part || a.Letter != "" {
		t.Errorf("сервер назван мертвым: %+v", a)
	}
	for name, quiet := range map[string]time.Duration{"другие заходят": time.Second, "тишина": 10 * time.Minute} {
		w := prod()
		silence(w, quiet)
		if a := Inside(a, r, *w, Visit{Alias: "prod", Took: 3 * time.Second}); a.Key != "flaky" || a.Sure != Unknown || a.Letter != "" {
			t.Errorf("%s: %+v", name, a)
		}
	}
	w := prod()
	mine(w, "127.0.0.1:3000", "[error] connect() failed (111: Connection refused) while connecting to upstream")
	a, r = v(code5(502))
	if a := Inside(a, r, *w, Visit{Alias: "prod", Took: 3 * time.Second}); a.Key != "silent" || a.Who != Part || a.Letter != "" {
		t.Errorf("причина первого отказа: %+v", a)
	}
}

func TestInside(t *testing.T) {
	const (
		sock  = "unix:/run/php/php8.2-fpm.sock"
		noApp = "[error] connect() failed (111: Connection refused) while connecting to upstream"
		noDB  = "[error] PHP Fatal error:  Uncaught PDOException: SQLSTATE[HY000] [2002] Connection refused in /var/www/shop/a.php:1"
	)
	hung, limiting := stopped(reach.HTTP, context.DeadlineExceeded), "[error] limiting requests, excess: 1.0 by zone \"one\""
	late, refusal := stopped(reach.TCP, context.DeadlineExceeded), stopped(reach.TCP, syscall.ECONNREFUSED)
	expired := stopped(reach.TLS, errors.New("x509"))
	expired.Leaf = &x509.Certificate{NotAfter: ago(48 * time.Hour), DNSNames: []string{"shop.example.com"}}
	box := func(state string, stopped time.Duration) srvinfo.WhyBox {
		return srvinfo.WhyBox{ID: "0123456789ab", Name: "shop-app", State: state, Finished: ago(stopped), Ports: []string{"3000"}}
	}
	for name, c := range map[string]struct {
		r         *reach.Result
		set       func(w *srvinfo.Why)
		key, sure string
		who       string
		say, not  string // что обязано быть в ответе и чего быть не должно
	}{
		"php остановлен": {code5(502), func(w *srvinfo.Why) {
			mine(w, sock, "[crit] connect() to "+sock+" failed (2: No such file or directory) while connecting to upstream")
			happened(w, "php8.2-fpm", srvinfo.Stopped, 61*time.Second)
		}, "down", Seen, Others, "systemctl start php8.2-fpm", ""},
		"php остановлен, журнал системы закрыт": {code5(502), func(w *srvinfo.Why) {
			mine(w, sock, "[crit] connect() to "+sock+" failed (2: No such file or directory) while connecting to upstream")
			w.Units["php8.2-fpm.service"] = "inactive"
		}, "down", Seen, Others, "Не запущен php8.2-fpm", " в "},
		"php остановило ядро": {code5(502), func(w *srvinfo.Why) {
			mine(w, sock, "[crit] connect() to "+sock+" failed (2: No such file or directory) while connecting to upstream")
			happened(w, "php8.2-fpm", srvinfo.OutOfMemory, 61*time.Second)
			w.Kills = []srvinfo.WhyKill{{At: ago(61 * time.Second), Text: "Killed process 7", Group: "/system.slice/php8.2-fpm.service", Limit: true}}
		}, "memory", Seen, Others, "превысил свой предел памяти", ""},
		"контейнер остановлен к началу сбоя": {code5(502), func(w *srvinfo.Why) {
			mine(w, "127.0.0.1:3000", noApp)
			w.Boxes = []srvinfo.WhyBox{box("exited", 61*time.Second)}
		}, "down", Seen, Others, "docker start shop-app", ""},
		"контейнер остановлен полгода назад": {code5(502), func(w *srvinfo.Why) {
			mine(w, "127.0.0.1:3000", noApp)
			w.Boxes = []srvinfo.WhyBox{box("exited", 4000*time.Hour)}
		}, "silent", Seen, Others, "остановился он не к началу сбоя", "docker start"},
		"контейнер падает по кругу": {code5(502), func(w *srvinfo.Why) {
			mine(w, "127.0.0.1:3000", noApp)
			w.Boxes = []srvinfo.WhyBox{box("exited", 4000*time.Hour), box("restarting", time.Second)}
		}, "crash", Seen, Others, "docker logs", "docker start"},
		"приложение на другом сервере": {code5(502), func(w *srvinfo.Why) {
			mine(w, "192.0.2.40:3000", noApp)
			w.Boxes = []srvinfo.WhyBox{box("exited", 61*time.Second)}
		}, "upstream", Seen, Others, "отсюда не видно", "docker start"},
		"база остановлена": {code5(500), func(w *srvinfo.Why) {
			mine(w, sock, noDB)
			happened(w, "mariadb", srvinfo.Stopped, 61*time.Second)
		}, "db", Seen, Others, "mariadb остановлен", ""},
		"лежит другая база": {code5(500), func(w *srvinfo.Why) {
			mine(w, sock, noDB)
			w.Units["redis-server.service"] = "failed"
		}, "db", Seen, Others, "", "redis"},
		"базу на этом сервере выключили давно": {code5(500), func(w *srvinfo.Why) {
			mine(w, sock, noDB)
			w.Units["mariadb.service"] = "inactive"
		}, "db", Seen, Others, "mariadb на этом сервере не запущен", "systemctl start"},
		"база была в контейнере": {code5(500), func(w *srvinfo.Why) {
			mine(w, sock, noDB)
			w.Units["mariadb.service"] = "failed"
			b := box("exited", 61*time.Second)
			b.Ports = []string{"3306"}
			w.Boxes = []srvinfo.WhyBox{b}
		}, "db", Seen, Others, "docker start shop-app", "start mariadb"},
		"сокет не от php": {code5(502), func(w *srvinfo.Why) {
			mine(w, "unix:/var/www/shop/tmp/puma.sock", "[crit] connect() to unix:/var/www/shop/tmp/puma.sock failed (2: No such file or directory) while connecting to upstream")
		}, "silent", Seen, Others, "puma.sock никто не отвечает", "php8.2-fpm"},
		"страница упала, а кэш просто выключен": {code5(500), func(w *srvinfo.Why) {
			php(w, "cache is off: RedisException: Connection refused")
			php(w, "PHP Fatal error:  Uncaught Error: Call to undefined function plugin_header() in /a.php:1")
		}, "code", Seen, Others, "plugin_header", ""},
		"страница упала, потому что нет базы": {code5(500), func(w *srvinfo.Why) {
			php(w, "PHP Warning:  mysqli_connect(): (HY000/2002): Connection refused in /a.php on line 2")
			php(w, "PHP Fatal error:  Uncaught Error: Call to a member function query() on false in /a.php:3")
		}, "db", Seen, Others, "", ""},
		"журнал сайта принадлежит root": {code5(500), func(w *srvinfo.Why) {
			php(w, "PHP Fatal error:  Uncaught UnexpectedValueException: The stream or file \"/l/laravel.log\" could not be opened in append mode: Failed to open stream: Permission denied")
		}, "files", Seen, Others, "нет прав", "Ошибка в коде"},
		"чужие данные в ошибке на наш запрос": {code5(500), func(w *srvinfo.Why) {
			php(w, "Array ( [email] => ivan@example.com )")
		}, "unknown", Unknown, Others, "--run errors", "ivan@"},
		"чужие данные в чужой ошибке": {code5(500), func(w *srvinfo.Why) {
			php(w, "Array ( [email] => ivan@example.com )")
			w.Errors[0].Mine = false
		}, "unknown", Unknown, Others, "сообщение приложения", "ivan@"},
		"место кончилось вместе с журналом": {code5(500), func(w *srvinfo.Why) {
			w.Disks, w.LogsOn = append(w.Disks, srvinfo.WhyDisk{Mount: "/var/www", Inodes: 100}), []string{"/var/www"}
			w.Logs[0].Own, w.Logs[0].OwnHit = 0, time.Time{}
		}, "space", Seen, Others, "/var/www", ""},
		"место кончилось у чужого запроса, а раздел свободен": {code5(502), func(w *srvinfo.Why) {
			w.Errors = []srvinfo.WhyError{{First: ago(time.Second), Last: ago(time.Second), Count: 1, Text: "[crit] pwrite() \"/tmp/1\" failed (28: No space left on device)"}}
		}, "unknown", Unknown, Others, "и другая ошибка", "Кончилось место"},
		"443 у caddy, а nginx остался от прежних времен": {code5(502), func(w *srvinfo.Why) {
			mine(w, "127.0.0.1:3000", "[error] upstream timed out (110: Connection timed out)")
			w.PortBy, w.Logs[0].OwnHit = "caddy", time.Time{}
		}, "unknown", Unknown, Nobody, "443 держит caddy", "upstream timed out"},
		"haproxy отдает запросы nginx": {code5(504), func(w *srvinfo.Why) {
			mine(w, "127.0.0.1:3000", "[error] upstream timed out (110: Connection timed out)")
			w.PortBy = "haproxy"
		}, "slow", Seen, Others, "upstream timed out", ""},
		"нет прав на файлы": {code5(403), func(w *srvinfo.Why) {
			mine(w, "", "[error] \"/var/www/shop/public/index.php\" is forbidden (13: Permission denied)")
		}, "perm", Seen, Others, "", ""},
		"приложение не успело": {code5(504), func(w *srvinfo.Why) {
			mine(w, sock, "[error] upstream timed out (110: Connection timed out)")
		}, "slow", Seen, Others, "", ""},
		"режим обслуживания": {code5(503), func(w *srvinfo.Why) {
			w.Closed = []srvinfo.WhyNote{{At: ago(time.Minute), Text: "/var/www/shop/storage/framework/down"}}
		}, "maintenance", Seen, Others, "framework/down", ""},
		"о режиме обслуживания забыли, а мешает предел": {code5(503), func(w *srvinfo.Why) {
			w.Closed = []srvinfo.WhyNote{{At: ago(70 * time.Hour), Text: "/var/www/shop/public/.maintenance"}}
			w.Logs[0].Outages, w.Logs[0].Who = nil, nil
			mine(w, "", limiting)
		}, "limited", Seen, Me, "с твоего адреса", "клиенту"},
		"предел мешает всем": {code5(503), func(w *srvinfo.Why) {
			mine(w, "", limiting)
			w.Errors = append(w.Errors, srvinfo.WhyError{First: ago(time.Minute), Last: ago(time.Second), Count: 59, Text: strings.Replace(limiting, "1.0", "0.8", 1)})
		}, "limited", Seen, Others, "", "и другая ошибка"},
		"закрыто только для моей сети": {code5(403), func(w *srvinfo.Why) {
			w.Logs[0].Outages, w.Logs[0].Good[srvinfo.Main] = nil, ago(time.Second)
			mine(w, "", "[error] access forbidden by rule")
		}, "rule-here", Seen, Part, "другие посетители эту страницу получали", "клиенту"},
		"закрыто правилом для всех": {code5(403), func(w *srvinfo.Why) {
			mine(w, "", "[error] access forbidden by rule")
		}, "rule", Seen, Others, "Сайт закрыт правилом", ""},
		"сервер ответил нам без ошибки": {code5(502), func(w *srvinfo.Why) {
			w.Logs[0].Outages, w.Logs[0].OwnHit, w.Logs[0].OwnCode = nil, time.Time{}, 200
		}, "unknown", Unknown, Nobody, "ответил tim без ошибки", "отдало приложение"},
		"давняя ошибка главной, другие страницы работали": {code5(502), func(w *srvinfo.Why) {
			mine(w, "127.0.0.1:3000", noApp)
			w.Logs[0].Good[srvinfo.Any] = ago(30 * time.Second)
			w.Logs[0].Outages = []srvinfo.WhyOutage{{Of: srvinfo.Main, From: ago(7 * time.Hour), Last: ago(7 * time.Hour), Bad: 1}}
		}, "silent", Seen, Nobody, "11:59:30", "\"outage\""},
		"давняя ошибка главной слиплась с сегодняшней": {code5(502), func(w *srvinfo.Why) {
			mine(w, "127.0.0.1:3000", noApp)
			w.Logs[0].Good[srvinfo.Any], w.Logs[0].Who[srvinfo.Any] = ago(62*time.Second), srvinfo.WhyWho{Bad: 3}
			w.Logs[0].Outages = []srvinfo.WhyOutage{{Of: srvinfo.Main, From: ago(7 * time.Hour), Last: ago(time.Second), Bad: 2},
				{Of: srvinfo.Any, From: ago(time.Minute), Last: ago(time.Second), Bad: 5, Before: ago(62 * time.Second)}}
		}, "silent", Seen, Others, "с 11:59:00", "04:59"},
		"приложение не ответило за балансировщиком": {hung, func(w *srvinfo.Why) {
			w.Port, w.PortBy = "silent", ""
		}, "slow", Seen, Others, "", "https на нем не настроен"},
		"наш запрос был к соседнему сайту": {hung, func(w *srvinfo.Why) {
			w.Shared, w.Logs[0].OwnHit, w.Logs[0].OwnCode = true, time.Time{}, 200
		}, "unknown", Unknown, Nobody, "", "Приложение приняло"},
		"443 у контейнера, nginx рядом чужой": {code5(502), func(w *srvinfo.Why) {
			w.PortBy, w.Names, w.Block = "docker-proxy", nil, ""
			silence(w, time.Second)
		}, "unknown", Unknown, Nobody, "443 держит docker", "нет такого сайта"},
		"сайт есть только на 80":        {code5(502), func(w *srvinfo.Why) { w.Block = "plain"; silence(w, time.Second) }, "unknown", Unknown, Nobody, "только без https", "ответил не"},
		"в журнале нет имени программы": {code5(500), func(w *srvinfo.Why) { silence(w, time.Second); w.Logs[0].Nameless = true }, "unknown", Unknown, Nobody, "", "ответил не"},
		"журнал ошибок закрыт": {code5(502), func(w *srvinfo.Why) {
			w.Unread = []srvinfo.WhyUnread{{What: srvinfo.WhyErrors + " /l/shop.err.log", Why: srvinfo.Denied}}
		}, "unknown", Unknown, Others, "нет прав", "своей ошибки на наш запрос не записал"},
		"только сосед по времени": {code5(500), func(w *srvinfo.Why) {
			w.Apt = []srvinfo.WhyApt{{From: ago(90 * time.Second), To: ago(82 * time.Second), Text: "Upgrade:php8.2-fpm "}}
		}, "near", Near, Others, "за 22 с до первой ошибки: apt обновил php8.2-fpm", ""},
		"сбой кончился час назад": {code5(500), func(w *srvinfo.Why) {
			w.Logs[0].Outages[0] = srvinfo.WhyOutage{Of: srvinfo.Main, From: ago(2 * time.Hour), Last: ago(time.Hour), Bad: 50, After: 100, LastOK: ago(time.Second)}
		}, "unknown", Unknown, Nobody, "отдало приложение или правило", "\"outage\""},
		"журнал запросов общий": {code5(502), func(w *srvinfo.Why) {
			mine(w, "127.0.0.1:3000", noApp)
			w.Shared = true
		}, "silent", Seen, Nobody, "журнал запросов общий", "\"outage\""},

		"nginx остановлен": {refusal, func(w *srvinfo.Why) {
			w.WebOn, w.Port, w.PortBy = false, "silent", ""
			happened(w, "nginx", srvinfo.Stopped, time.Minute)
		}, "web-down", Seen, All, "systemctl start nginx", ""},
		"nginx не принял настройку": {refusal, func(w *srvinfo.Why) {
			w.WebOn, w.Port, w.PortBy, w.Emerg = false, "silent", "", srvinfo.WhyNote{At: ago(time.Minute), Text: "cannot load certificate"}
			happened(w, "nginx", srvinfo.StartFailed, time.Minute)
		}, "web-conf", Seen, All, "cannot load certificate", "systemctl start"},
		"ошибка настройки была вчера": {refusal, func(w *srvinfo.Why) {
			w.WebOn, w.Port, w.PortBy, w.Emerg = false, "silent", "", srvinfo.WhyNote{At: ago(20 * time.Hour), Text: "bad directive"}
			happened(w, "nginx", srvinfo.StartFailed, 20*time.Hour)
			happened(w, "nginx", srvinfo.Started, 19*time.Hour)
			happened(w, "nginx", srvinfo.Stopped, time.Minute)
		}, "web-down", Seen, All, "остановлен", "bad directive"},
		"docker остановлен, а nginx давно выключен": {refusal, func(w *srvinfo.Why) {
			w.WebOn, w.Port, w.PortBy, w.Units["nginx.service"] = false, "silent", "", "inactive"
			happened(w, "docker", srvinfo.Stopped, time.Minute)
		}, "web-down", Seen, All, "systemctl start docker", "start nginx"},
		"443 никто не слушает, и ничего не известно": {refusal, func(w *srvinfo.Why) {
			w.WebOn, w.Port, w.PortBy, w.Units["nginx.service"] = false, "silent", "", "inactive"
		}, "web-down", Seen, All, "nginx не запущен", "systemctl start"},
		"https не настроен": {refusal, func(w *srvinfo.Why) {
			w.Port, w.PortBy, w.Block, w.Logs[0].Seen = "silent", "", "plain", 0
		}, "no-https", Seen, All, "", "systemctl start"},
		"443 держал кто-то неизвестный": {refusal, func(w *srvinfo.Why) {
			w.Port, w.PortBy = "silent", ""
			happened(w, "stunnel4", srvinfo.Failed, time.Minute)
		}, "no-443", Seen, All, "stunnel4 упал", "не настроен"},
		"днем выключили лишний docker, а https не было": {refusal, func(w *srvinfo.Why) {
			w.Port, w.PortBy, w.Block, w.Shared = "silent", "", "plain", true
			happened(w, "docker", srvinfo.Stopped, 5*time.Hour)
		}, "web-down", Near, All, "Возможная причина: docker остановлен", "клиенту"},
		"443 принимает кто-то перед сервером": {code5(502), func(w *srvinfo.Why) {
			w.Port, w.PortBy = "silent", ""
			mine(w, "127.0.0.1:3000", noApp)
		}, "silent", Seen, Others, "перед этим сервером", ""},

		"мой адрес запрещен":                                  {late, func(w *srvinfo.Why) { silence(w, time.Second); w.Bans = []string{"fail2ban"} }, "ban", Seen, Me, "--attacks", "клиенту"},
		"другим сервер отвечает":                              {late, func(w *srvinfo.Why) { silence(w, time.Second) }, "here-only", Seen, Me, "", "клиенту"},
		"людный сайт и тишина":                                {late, func(w *srvinfo.Why) { silence(w, 10*time.Minute) }, "blocked", Seen, Others, "тишина 10 мин", ""},
		"журнал пишется с задержкой, тишина ничего не значит": {late, func(w *srvinfo.Why) { silence(w, 10*time.Minute); w.SoftLog = true }, "unreached", Unknown, Nobody, "", "Последний чужой"},
		"тихий сайт и таймаут": {late, func(w *srvinfo.Why) {
			silence(w, 10*time.Minute)
			w.Logs[0].Recent, w.Logs[0].Gap = 5, 30*time.Minute
		}, "unreached", Unknown, Nobody, "", "клиенту"},

		"запрос не дошел до журнала": {code5(502), func(w *srvinfo.Why) { silence(w, time.Second) }, "moved", Unknown, Nobody, "", "клиенту"},
		"журнал пишется не сразу":    {code5(502), func(w *srvinfo.Why) { silence(w, time.Second); w.SoftLog = true }, "unknown", Unknown, Nobody, "", "ответил не"},
		"настройки закрыты": {code5(502), func(w *srvinfo.Why) {
			silence(w, time.Second)
			w.Conf, w.Names, w.Block = "part", nil, ""
		}, "unknown", Unknown, Nobody, "", "нет такого сайта"},
		"отвечает блок по умолчанию": {code5(502), func(w *srvinfo.Why) {
			w.Block = "default"
			mine(w, "127.0.0.1:3000", noApp)
		}, "silent", Seen, Others, "блок по умолчанию", "нет такого сайта"},

		"журналы закрыты, а сайт, может быть, уже не здесь": {code5(502), func(w *srvinfo.Why) {
			w.Addrs, w.Logs, w.Units["php8.2-fpm.service"] = []string{"192.0.2.99"}, nil, "inactive"
			w.Unread = []srvinfo.WhyUnread{{What: srvinfo.WhyErrors + " /l/e.log", Why: srvinfo.Denied}, {What: srvinfo.WhyRequests + " /l/a.log", Why: srvinfo.Denied}}
			w.Backends[0].State = "silent"
		}, "down", Near, Nobody, "дело может быть и не здесь", "остановилась программа"},
		"место кончилось, но лежит php": {code5(502), func(w *srvinfo.Why) {
			w.Disks[0].Free, w.Backends[0].State = 0, "silent"
			happened(w, "php8.2-fpm", srvinfo.Stopped, 61*time.Second)
		}, "down", Seen, Others, "Раздел / полон", "Кончилось место"},
		"docker остановлен, а приложение было в нем": {code5(502), func(w *srvinfo.Why) {
			mine(w, "127.0.0.1:3000", noApp)
			happened(w, "docker", srvinfo.Stopped, 61*time.Second)
		}, "silent", Seen, Others, "systemctl start docker", ""},
		"приложение только что поднялось": {code5(502), func(w *srvinfo.Why) {
			mine(w, "127.0.0.1:3000", noApp)
			w.Backends = up("127.0.0.1:3000 listen")
			w.Boxes = []srvinfo.WhyBox{box("running", time.Second)}
		}, "silent", Seen, Others, "сейчас там уже слушают", "порт не отвечает"},
		"базу пробовали поднять": {code5(500), func(w *srvinfo.Why) {
			mine(w, sock, noDB)
			happened(w, "mariadb", srvinfo.Failed, 50*time.Second)
			happened(w, "mariadb", srvinfo.Started, 40*time.Second)
			happened(w, "mariadb", srvinfo.Failed, 20*time.Second)
		}, "db", Seen, Others, "mariadb упал в 11:59:10", ""},
		"лежит очередь сообщений": {code5(500), func(w *srvinfo.Why) {
			php(w, "PHP Fatal error:  Uncaught MongoDB\\Driver\\Exception\\ConnectionTimeoutException: No suitable servers found in /a.php:1")
		}, "service", Seen, Others, "", "Ошибка в коде"},
		"маска съела причину": {code5(500), func(w *srvinfo.Why) {
			php(w, "PHP Fatal error:  Uncaught App\\Oops: token: *** in /a.php:1")
			w.Errors[0].Whole = "PHP Fatal error:  Uncaught App\\Oops: token: S3cret, connection refused in /a.php:1"
		}, "service", Seen, Others, "", "S3cret"},
		"исключение без известной причины": {code5(500), func(w *srvinfo.Why) {
			php(w, "PHP Fatal error:  Uncaught App\\Exception\\PriceException: no price in /a.php:1")
		}, "exception", Seen, Others, "Страница падает с ошибкой", "Ошибка в коде"},
		"ошибка прошлого запуска": {code5(500), func(w *srvinfo.Why) {
			mine(w, "127.0.0.1:3000", noApp)
			w.Errors[0].Last = ago(70 * time.Second)
		}, "unknown", Unknown, Others, "и другая ошибка", "никто не отвечает"},
		"у localhost два адреса, живой ответил 500": {code5(500), func(w *srvinfo.Why) {
			mine(w, "[::1]:3000", noApp)
			w.Backends = up("localhost:3000 listen", "[::1]:3000 silent")
		}, "unknown", Unknown, Others, "но ошибку оно не объясняет", "никто не отвечает"},
		"у localhost два адреса, живой оборвал ответ": {code5(502), func(w *srvinfo.Why) {
			mine(w, "[::1]:3000", noApp)
			mine(w, "127.0.0.1:3000", "[error] upstream prematurely closed connection while reading response header from upstream")
			w.Backends = up("localhost:3000 listen", "[::1]:3000 silent", "127.0.0.1:3000 listen")
		}, "broke", Seen, Others, "ошибку оно не объясняет", "никто не отвечает"},
		"лежит проверка входа": {code5(500), func(w *srvinfo.Why) {
			mine(w, "127.0.0.1:9000", noApp)
			mine(w, "", "[error] auth request unexpected status: 502 while sending to client")
		}, "silent", Seen, Others, "127.0.0.1:9000 никто не отвечает", ""},
		"адреса сбойные, а приложение слушает": {code5(502), func(w *srvinfo.Why) {
			mine(w, "app", "[error] no live upstreams while connecting to upstream")
			w.Pools, w.Backends = map[string][]string{"app": {"127.0.0.1:3000", "127.0.0.1:3001"}}, up("127.0.0.1:3000 listen", "127.0.0.1:3001 silent")
		}, "pool", Seen, Others, "сбойными", "никто не отвечает"},
		"адреса сбойные, и никто не слушает": {code5(502), func(w *srvinfo.Why) {
			mine(w, "app", "[error] no live upstreams while connecting to upstream")
			w.Pools, w.Backends = map[string][]string{"app": {"127.0.0.1:3000"}}, up("127.0.0.1:3000 silent")
		}, "silent", Seen, Others, "127.0.0.1:3000 никто не отвечает", ""},
		"полон только раздел журналов": {code5(502), func(w *srvinfo.Why) {
			mine(w, "", "[alert] write() to \"/var/log/nginx/shop.access.log\" failed (28: No space left on device) while logging request")
			mine(w, "127.0.0.1:3000", noApp)
			w.Disks, w.LogsOn = append(w.Disks, srvinfo.WhyDisk{Mount: "/var/log", Inodes: 100}), []string{"/var/log"}
		}, "silent", Seen, Others, "Раздел /var/log полон", "Кончилось место"},
		"к порту не пускает система": {code5(502), func(w *srvinfo.Why) {
			mine(w, "127.0.0.1:3000", "[crit] connect() to 127.0.0.1:3000 failed (13: Permission denied) while connecting to upstream")
		}, "socket", Seen, Others, "getsebool httpd_can_network_connect", "прав на сокет"},
		"сокета нет, а php работает": {code5(502), func(w *srvinfo.Why) {
			mine(w, "unix:/run/php/shop.sock", "[crit] connect() to unix:/run/php/shop.sock failed (2: No such file or directory) while connecting to upstream")
			w.Backends = []srvinfo.WhyBackend{{Addr: "unix:/run/php/shop.sock", Socket: "no", State: "silent"}}
		}, "silent", Seen, Others, "Сокета /run/php/shop.sock нет, хотя php8.2-fpm работает", "не принимает соединения"},
		"контейнер запускали во время сбоя": {code5(502), func(w *srvinfo.Why) {
			mine(w, "127.0.0.1:3000", noApp)
			b := box("exited", time.Second)
			b.Started = ago(6 * time.Second)
			w.Boxes, w.Errors[0].First, w.Logs[0].Outages[0].From = []srvinfo.WhyBox{b}, ago(30*time.Minute), ago(30*time.Minute)
		}, "down", Seen, Others, "Не запущен контейнер shop-app", "не к началу сбоя"},
		"остановленный контейнер по его адресу": {code5(502), func(w *srvinfo.Why) {
			mine(w, "172.17.0.2:3000", "[error] connect() failed (113: No route to host) while connecting to upstream")
			w.Boxes, w.Addrs = []srvinfo.WhyBox{box("exited", 61*time.Second)}, []string{oldIP, "172.17.0.1"}
			w.Boxes[0].Ports = nil
		}, "silent", Seen, Others, "контейнер shop-app остановился", "другим сервером"},
		"приложение молчит, а соседний адрес пуст": {hung, func(w *srvinfo.Why) {
			w.Backends = append(w.Backends, up("127.0.0.1:6001 silent")...)
		}, "slow", Seen, Others, "Приложение приняло", ""},
		"приложение на другой машине молчит": {hung, func(w *srvinfo.Why) {
			w.Backends = up("192.0.2.40:3000 unknown")
		}, "hang", Seen, Others, "Приложение на другом сервере", "Приложение приняло"},
		"закрыто для меня и для одного бота": {code5(403), func(w *srvinfo.Why) {
			mine(w, "", "[error] access forbidden by rule")
			w.Logs[0].Good[srvinfo.Main] = ago(time.Second)
			w.Logs[0].Outages[0] = srvinfo.WhyOutage{Of: srvinfo.Main, From: ago(40 * time.Second), Last: ago(40 * time.Second), Bad: 1, After: 30, LastOK: ago(time.Second)}
			w.Logs[0].Who[srvinfo.Main] = srvinfo.WhyWho{Bad: 1, Good: 20}
		}, "rule", Seen, Part, "другие посетители эту страницу получали", "клиенту"},
		"nginx остановлен за CDN": {code5(521), func(w *srvinfo.Why) {
			silence(w, 62*time.Second)
			w.WebOn, w.Port, w.PortBy = false, "silent", ""
			happened(w, "nginx", srvinfo.Stopped, time.Minute)
		}, "web-down", Near, Nobody, "systemctl start nginx", "ответил не он"},
		"остановлен haproxy перед nginx": {refusal, func(w *srvinfo.Why) {
			w.Port, w.PortBy = "silent", ""
			happened(w, "haproxy", srvinfo.Stopped, time.Minute)
		}, "web-down", Seen, All, "systemctl start haproxy", "не настроен"},
		"сайт ведет на другую машину": {late, func(w *srvinfo.Why) {
			silence(w, 10*time.Minute)
			w.Addrs = []string{"192.0.2.99", "10.0.0.5"}
		}, "not-here", Unknown, Nobody, "нет адреса 192.0.2.17", "клиенту"},
		"рукопожатие обрывается": {stopped(reach.TLS, syscall.ECONNRESET), func(w *srvinfo.Why) {
			silence(w, 10*time.Minute)
			w.Errors = []srvinfo.WhyError{{Last: ago(time.Second), Count: 9, Text: "[alert] 1024 worker_connections are not enough"}}
		}, "handshake", Unknown, Nobody, "worker_connections", "клиенту"},

		"просроченный сертификат показал другой сервер": {expired, func(w *srvinfo.Why) {
			w.Addrs, w.Certs = []string{"192.0.2.99"}, []srvinfo.WhyCert{{Path: "/etc/nginx/tls/shop.crt", Till: asked.AddDate(0, 1, 0)}}
		}, "cert-expired", Seen, All, "другая машина", "reload nginx"},
		"отстают часы этого компьютера": {expired, func(w *srvinfo.Why) { w.Now = ago(72 * time.Hour) }, "clock", Near, Me, "По часам сервера сертификат действует", "клиенту"},
		"новый сертификат не перечитан": {expired, func(w *srvinfo.Why) {
			w.Certs = []srvinfo.WhyCert{{Path: "/etc/nginx/tls/shop.crt", Till: asked.AddDate(0, 1, 0)}}
		}, "cert-reload", Seen, All, "reload nginx", ""},
		"сертификат показал haproxy": {expired, func(w *srvinfo.Why) {
			w.PortBy, w.Certs = "haproxy", []srvinfo.WhyCert{{Path: "/etc/letsencrypt/live/x/fullchain.pem", Till: asked.AddDate(9, 0, 0)}}
		}, "cert-expired", Seen, All, "443 держит haproxy", "reload nginx"},
	} {
		t.Run(name, func(t *testing.T) {
			w := prod()
			c.set(w)
			c.r.Started = ago(3 * time.Second)
			a, _ := Outside(Views{Site: "shop.example.com", First: c.r, Public: public(report.Bad, "", oldIP)}, asked)
			a = Inside(a, c.r, *w, Visit{Alias: "prod", Took: 3 * time.Second})
			raw, _ := json.Marshal(a.Page())
			all := string(raw)
			if a.Key != c.key || a.Sure != c.sure || a.Who != c.who || !strings.Contains(all, c.say) || c.not != "" && strings.Contains(all, c.not) {
				t.Errorf("%q, %q, %q; жду %q, %q, %q, с \"%s\" и без \"%s\"\n%s", a.Key, a.Sure, a.Who, c.key, c.sure, c.who, c.say, c.not, all)
			}
			if letter := strings.ReplaceAll(a.Letter, "shop.example.com", ""); technical.MatchString(letter) || strings.Contains(strings.ReplaceAll(all, a.Letter, ""), "из-за ") {
				t.Errorf("техническое в письме или догадка в ответе: %s", all)
			}
		})
	}
}
