package srvinfo

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/TimurTurdyev/tim/internal/runner"
)

const whyAnswer = `@@clock
1798238642|+0500|1797952829
@@load
0.70|2|8000000|4000000|0|0
@@web
nginx|yes
ip|192.0.2.17 10.0.0.5 
443|listen|nginx
@@conf
conf|files
block exact
name shop.example.com
access_log /var/log/nginx/shop.access.log
root /var/www/shop/public
cert /etc/nginx/tls/shop.crt 1799966280
@@disk
k|/|55346632|36
i|/|0|0
k|/var/www|0|100
i|/var/www|0|100
logs|/
@@log
log|/var/log/nginx/shop.access.log|607|0
seen|604|1798238637|1798238712|580|7
own|3|1798238713|502
good|r|1798238640
o|r|1798238642|1798238712|140|2|1798238640|0|1798238640|502:140 
who|r|4|1|0
@@errors
src|/var/log/nginx/shop.error.log|ok
e|1798238642|1798238713|143|1|[crit] connect() to unix:/run/php/php8.2-fpm.sock failed (2: No such file or directory) while connecting to upstream -> fastcgi://unix:/run/php/php8.2-fpm.sock:
e|1798238637|1798238712|151|0|[error] connect() failed while connecting to upstream -> http://127.0.0.1:6001/ws
cut|1798238700
@@up
g|app|127.0.0.1:3000 192.0.2.40
l|unix:/run/php/php8.2-fpm.sock|no|silent||
@@units
s|php8.2-fpm.service|inactive|dead
u|1798238642|stop|php8.2-fpm.service|
src|журнал системы|timeout
@@apt
@@site
@@docker
@@end
`

func TestParseWhy(t *testing.T) {
	w := ParseWhy(whyAnswer)
	if len(w.Logs) != 1 || len(w.Logs[0].Outages) != 1 || len(w.Errors) != 2 || len(w.Backends) != 1 || len(w.Events) != 1 {
		t.Fatalf("прочитано не все: %+v", w)
	}
	o := w.Logs[0].Outages[0]
	if o.Of != Main || o.Bad != 140 || o.Inside != 2 || o.From.Unix() != 1798238642 || o.Before.Unix() != 1798238640 || w.Logs[0].Who[Main] != (WhyWho{4, 1, false}) {
		t.Errorf("сбой: %+v, посетители %+v", o, w.Logs[0].Who)
	}
	if e := w.Errors[0]; !e.Mine || e.Addr != "unix:/run/php/php8.2-fpm.sock" || w.Errors[1].Addr != "127.0.0.1:6001" {
		t.Errorf("адреса приложений: %+v", w.Errors)
	}
	if l := w.Logs[0]; l.Recent != 580 || l.Gap != 7*time.Second || l.Good[Main].Unix() != 1798238640 || w.Block != "exact" || w.CutAt.Unix() != 1798238700 {
		t.Errorf("журнал и блок: %+v, %s, %v", l, w.Block, w.CutAt)
	}
	if got := strings.Join(w.Pools["app"], " "); got != "127.0.0.1:3000 192.0.2.40:80" || len(w.Addrs) != 2 {
		t.Errorf("upstream: %q, свои адреса %v", got, w.Addrs)
	}
	if w.Disks[0].Full() || !w.Disks[1].Full() || w.Disks[0].Inodes >= 0 {
		t.Errorf("диски: %+v", w.Disks)
	}
	if len(w.Unread) != 1 || w.Unread[0] != (WhyUnread{"журнал системы", TimedOut}) {
		t.Errorf("не прочитано: %+v", w.Unread)
	}
}

// Связь оборвалась на журнале ошибок: он и все после него названы непрочитанными, прочитанное остается.
func TestParseWhyCut(t *testing.T) {
	cut, _, _ := strings.Cut(whyAnswer, "e|1798238637")
	w := ParseWhy(cut)
	got := map[string]bool{}
	for _, u := range w.Unread {
		got[u.What] = true
	}
	if !got[WhyErrors] || !got["docker"] || !got["журнал системы"] || got["журнал запросов"] || got["настройки nginx"] {
		t.Errorf("не прочитано: %v", w.Unread)
	}
	if len(w.Logs) != 1 || len(w.Names) != 1 {
		t.Errorf("прочитанное потеряно: %+v", w)
	}
}

