package why

import (
	"context"
	"encoding/json"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/TimurTurdyev/tim/internal/reach"
	"github.com/TimurTurdyev/tim/internal/srvinfo"
	"github.com/TimurTurdyev/tim/report"
)

// Коды у Apache свои: мертвое приложение - 503, а не 502, и о многом он пишет без сайта и страницы или не пишет вовсе.
func TestApache(t *testing.T) {
	const (
		sock  = "unix:/run/php/php8.2-fpm.sock"
		noFPM = "[proxy:error] (2)No such file or directory: AH02454: FCGI: attempt to connect to Unix domain socket /run/php/php8.2-fpm.sock (localhost:8000) failed"
		noApp = "[proxy:error] (111)Connection refused: AH00957: http: attempt to connect to 127.0.0.1:3000 (127.0.0.1:3000) failed"
		deny  = "[authz_core:error] AH01630: client denied by server configuration: /var/www/shop/public/"
		nope  = "[error] PHP Fatal error:  Uncaught Error: Call to undefined function nope() in /var/www/shop/public/a.php:1"
		noDB  = "[error] PHP Warning:  mysqli_connect(): (HY000/2002): Connection refused in /var/www/shop/public/a.php on line 1"
		none  = "[autoindex:error] AH01276: Cannot serve directory /var/www/shop/public/: No matching DirectoryIndex (index.html,index.htm) found, and server-generated directory index forbidden by Options directive"
		waf   = `[security2:error] ModSecurity: Access denied with code 403 (phase 2) [id "1001"]`
	)
	late, refusal, hung := stopped(reach.TLS, context.DeadlineExceeded), stopped(reach.TCP, syscall.ECONNREFUSED), stopped(reach.HTTP, context.DeadlineExceeded)
	// page: что PHP записал на наш же запрос. late - это была уже страница ошибки.
	page := func(w *srvinfo.Why, text string, late bool) {
		mine(w, "", text)
		e := &w.Errors[len(w.Errors)-1]
		e.App, e.Late = true, late
	}
	fell := func(w *srvinfo.Why, why string) {
		silence(w, time.Minute)
		w.WebOn, w.Port, w.PortBy = false, "silent", ""
		happened(w, "apache2", srvinfo.StartFailed, time.Minute)
		w.Emerg = srvinfo.WhyNote{At: ago(time.Minute), Text: why}
	}
	for name, c := range map[string]struct {
		r         *reach.Result
		set       func(w *srvinfo.Why)
		key, sure string
		say, not  string
	}{
		"FPM остановлен": {code5(503), func(w *srvinfo.Why) {
			mine(w, sock, noFPM)
			happened(w, "php8.2-fpm", srvinfo.Stopped, 61*time.Second)
		}, "down", Seen, "systemctl start php8.2-fpm", ""},
		"сокет без прав": {code5(503), func(w *srvinfo.Why) {
			mine(w, sock, strings.Replace(noFPM, "(2)No such file or directory", "(13)Permission denied", 1))
		}, "socket", Seen, "Apache не пускают", ""},
		"приложение не успело": {code5(504), func(w *srvinfo.Why) {
			mine(w, "127.0.0.1:3000", "[proxy_http:error] (70007)The timeout specified has expired: AH01102: error reading status line from remote server 127.0.0.1:3000")
		}, "slow", Seen, "не успевает ответить", ""},
		"приложение оборвало": {code5(502), func(w *srvinfo.Why) {
			mine(w, "127.0.0.1:3000", "[proxy_http:error] (104)Connection reset by peer: AH01102: error reading status line from remote server 127.0.0.1:3000")
		}, "broke", Seen, "Приложение оборвало ответ", ""},
		"имени нет в DNS": {code5(500), func(w *srvinfo.Why) {
			mine(w, "", "[proxy:error] (EAI 2)Name or service not known: AH00898: DNS lookup failure for: nohost.example.net")
		}, "lookup", Seen, "нет в DNS", ""},
		"один адрес балансировщика мертв, ответил другой": {code5(503), func(w *srvinfo.Why) {
			w.Backends = up("127.0.0.1:3000 silent", "127.0.0.1:3001 listen")
			w.Pools = map[string][]string{"app": {"127.0.0.1:3000", "127.0.0.1:3001"}}
			mine(w, "127.0.0.1:3000", noApp)
		}, "unknown", Unknown, "ошибку оно не объясняет", ""},
		"сломан .htaccess": {code5(500), func(w *srvinfo.Why) {
			mine(w, "", "[core:alert] /var/www/shop/public/.htaccess: Invalid command 'RewriteEngin', perhaps misspelled or defined by a module not included in the server configuration")
		}, "htaccess", Seen, "RewriteEngin", ""},
		"отказ правилом, а ответ - 500": {code5(500), func(w *srvinfo.Why) { mine(w, "", deny) }, "unknown", Unknown, "ошибку оно не объясняет", "закрыт"},
		"папки сайта нет": {code5(403), func(w *srvinfo.Why) {
			mine(w, "", "[authz_core:error] AH01630: client denied by server configuration: /var/www/shop")
			w.Root, w.Lost.Root = "/var/www/shop/public", srvinfo.WhyPath{State: srvinfo.PathNone, Path: "/var/www/shop/public", Part: "/var/www/shop"}
		}, "noroot", Seen, "Папки сайта на сервере нет: /var/www/shop/public", "правилом"},
		"папки нет, но закрыт адрес приложения": {code5(403), func(w *srvinfo.Why) {
			mine(w, "", "[authz_core:error] AH01630: client denied by server configuration: proxy:http://127.0.0.1:3000/")
			w.Root, w.Lost.Root = "/var/www/shop/public", srvinfo.WhyPath{State: srvinfo.PathNone, Path: "/var/www/shop/public", Part: "/var/www/shop"}
		}, "rule", Seen, "закрыт правилом", "Папки сайта"},
		"адрес балансировщика мертв, ответил дальний": {code5(500), func(w *srvinfo.Why) {
			w.Backends = up("127.0.0.1:3000 silent", "198.51.100.4:3000 ")
			w.Pools = map[string][]string{"app": {"127.0.0.1:3000", "198.51.100.4:3000"}}
			mine(w, "127.0.0.1:3000", noApp)
		}, "unknown", Unknown, "ошибку оно не объясняет", "не достучался"},
		"мертвы оба адреса балансировщика": {code5(503), func(w *srvinfo.Why) {
			w.Backends = up("127.0.0.1:3000 silent", "198.51.100.4:3000 ")
			w.Pools = map[string][]string{"app": {"127.0.0.1:3000", "198.51.100.4:3000"}}
			mine(w, "127.0.0.1:3000", noApp)
			mine(w, "198.51.100.4:3000", strings.ReplaceAll(noApp, "127.0.0.1", "198.51.100.4"))
		}, "silent", Seen, "127.0.0.1:3000 никто не отвечает", ""},
		"база недоступна, но страница висит из-за другого": {hung, func(w *srvinfo.Why) {
			w.Backends = nil
			page(w, noDB, false)
		}, "hang", Seen, "ошибку оно не объясняет", "не может подключиться к базе"},
		"PHP остановлен, а страница ошибки жалуется на базу": {code5(503), func(w *srvinfo.Why) {
			mine(w, sock, noFPM)
			page(w, noDB, true)
			happened(w, "php8.2-fpm", srvinfo.Stopped, 61*time.Second)
		}, "down", Seen, "записал еще", "базе"},
		"PHP остановлен, а страница ошибки упала сама": {code5(500), func(w *srvinfo.Why) {
			mine(w, sock, noFPM)
			page(w, nope, true)
			happened(w, "php8.2-fpm", srvinfo.Stopped, 61*time.Second)
		}, "down", Seen, "записал еще", "в коде"},
		"упала то ли страница, то ли страница ошибки": {code5(500), func(w *srvinfo.Why) {
			page(w, nope, true)
			w.Errors[0].Mine, w.Errors[0].Near = false, true
		}, "code", Near, "журнал ошибок Apache", "журнал PHP"},
		"главная на месте, но ее не ищут": {code5(403), func(w *srvinfo.Why) {
			mine(w, "", none)
			w.Entries, w.Index = 7, []string{"index.php"}
		}, "index-off", Seen, "Главная страница index.php на месте", "нет главной"},
		"файлы есть, главной нет": {code5(403), func(w *srvinfo.Why) {
			mine(w, "", none)
			w.Entries = 7
		}, "index-lost", Seen, "Apache искал index.html, index.htm", "вернуть файлы"},
		"папка сайта пуста": {code5(403), func(w *srvinfo.Why) { mine(w, "", none) }, "noindex", Seen, "вернуть файлы сайта", ""},
		"ModSecurity":       {code5(403), func(w *srvinfo.Why) { mine(w, "", waf) }, "waf", Seen, "ModSecurity", ""},
		"ModSecurity остановила только меня": {code5(403), func(w *srvinfo.Why) {
			mine(w, "", waf)
			w.Logs[0].Outages = nil
		}, "waf-here", Seen, "не видно", ""},
		"порт занят другим": {refusal, func(w *srvinfo.Why) {
			fell(w, "(98)Address already in use: AH00072: make_sock: could not bind to address 0.0.0.0:443")
			w.Port, w.PortBy = "listen", "python3"
		}, "port-taken", Seen, "порт 443 занят, его держит python3", "настройку"},
		"ошибка в настройках": {refusal, func(w *srvinfo.Why) {
			fell(w, "AH00526: Syntax error on line 1 of /etc/apache2/conf-enabled/zz.conf: Invalid command 'x'")
		}, "web-conf", Seen, "не принимает свою настройку", ""},
		"не запустился не из-за настроек": {refusal, func(w *srvinfo.Why) {
			fell(w, "(28)No space left on device: AH00023: Couldn't create the ssl-cache mutex")
		}, "web-down", Seen, "No space left", "настройку"},
		"все процессы заняты": {late, func(w *srvinfo.Why) {
			silence(w, time.Minute)
			w.Queue, w.Room = 68, 511
			w.Errors = []srvinfo.WhyError{{Last: ago(time.Hour), Count: 1, Text: "[mpm_event:error] AH00484: server reached MaxRequestWorkers setting, consider raising the MaxRequestWorkers setting"}}
		}, "limit", Seen, "не принял: 68", ""},
		"очередь к приложению полна": {code5(503), func(w *srvinfo.Why) { w.Backends[0].Full = true }, "busy", Seen, "очередь полна", ""},
		"запрос висит, приложение молчит": {hung, func(w *srvinfo.Why) {
			w.Logs[0].Own, w.Logs[0].OwnHit, w.Logs[0].OwnLast, w.Logs[0].Outages = 0, time.Time{}, time.Time{}, nil
			w.Backends[0].Waits = 7
		}, "slow", Near, "сейчас ждут ответа", ""},
		"падение только в журнале PHP": {code5(500), func(w *srvinfo.Why) {
			php(w, "PHP Fatal error:  Uncaught Error: Call to undefined function nope() in /var/www/shop/public/a.php:1")
			w.Errors[0].Mine, w.Errors[0].Near = false, true
		}, "code", Near, "журнал PHP", ""},
		"в журнале PHP сначала база, потом падение": {code5(500), func(w *srvinfo.Why) {
			php(w, "PHP Fatal error:  Uncaught TypeError: mysqli_query(): Argument #1 ($mysql) must be of type mysqli, bool given in /var/www/shop/public/a.php:1")
			php(w, "PHP Warning:  mysqli_connect(): (HY000/2002): Connection refused in /var/www/shop/public/a.php on line 1")
			for i := range w.Errors {
				w.Errors[i].Mine, w.Errors[i].Near = false, true
			}
			happened(w, "mariadb", srvinfo.Stopped, 61*time.Second)
		}, "db", Near, "mariadb остановлен", ""},
		"давнее падение в журнале PHP": {code5(500), func(w *srvinfo.Why) {
			php(w, "PHP Fatal error:  Uncaught Error: Call to undefined function nope() in /var/www/shop/public/a.php:1")
			w.Errors[0].Mine, w.Errors[0].Near, w.Errors[0].Last = false, true, ago(10*time.Minute)
		}, "unknown", Unknown, "", "журнал PHP"},
	} {
		t.Run(name, func(t *testing.T) {
			w := prod()
			w.Web, w.WebUnit, w.PortBy = srvinfo.Apache, "apache2", "apache2"
			w.Units["apache2.service"] = "active"
			c.set(w)
			c.r.Started = ago(3 * time.Second)
			a, _ := Outside(Views{Site: "shop.example.com", First: c.r, Public: public(report.Bad, "", oldIP)}, asked)
			a = Inside(a, c.r, *w, Visit{Alias: "prod", Took: 3 * time.Second})
			raw, _ := json.Marshal(a.Page())
			all := string(raw)
			if a.Key != c.key || a.Sure != c.sure || !strings.Contains(all, c.say) || c.not != "" && strings.Contains(all, c.not) || strings.Contains(all, "nginx") || strings.Contains(all, "{web}") {
				t.Errorf("%q, %q; жду %q, %q, с \"%s\" и без \"%s\"\n%s", a.Key, a.Sure, c.key, c.sure, c.say, c.not, all)
			}
			if letter := strings.ReplaceAll(a.Letter, "shop.example.com", ""); technical.MatchString(letter) || strings.Contains(letter, "Apache") {
				t.Errorf("техническое в письме: %s", letter)
			}
		})
	}
}
