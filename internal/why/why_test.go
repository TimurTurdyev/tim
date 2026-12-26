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
		"обрыв через VPN не повторился":      {Views{First: timeout, Direct: opened(), Again: opened(), Public: public(report.Bad, "late", oldIP)}, "", Nobody, true},
		"старый адрес в hosts":               {Views{First: timeout, Public: public(report.OK, "ok", newIP)}, "old-addr", Me, false},
		"имени нет нигде":                    {Views{First: stopped(reach.DNS, errors.New("no such host")), Public: public(report.Bad, "missing", "")}, "dns", All, false},
		"имени нет только здесь":             {Views{First: stopped(reach.DNS, errors.New("no such host")), Public: public(report.OK, "ok", newIP)}, "dns-here", Me, false},
		"DNS молчит везде":                   {Views{First: stopped(reach.DNS, context.DeadlineExceeded), Public: public(report.Warn, "unknown", "")}, "no-net", Nobody, false},
		"нет сети":                           {Views{First: stopped(reach.TCP, syscall.ENETUNREACH), Public: public(report.Skip, "unknown", "")}, "no-net", Nobody, false},
		"просрочен":                          {Views{First: expired, Public: public(report.Bad, "cert-expired", oldIP)}, "cert-expired", All, true},
		"подмена сертификата":                {Views{First: foreign, Direct: opened(), Public: public(report.OK, "ok", oldIP)}, "cert-here", Me, false},
		"просрочен, а мимо VPN тишина":       {Views{First: expired, Direct: stopped(reach.TCP, context.DeadlineExceeded), Public: public(report.Bad, "cert-expired", oldIP)}, "cert-expired", All, true},
		"круг перенаправлений":               {Views{First: turned(false), Loop: true}, "loop", Nobody, false},
		"круг с cookie":                      {Views{First: turned(true), Loop: true}, "redirect", Nobody, false},
		"404":                                {Views{First: code5(404), Public: public(report.Warn, "error", oldIP)}, "other-code", Nobody, false},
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
	return &srvinfo.Why{Now: asked, Boot: ago(1000 * time.Hour), Nginx: true, Port: "listen", PortBy: "nginx", Conf: "files", Block: "exact", Names: []string{"shop.example.com"},
		Root: "/var/www/shop/public", Units: map[string]string{"php8.2-fpm.service": "active", "mariadb.service": "active", "nginx.service": "active"},
		Disks: []srvinfo.WhyDisk{{Mount: "/", Free: 9 << 30, Inodes: 1e6}}, LogsOn: []string{"/"},
		Logs: []srvinfo.WhyLog{{Path: "/var/log/nginx/shop.access.log", Lines: 900, Seen: 900, SeenFrom: ago(20 * time.Hour), SeenTil: ago(time.Second), Recent: 200, Gap: time.Minute, Own: 1, OwnLast: ago(time.Second),
			Good: map[string]time.Time{srvinfo.Main: ago(62 * time.Second)}, Who: map[string]srvinfo.WhyWho{srvinfo.Main: {Bad: 7}},
			Outages: []srvinfo.WhyOutage{{Of: srvinfo.Main, From: ago(time.Minute), Last: ago(time.Second), Bad: 9, Before: ago(62 * time.Second), LastOK: ago(62 * time.Second)}}}}}
}

// mine: в журнале ошибок nginx есть строка от нашего же запроса.
func mine(w *srvinfo.Why, addr, text string) {
	w.Errors = append(w.Errors, srvinfo.WhyError{First: ago(time.Minute), Last: ago(time.Second), Count: 9, Mine: true, Addr: addr, Text: text})
}

func happened(w *srvinfo.Why, unit, kind string, when time.Duration) {
	w.Units[unit+".service"] = "inactive"
	w.Events = append(w.Events, srvinfo.WhyEvent{At: ago(when), Kind: kind, Unit: unit + ".service"})
}

// silence: до сервера никто не доходит столько времени, и нашего запроса он не видел.
func silence(w *srvinfo.Why, d time.Duration) {
	w.Logs[0].Own, w.Logs[0].Outages, w.Logs[0].SeenTil = 0, nil, ago(d)
}