func TestRedact(t *testing.T) {
	for in, want := range map[string]string{
		"PHP Fatal error: Uncaught PDOException: denied in /a.php:3 Stack trace: #0 /a.php(3): PDO->__construct('mysql:', 'u', 'S3cretPass')": "PHP Fatal error: Uncaught PDOException: denied in /a.php:3",
		"mysqli_connect('db', 'u', 'S3cretPass') failed":              "mysqli_connect(...) failed",
		"Uncaught Error in /a.php:1 #0 /a.php(3): f('S3cretPass":      "Uncaught Error in /a.php:1",
		"a.php(12): fetch('redis://user:S3cretPass@10.0.0.5:6379/0')": "a.php(12): fetch(...)",
		"cURL error 7 for https://api.example.com/v1?key=S3cretPass":  "cURL error 7 for https://api.example.com",
		"dsn mysql://root:S3cretPa":                                   "dsn mysql://root",
		"bad config password=S3cretPass in /a.php":                    "bad config password=*** in /a.php",
	} {
		if got := Redact(in); got != want {
			t.Errorf("%q, жду %q", got, want)
		}
	}
}

const whyNow = 1798240000 // 2026-12-25 23:06:40 UTC

var whyZone = time.FixedZone("", 5*3600)

// digest выполняет начало скрипта, где только объявлены функции, и подает журнал на вход одной из них.
func digest(t *testing.T, call, log string) string {
	t.Helper()
	defs, _, ok := strings.Cut(whyScript, "\necho @@clock")
	if !ok {
		t.Fatal("в скрипте нет начала")
	}
	out, err := runner.OutputStdin(log, "sh", "-c", fmt.Sprintf("SITE=shop.example.com PAGE=/ SINCE=86400 CODE=502 NET=0\n%s\nNOW=%d; FROM=$((NOW-86400)); OFF=+0500; ME=192.0.2.9; HU=shop.example.com; IPS=192.0.2.17; SELF=198.51.100.7; %s", defs, whyNow, call))
	if err != nil {
		t.Fatal(err)
	}
	return out
}

// hits: строки журнала запросов; codes - "секунд назад:код:сколько подряд, раз в секунду".
func hits(codes ...string) string {
	var b strings.Builder
	for _, c := range codes {
		var ago, code, n int
		_, _ = fmt.Sscanf(c, "%d:%d:%d", &ago, &code, &n)
		for i := range n {
			fmt.Fprintf(&b, "192.0.2.%d - - [%s] \"GET /?q=%d HTTP/2.0\" %d 5 \"-\" \"Mozilla/5.0 %d\"\n", 20+i%3, stampAgo(ago-i), i, code, i%3)
		}
	}
	return b.String()
}

func TestWhyOutages(t *testing.T) {
	for name, c := range map[string]struct {
		log               string
		began, before     int // секунд назад
		bad, good, inside int
	}{
		"лег сразу": {hits("100:200:90", "10:502:10"), 10, 11, 10, 0, 0},
		"одна ошибка, работал, потом лег": {hits("100:200:40", "60:502:1", "59:200:40", "19:500:15"), 19, 20, 15, 0, 0},
		"каждый третий, ответы идут":      {hits("30:200:2", "28:502:1", "27:200:2", "25:502:1", "24:200:2", "22:502:1"), 28, 29, 3, 0, 4},
		"прошлый сбой давно кончился":     {hits("900:502:30", "870:200:60", "20:502:20"), 20, 811, 20, 0, 0},
		"уже отвечает":                    {hits("60:502:10", "50:200:8"), 60, 0, 10, 8, 0},
		"лежит с самого начала журнала":   {hits("40:502:40"), 40, 0, 40, 0, 0},
		"девять из десяти, хорошие редки": {hits("60:502:9", "51:200:1", "50:502:9", "41:200:1", "40:502:9"), 60, 0, 27, 0, 2},
	} {
		t.Run(name, func(t *testing.T) {
			w := ParseWhy(digest(t, "echo; echo @@log; outages /var/log/nginx/access.log", c.log) + "\n@@end\n")
			if len(w.Logs) != 1 || len(w.Logs[0].Outages) == 0 {
				t.Fatalf("сбоя нет: %+v", w.Logs)
			}
			var o WhyOutage
			for _, x := range w.Logs[0].Outages {
				if x.Of == Main {
					o = x
				}
			}
			before := 0
			if !o.Before.IsZero() {
				before = whyNow - int(o.Before.Unix())
			}
			if began := whyNow - int(o.From.Unix()); began != c.began || before != c.before || o.Bad != c.bad || o.After != c.good || o.Inside != c.inside {
				t.Errorf("начался %d с назад, до него ответ %d с назад, ошибок %d, потом хороших %d, между ними %d; жду %d, %d, %d, %d, %d", began, before, o.Bad, o.After, o.Inside, c.began, c.before, c.bad, c.good, c.inside)
			}
		})
	}
}

// Ошибка от нашего запроса стоит отдельно от такой же чужой, чужой сайт и давнее не попадают, а хвост трассы отрезан.
func TestWhyFaults(t *testing.T) {
	line := func(ago int, client, server, request, text string) string {
		at := time.Unix(int64(whyNow-ago), 0).In(whyZone).Format("2006/01/02 15:04:05")
		return fmt.Sprintf("%s [error] 12#12: *%d %s, client: %s, server: %s, request: \"GET %s HTTP/2.0\", upstream: \"fastcgi://unix:/run/php.sock:\", host: \"x\"\n", at, ago, text, client, server, request)
	}
	refused := "connect() to unix:/run/php.sock failed (111: Connection refused) while connecting to upstream"
	log := line(50, "192.0.2.30", "shop.example.com", "/", refused) + line(3, "192.0.2.9", "shop.example.com", "/", refused) + line(2, "192.0.2.30", "shop.example.com", "/", refused) +
		line(2, "192.0.2.9", "shop.example.com", "/ws", "чужая страница") + line(300, "192.0.2.9", "shop.example.com", "/", "давний запрос") + line(2, "192.0.2.30", "blog.example.com", "/", "другой сайт") +
		line(1, "192.0.2.9", "shop.example.com", "/", "FastCGI sent in stderr: \"PHP message: PHP Fatal error:  Uncaught PDOException: denied in /a.php:3\nStack trace:\n#0 /a.php(3): PDO->__construct('mysql:', 'u', 'S3cretPass')\n#1 {main}\n  thrown in /a.php on line 3\" while reading response header from upstream")
	at := time.Unix(whyNow-1, 0).In(whyZone).Format("2006/01/02 15:04:05")
	log += "\n" + strings.Replace(line(2, "192.0.2.30", "shop.example.com", "/", "FastCGI sent in stderr: \"/a.php(9): login('S3cretPass')\n#4 {main}\" while reading upstream"), "\n#4", " #4", 1) +
		at + " [error] 12#12: *9 FastCGI sent in stderr: \"PHP message: " + strings.Repeat("S3cretPass ", 200) + "\n"
	out := digest(t, "echo @@errors; faults", log)
	if strings.Contains(out, "S3cretPass") || strings.Contains(out, "другой сайт") || strings.Contains(out, "192.0.2.") {
		t.Fatalf("лишнее: %s", out)
	}
	w := ParseWhy(out + "\n@@end\n")
	if w.CutAt.Unix() != whyNow-1 {
		t.Errorf("обрезанная запись не отмечена: %v", w.CutAt)
	}
	got := map[string]int{}
	for _, e := range w.Errors {
		who := "чужая "
		if e.Mine {
			who = "наша "
		}
		got[who+e.Text] = e.Count
	}
	want := map[string]int{"наша [error] " + refused: 1, "чужая [error] " + refused: 2, "чужая [error] чужая страница": 1, "чужая [error] давний запрос": 1, "чужая [error] FastCGI sent in stderr": 1,
		"наша [error] PHP Fatal error:  Uncaught PDOException: denied in /a.php:3": 1}
	if !maps.Equal(got, want) {
		t.Errorf("%v\nжду %v", got, want)
	}
}

func stampAgo(ago int) string {
	return time.Unix(int64(whyNow-ago), 0).In(whyZone).Format("02/Jan/2006:15:04:05 -0700")
}

// Проверки самого сервера не выдаются за посетителей, а пауза между людьми считается честно.
func TestWhySeen(t *testing.T) {
	log := ""
	for _, v := range []struct {
		ago   int
		ip    string
		agent string
	}{{4000, "192.0.2.30", "Mozilla"}, {3000, "192.0.2.31", "Mozilla"}, {60, "127.0.0.1", "check"}, {50, "192.0.2.17", "check"}, {40, "10.0.0.8", "probe"}, {3, "192.0.2.9", "Mozilla/5.0 (Macintosh) tim"}} {
		log += fmt.Sprintf("%s - - [%s] \"GET / HTTP/2.0\" 200 5 \"-\" \"%s\"\n", v.ip, stampAgo(v.ago), v.agent)
	}
	l := ParseWhy(digest(t, "echo; echo @@log; outages /a.log", log) + "\n@@end\n").Logs[0]
	if l.Seen != 2 || whyNow-int(l.SeenTil.Unix()) != 3000 || l.Gap != 1000*time.Second || l.Own != 1 {
		t.Errorf("%+v", l)
	}
}