func TestInside(t *testing.T) {
	const (
		sock  = "unix:/run/php/php8.2-fpm.sock"
		noApp = "[error] connect() failed (111: Connection refused) while connecting to upstream"
		noDB  = "[error] PHP Fatal error:  Uncaught PDOException: SQLSTATE[HY000] [2002] Connection refused in /var/www/shop/a.php:1"
	)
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
		"место кончилось вместе с журналом": {code5(500), func(w *srvinfo.Why) {
			w.Disks, w.LogsOn = append(w.Disks, srvinfo.WhyDisk{Mount: "/var/www", Inodes: 100}), []string{"/var/www"}
			w.Logs[0].Own = 0
		}, "space", Seen, Others, "/var/www", ""},
		"нет прав на файлы": {code5(403), func(w *srvinfo.Why) {
			mine(w, "", "[error] \"/var/www/shop/public/index.php\" is forbidden (13: Permission denied)")
		}, "perm", Seen, Others, "", ""},
		"приложение не успело": {code5(504), func(w *srvinfo.Why) {
			mine(w, sock, "[error] upstream timed out (110: Connection timed out)")
		}, "slow", Seen, Others, "", ""},
		"режим обслуживания": {code5(503), func(w *srvinfo.Why) {
			w.Closed = []srvinfo.WhyNote{{At: ago(time.Minute), Text: "/var/www/shop/storage/framework/down"}}
		}, "maintenance", Seen, Others, "framework/down", ""},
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
			w.Nginx, w.Port, w.PortBy = false, "silent", ""
			happened(w, "nginx", srvinfo.Stopped, time.Minute)
		}, "web-down", Seen, All, "systemctl start nginx", ""},
		"nginx не принял настройку": {refusal, func(w *srvinfo.Why) {
			w.Nginx, w.Port, w.PortBy, w.Emerg = false, "silent", "", srvinfo.WhyNote{At: ago(time.Minute), Text: "cannot load certificate"}
			happened(w, "nginx", srvinfo.StartFailed, time.Minute)
		}, "web-conf", Seen, All, "cannot load certificate", "systemctl start"},
		"ошибка настройки была вчера": {refusal, func(w *srvinfo.Why) {
			w.Nginx, w.Port, w.PortBy, w.Emerg = false, "silent", "", srvinfo.WhyNote{At: ago(20 * time.Hour), Text: "bad directive"}
			happened(w, "nginx", srvinfo.StartFailed, 20*time.Hour)
			happened(w, "nginx", srvinfo.Started, 19*time.Hour)
			happened(w, "nginx", srvinfo.Stopped, time.Minute)
		}, "web-down", Seen, All, "остановлен", "bad directive"},
		"https не настроен": {refusal, func(w *srvinfo.Why) { w.Port, w.PortBy = "silent", "" }, "no-https", Seen, All, "", "systemctl start"},
		"443 принимает кто-то перед сервером": {code5(502), func(w *srvinfo.Why) {
			w.Port, w.PortBy = "silent", ""
			mine(w, "127.0.0.1:3000", noApp)
		}, "silent", Seen, Others, "перед этим сервером", ""},

		"мой адрес запрещен":     {late, func(w *srvinfo.Why) { silence(w, time.Second); w.Bans = []string{"fail2ban"} }, "ban", Seen, Me, "--attacks", "клиенту"},
		"другим сервер отвечает": {late, func(w *srvinfo.Why) { silence(w, time.Second) }, "here-only", Seen, Me, "", "клиенту"},
		"людный сайт и тишина":   {late, func(w *srvinfo.Why) { silence(w, 10*time.Minute) }, "blocked", Seen, Others, "тишина 10 мин", ""},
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

		"новый сертификат не перечитан": {expired, func(w *srvinfo.Why) {
			w.Certs = []srvinfo.WhyCert{{Path: "/etc/nginx/tls/shop.crt", Till: asked.AddDate(0, 1, 0)}}
		}, "cert-reload", Seen, All, "reload nginx", ""},
	} {
		t.Run(name, func(t *testing.T) {
			w := prod()
			c.set(w)
			c.r.Started = ago(3 * time.Second)
			a, _ := Outside(Views{Site: "shop.example.com", First: c.r}, asked)
			a = Inside(a, c.r, *w, "prod")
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