// blockOf подает разбору скрипта готовые файлы nginx: имя - текст.
func blockOf(t *testing.T, site string, files map[string]string, inc string) string {
	t.Helper()
	_, rest, _ := strings.Cut(whyScript, "# Выбираем блок server")
	_, rest, _ = strings.Cut(rest, "\n")
	code, _, ok := strings.Cut(rest, "# Часть файлов закрыта")
	if !ok {
		t.Fatal("в скрипте нет выбора блока")
	}
	text := ""
	for _, name := range slices.Sorted(maps.Keys(files)) {
		text += "\x01file " + name + "\n" + files[name] + "\n"
	}
	out, err := runner.OutputStdin(text+inc, "sh", "-c", "export LC_ALL=C; C=$(cat); SITE="+site+"; CONF=/etc/nginx/nginx.conf; DIR=/etc/nginx; PR=/usr/share/nginx; DA=/var/log/nginx/access.log; DE=/var/log/nginx/error.log\n"+code+"\nprintf '%s\\n' \"$N\"")
	if err != nil {
		t.Fatal(err)
	}
	return strings.TrimSpace(out)
}

func TestWhyBlock(t *testing.T) {
	const site = "shop.example.com"
	for name, c := range map[string]struct{ conf, want string }{
		"имя _ и нет других": {`server { listen 443 ssl default_server; server_name _; root /var/www/a; access_log /l/a.log; error_log /l/e.log; }`,
			"block default\nname _\nroot /var/www/a\naccess_log /l/a.log\nerror_log /l/e.log error"},
		"комментарий вплотную": {"server { listen 443 ssl;#http2\n server_name shop.example.com;#}\n access_log /l/a.log;}\nserver { listen 443 ssl; server_name b.example.com; }",
			"block exact\nname shop.example.com\naccess_log /l/a.log\nerror_log /var/log/nginx/error.log error"},
		"регулярное имя раньше умолчания": {`server { listen 443 ssl; server_name a.test; } server { listen 443 ssl; server_name ~^(www\.)?shop\.example\.com$; access_log /l/r.log; }`,
			"block regex\nname ~^(www\\.)?shop\\.example\\.com$\naccess_log /l/r.log\nerror_log /var/log/nginx/error.log error"},
		"маска подлиннее": {`server { listen 443 ssl; server_name *.com; } server { listen 443 ssl; server_name .example.com; access_log /l/$server_name.log; }`,
			"block wild\nname example.com\naccess_log /l/example.com.log\nerror_log /var/log/nginx/error.log error"},
		"имя есть только на 80": {`server { listen 80; server_name shop.example.com; access_log /l/80.log; } server { listen 443 ssl; server_name b.test; access_log /l/b.log; }`,
			"block default\nname b.test\naccess_log /l/b.log\nerror_log /var/log/nginx/error.log error"},
		"общий журнал, иконка без журнала": {`access_log /l/all.log; server { listen 443 ssl; server_name shop.example.com; root /var/www/a; location = /favicon.ico { access_log off; } location = /50x.html { root /usr/share/nginx/html; } } server { listen 443 ssl; server_name b.test; location / { return 200; } }`,
			"block exact\nname shop.example.com\nroot /var/www/a\naccess_log /l/all.log\nerror_log /var/log/nginx/error.log error\ncommon"},
		"журнал с задержкой и в syslog": {`server { listen 443 ssl; server_name shop.example.com; access_log /l/a.log combined buffer=32k; access_log syslog:server=192.0.2.5; error_log /l/e.log crit; }`,
			"block exact\nname shop.example.com\naccess_log /l/a.log soft\naccess_log syslog:server=192.0.2.5\nerror_log /l/e.log crit"},
		"приложение по имени": {`upstream app { server 127.0.0.1:3000 weight=2; server unix:/run/app.sock backup; } server { listen 443 ssl; server_name shop.example.com; location / { proxy_pass http://app/x; } }`,
			"block exact\nname shop.example.com\naccess_log /var/log/nginx/access.log\nerror_log /var/log/nginx/error.log error\nproxy_pass http://app/x\nup app 127.0.0.1:3000 unix:/run/app.sock"},
	} {
		t.Run(name, func(t *testing.T) {
			got := blockOf(t, site, map[string]string{"/etc/nginx/nginx.conf": "http { include sites/*; }", "/etc/nginx/sites/a": c.conf}, "\x01inc /etc/nginx/sites/* /etc/nginx/sites/a\n")
			if got != c.want {
				t.Errorf("%s\nжду\n%s", got, c.want)
			}
		})
	}
}
