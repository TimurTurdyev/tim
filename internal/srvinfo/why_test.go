package srvinfo

import (
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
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
web|nginx|yes|nginx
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
own|3|1798238713|1798238711|502|0
good|r|1798238640
o|r|1798238642|1798238712|140|2|1798238640|0|1798238640|502:140
who|r|4|1|0
@@errors
src|/var/log/nginx/shop.error.log|ok
e|1798238642|1798238713|143|1|0|[crit] connect() to unix:/run/php/php8.2-fpm.sock failed (2: No such file or directory) while connecting to upstream -> fastcgi://unix:/run/php/php8.2-fpm.sock:
e|1798238637|1798238712|151|0|0|[error] connect() failed while connecting to upstream -> http://127.0.0.1:6001/ws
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
@@spent
3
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
	if l := w.Logs[0]; l.Recent != 580 || l.Gap != 7*time.Second || l.Good[Main].Unix() != 1798238640 || l.OwnHit.Unix() != 1798238711 || l.OwnCode != 502 || l.Nameless || w.Block != "exact" || w.CutAt.Unix() != 1798238700 {
		t.Errorf("журнал и блок: %+v, %s, %v", l, w.Block, w.CutAt)
	}
	if got := strings.Join(w.Pools["app"], " "); got != "127.0.0.1:3000 192.0.2.40:80" || len(w.Addrs) != 2 {
		t.Errorf("upstream: %q, свои адреса %v", got, w.Addrs)
	}
	if w.Disks[0].Full() || !w.Disks[1].Full() || w.Disks[0].Inodes >= 0 {
		t.Errorf("диски: %+v", w.Disks)
	}
	if w.Spent != 3*time.Second {
		t.Errorf("скрипт работал %v", w.Spent)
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
	if !got[WhyErrors] || !got["docker"] || !got["журнал системы"] || got["журнал запросов"] || got["настройки веб-сервера"] {
		t.Errorf("не прочитано: %v", w.Unread)
	}
	if len(w.Logs) != 1 || len(w.Names) != 1 || w.Spent >= 0 {
		t.Errorf("прочитанное потеряно: %+v", w)
	}
}

func TestRedact(t *testing.T) {
	for in, want := range map[string]string{
		"PHP Fatal error: Uncaught PDOException: denied in /a.php:3 Stack trace: #0 /a.php(3): PDO->__construct('mysql:', 'u', 'S3cretPass')": "PHP Fatal error: Uncaught PDOException: denied in /a.php:3",
		"mysqli_connect('db', 'u', 'S3cretPass') failed":                                                        "mysqli_connect(...) failed",
		"Uncaught Error in /a.php:1 #0 /a.php(3): f('S3cretPass":                                                "Uncaught Error in /a.php:1",
		"a.php(12): fetch('redis://user:S3cretPass@10.0.0.5:6379/0')":                                           "a.php(12): fetch(...)",
		"cURL error 7 for https://api.example.com/v1?key=S3cretPass":                                            "cURL error 7 for https://api.example.com",
		"dsn mysql://root:S3cretPa":                                                                             "dsn mysql://root",
		"bad config password=S3cretPass in /a.php":                                                              "bad config password=*** in /a.php",
		`DB_PASSWORD=S3cret&Pass`:                                                                               "DB_PASSWORD=***",
		`'password' => 'S3cret, Pass'`:                                                                          "'password' => ***",
		`{"password":"S3cretPass"}`:                                                                             `{"password":***}`,
		"Authorization: Bearer S3cretPassS3cretPass1 sent":                                                      "Authorization: Bearer *** sent",
		"POST bot7012345678:S3cretPass failed":                                                                  "POST bot7012345678:*** failed",
		"[1045] Access denied for user 'shop' (using password: YES)":                                            "[1045] Access denied for user 'shop' (using password: YES)",
		`PHP Parse error:  syntax error, unexpected identifier "S3cretPass", expecting ")" in /a.php on line 3`: "PHP Parse error:  syntax error in /a.php on line 3",
		"Encountered unexpected whitespace at [S3cret Pass word]. in /a.php:1":                                  "Encountered unexpected whitespace at [***]. in /a.php:1",
		"WordPress database error Duplicate entry 'ivan@example.com' for key 'email' for query INSERT INTO wp_users VALUES ('S3cretPass')":   "WordPress database error Duplicate entry for key 'email'",
		`Uncaught TypeError: mysqli_query(): Argument #1 ($mysql) must be of type mysqli, false given in /a.php:4 #0 {main}`:                 `Uncaught TypeError: mysqli_query(): Argument #1 ($mysql) must be of type mysqli, false given in /a.php:4`,
		`Uncaught Error: Undefined constant "S3cretPa55" in /wp-config.php:3`:                                                                `Uncaught Error: Undefined constant "***" in /wp-config.php:3`,
		`Uncaught Error: Undefined constant "App\\Mode::Fast" in /a.php:3`:                                                                   `Uncaught Error: Undefined constant "App\\Mode::Fast" in /a.php:3`,
		"Use of undefined constant S3cretPa55 - assumed 'S3cretPa55' (this will throw an Error) in /a.php on line 3":                         "Use of undefined constant *** in /a.php on line 3",
		`A value containing spaces must be surrounded by quotes in "/var/www/.env" at line 7. ...D=S3cret Pass... in /vendor/Dotenv.php:560`: `A value containing spaces must be surrounded by quotes in "/var/www/.env" at line 7. in /vendor/Dotenv.php:560`,
		"Call to undefined method App\\ApiToken::findActive() in /a.php:3":                                                                   "Call to undefined method App\\ApiToken::findActive() in /a.php:3",
		"Authorization: Bearer 12 S3cretPassS3cretPass1 in /a.php:1":                                                                         "Authorization: Bearer *** in /a.php:1",
		"header Authorization: Basic S3cret=":                                                                               "header Authorization: Basic ***",
		"X-Api-Key: S3cretPass rejected":                                                                                    "X-Api-Key: *** rejected",
		"Could not get access token: Connection refused in /a.php:3":                                                        "Could not get access token: Connection refused in /a.php:3",
		"Uncaught App\\TokenException: cURL error 6: Could not resolve host in /a.php:3":                                    "Uncaught App\\TokenException: cURL error 6: Could not resolve host in /a.php:3",
		`missing "=" after "S3cretPass" in connection info string`:                                                          `missing "=" after "***" in connection info string`,
		`while executing 'UPDATE u SET p = ?' with params ["S3cretPass", 5]: SQLSTATE[42S22]: Column not found`:             `while executing 'UPDATE u SET p = ?' with params ***: SQLSTATE[42S22]: Column not found`,
		`right syntax to use near 'S3cretPass')' at line 1`:                                                                 `right syntax to use near *** at line 1`,
		`APP_KEY=base64:S3cretPass= in /a.php:3`:                                                                            `APP_KEY=*** in /a.php:3`,
		`body {\"password\":\"S3cretPass\"} in /a.php:3`:                                                                    `body {\"password\":***} in /a.php:3`,
		`bad DB password "S3cretPass" in /a.php:3`:                                                                          `bad DB password "***" in /a.php:3`,
		`DSN mysql:host=db;password=Qw;S3cretPass in /a.php:3`:                                                              `DSN mysql:host=db;password=*** in /a.php:3`,
		`at line 14 (near "db_password: @S3cretPass") in /a.php`:                                                            `at line 14 (near "***") in /a.php`,
		`Cookie: PHPSESSID=S3cretPass; a=1 in /a.php:3`:                                                                     `Cookie: *** in /a.php:3`,
		`sent invalid header: "Set-Cookie: sid=S3cretPass\x0a"`:                                                             `sent invalid header: "Set-Cookie: ***`,
		`Undefined array key "password" in /a.php:3`:                                                                        `Undefined array key "password" in /a.php:3`,
		`Key (email)=(ivan@example.com) already exists.`:                                                                    `Key (email)=*** already exists.`,
		`[client 192.0.2.88] ModSecurity: Access denied with code 403 (phase 2). Value: ivan [id "949110"] [data "S3cret"]`: `ModSecurity: Access denied with code 403 [id "949110"]`,
		"Connection refused (Connection: mysql, SQL: select * from users where token = S3cretPass)":                         "Connection refused",
	} {
		if got := Redact(in); got != want {
			t.Errorf("%q, жду %q", got, want)
		}
	}
}

// Приметы людей убираем только из сообщений приложения: в строках самого nginx адрес - это адрес приложения.
func TestMasked(t *testing.T) {
	for in, want := range map[string]string{
		"PHP Fatal error: visitor 192.0.2.88 alice@example.org Stack trace: HIDDEN": "PHP Fatal error: visitor *** ***",
		"order of +7 (900) 123-45-67 by card 2200123412341234 failed":               "order of *** by card *** failed",
		"paid by 4111 1111 1111 1111 in /a.php:3":                                   "paid by *** in /a.php:3",
		"call 8 (900) 123-45-67 back":                                               "call *** back",
		"visitor 2001:db8::17 at 12:00:05":                                          "visitor *** at 12:00:05",
		"Allowed memory size of 134217728 bytes exhausted in /a.php:3":              "Allowed memory size of 134217728 bytes exhausted in /a.php:3",
		"Call to undefined method DB::tabel() in /a.php:3":                          "Call to undefined method DB::tabel() in /a.php:3",
		"Connection refused 127.0.0.1:3306, 10.0.0.5:6379":                          "Connection refused 127.0.0.1:3306, 10.0.0.5:6379",
	} {
		if got := masked(in, true); got != want {
			t.Errorf("%q, жду %q", got, want)
		}
	}
	if in := "connect() failed (111: Connection refused) to 192.0.2.88"; masked(in, false) != in {
		t.Errorf("тронута строка nginx: %q", masked(in, false))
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
	// Одно слово командной строки в Linux не длиннее 128 КБ, поэтому функции - из файла.
	file := filepath.Join(t.TempDir(), "defs.sh")
	if err := os.WriteFile(file, []byte(defs), 0o600); err != nil {
		t.Fatal(err)
	}
	out, err := runner.OutputStdin(log, "sh", "-c", fmt.Sprintf("SITE=shop.example.com PAGE=/ SINCE=86400 CODE=502 NET=0\n. %s\nS=; NOW=%d; FROM=$((NOW-86400)); OFF=+0500; ME=192.0.2.9; HU=shop.example.com; IPS=192.0.2.17; SELF=198.51.100.7; %s", file, whyNow, call))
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
		strings.Replace(line(2, "192.0.2.30", "shop.example.com", "/", "a client request body is buffered to a temporary file /var/cache/nginx/client_temp/0000000001"), "[error]", "[warn]", 1) +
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
	// Блок по умолчанию принадлежит соседу: наша ошибка в нем - наша, а чужие - нет.
	both := line(1, "192.0.2.9", "b.test", "/", refused) + line(1, "192.0.2.30", "b.test", "/", "чужая у соседа")
	if out := digest(t, "echo @@errors; AU='b.test '; faults", both); !strings.Contains(out, "|1|0|[error] "+refused) || strings.Contains(out, "соседа") {
		t.Errorf("блок соседа: %s", out)
	}
	// Метка прошлой проверки - не нынешняя ошибка. Без метки верим адресу, пока ее не видели в журнале запросов.
	tag := func(client, text, mark string) string {
		return strings.TrimSuffix(line(8, client, "shop.example.com", "/", text), "\n") + ", referrer: \"https://shop.example.com/?tim=" + mark + "\"\n"
	}
	marks := tag("192.0.2.9", "прошлая", "old") + tag("192.0.2.30", "наша", "new") + line(8, "192.0.2.9", "shop.example.com", "/", "без метки")
	for call, bare := range map[string]string{"MARK=new": "1", "MARK=new; BEGUN=1": "0"} {
		out := digest(t, "echo @@errors; "+call+"; faults", marks)
		for _, want := range []string{"|0|0|[error] прошлая", "|1|0|[error] наша", "|" + bare + "|0|[error] без метки"} {
			if !strings.Contains(out, want) {
				t.Errorf("%s: нет %q\n%s", call, want, out)
			}
		}
	}
	// Имя с обратной чертой, ", server:" в тексте PHP, рукопожатие с приложением и одна ошибка у двух адресов.
	odd := line(2, "192.0.2.9", `~^(www\.)?shop\.example\.com$`, "/", "FastCGI sent in stderr: \"PHP message: PHP Fatal error:  Uncaught Error: LDAP failed, server: ldap.test\" while reading response header from upstream") +
		line(2, "192.0.2.9", `~^(www\.)?shop\.example\.com$`, "/", "SSL_do_handshake() failed while SSL handshaking to upstream") +
		strings.Replace(line(9000, "192.0.2.30", "shop.example.com", "/ws", "нет"), "fastcgi://unix:/run/php.sock:", "http://127.0.0.1:6001/ws", 1) +
		strings.Replace(line(3, "192.0.2.30", "shop.example.com", "/", "нет"), "fastcgi://unix:/run/php.sock:", "http://127.0.0.1:3000/", 1)
	out = digest(t, `echo @@errors; HU='shop.example.com ~^(www\.)?shop\.example\.com$'; faults`, odd)
	for _, want := range []string{"|1|1|[error] PHP Fatal error:  Uncaught Error: LDAP failed, server: ldap.test", "|1|0|[error] SSL_do_handshake() failed while SSL handshaking to upstream", "|1|0|0|[error] нет -> http://127.0.0.1:3000/"} {
		if !strings.Contains(out, want) {
			t.Errorf("нет %q:\n%s", want, out)
		}
	}
	got := map[string]int{}
	for _, e := range w.Errors {
		who := "чужая "
		if e.Mine {
			who = "наша "
		}
		if e.App != strings.Contains(e.Text, "FastCGI") && e.App != strings.Contains(e.Text, "PHP") {
			t.Errorf("чей текст, перепутано: %+v", e)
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
	}{{4000, "192.0.2.30", "Mozilla"}, {3000, "192.0.2.31", "Mozilla"}, {60, "127.0.0.1", "check"}, {50, "192.0.2.17", "check"}, {40, "10.0.0.8", "probe"}, {6, "198.51.100.7", "Mozilla"}, {3, "192.0.2.9", "Mozilla/5.0 (Macintosh) tim"}} {
		log += fmt.Sprintf("%s - - [%s] \"GET / HTTP/2.0\" 200 5 \"-\" \"%s\"\n", v.ip, stampAgo(v.ago), v.agent)
	}
	// Редирект с 80 и чужое рукопожатие приходят по HTTP/1.1 или без него: о 443 они ничего не говорят.
	log += fmt.Sprintf("192.0.2.33 - - [%s] \"GET / HTTP/1.1\" 301 5 \"-\" \"Mozilla\"\n192.0.2.33 - - [%s] \"\\x16\\x03\" 400 5 \"-\" \"-\"\n", stampAgo(2), stampAgo(1))
	l := ParseWhy(digest(t, "echo; echo @@log; CODE=200; outages /a.log", log) + "\n@@end\n").Logs[0]
	if l.Seen != 2 || whyNow-int(l.SeenTil.Unix()) != 3000 || l.Gap != 1000*time.Second || l.Own != 1 || l.OwnHit.IsZero() {
		t.Errorf("%+v", l)
	}
	if l = ParseWhy(digest(t, "echo; echo @@log; outages /a.log", log) + "\n@@end\n").Logs[0]; !l.OwnHit.IsZero() || l.OwnCode != 200 {
		t.Errorf("ответ 200 принят за виденный снаружи 502: %+v", l)
	}
	w := ParseWhy(digest(t, "echo; echo @@log; { cat; printf '\\n\\001late\\n'; } | outages /a.log", log) + "\n@@end\n")
	if len(w.Logs) != 0 || len(w.Unread) != 1 || w.Unread[0].Why != TimedOut {
		t.Errorf("обрезанный журнал выдан за целый: %+v, %v", w.Logs, w.Unread)
	}
	// Утром сайт проверял через tim кто-то еще: его адрес не наш.
	day := fmt.Sprintf("192.0.2.88 - - [%s] \"GET / HTTP/2.0\" 200 5 \"-\" \"Mozilla/5.0 (Macintosh) tim\"\n", stampAgo(9*3600)) + log
	if out := digest(t, "outages /a.log", day); strings.Contains(out, "me|192.0.2.88") || !strings.Contains(out, "me|192.0.2.9\n") {
		t.Errorf("наши адреса: %s", out)
	}
	lang := strings.ReplaceAll(log, "GET / ", "GET /index.php?lang=ru ")
	if l = ParseWhy(digest(t, "echo; echo @@log; CODE=200; PAGE='/index.php?lang=ru'; outages /a.log", lang) + "\n@@end\n").Logs[0]; l.OwnHit.IsZero() || len(l.Outages) != 2 {
		t.Errorf("страница с параметрами: %+v", l)
	}
	odd := strings.ReplaceAll(log, " - - [", " - - [shop] [")
	if l = ParseWhy(digest(t, "echo; echo @@log; outages /a.log", odd) + "\n@@end\n").Logs[0]; l.Own != 1 || l.Strange != 0 {
		t.Errorf("скобка перед временем: %+v", l)
	}
}

// Тот же журнал в другом log_format рассказывает то же самое, а строки соседнего сайта в нем не считаются.
func TestWhyFormats(t *testing.T) {
	usual := regexp.MustCompile(`(?m)^(\S+) - - \[([^\]]+)\] "(\S+) (\S+) (\S+)" (\d+) 5 "-" "([^"]*)"$`)
	log := hits("9000:200:300", "100:200:40", "60:502:1", "59:200:40", "19:502:15") + fmt.Sprintf("192.0.2.9 - - [%s] \"GET / HTTP/2.0\" 502 5 \"-\" \"Mozilla/5.0 (Macintosh) tim\"\n", stampAgo(2))
	read := func(log, format string) string {
		out := digest(t, "COMMON=1; FMT='"+format+"'; outages /a.log", log)
		_, out, _ = strings.Cut(out, "seen|") // до этого - сколько всего строк, вместе с соседними
		return out
	}
	want := read(log, "")
	if !strings.Contains(want, "\no|r|") || !strings.Contains(want, "\nme|192.0.2.9\n") {
		t.Fatalf("образец пуст: %s", want)
	}
	for format, line := range map[string]string{
		`$time_iso8601 $remote_addr $host "$request" $status $body_bytes_sent "$http_referer" "$http_user_agent" cache=$upstream_cache_status rt=$request_time`: `ISO IP HOST "METHOD URL PROTO" CODE 5 "-" "AGENT" cache=- rt=0.087`,
		`$remote_addr - $remote_user [$time_local] "$request" $status $body_bytes_sent "$http_referer" "$http_user_agent" "$http_host" $request_time`:           `IP - - [LOCAL] "METHOD URL PROTO" CODE 5 "-" "AGENT" "HOST:443" 0.1`,
		`{"t":"$time_iso8601","ip":"$remote_addr","host":"$host","uri":"$request_uri","proto":"$server_protocol","code":$status,"ua":"$http_user_agent"}`:       `{"t":"ISO","ip":"IP","host":"HOST","uri":"URL","proto":"PROTO","code":CODE,"ua":"AGENT"}`,
		`ts=$msec ip=$remote_addr vhost=$host method=$request_method uri=$request_uri proto=$server_protocol status=$status ua="$http_user_agent"`:              `ts=UNIX.250 ip=IP vhost=HOST method=METHOD uri=URL proto=PROTO status=CODE ua="AGENT"`,
	} {
		other := usual.ReplaceAllStringFunc(log, func(l string) string {
			f := usual.FindStringSubmatch(l)
			at, err := time.Parse("02/Jan/2006:15:04:05 -0700", f[2])
			if err != nil {
				t.Fatal(err)
			}
			mine := strings.NewReplacer("ISO", at.Format("2006-01-02T15:04:05-07:00"), "UNIX", strconv.FormatInt(at.Unix(), 10), "LOCAL", f[2], "IP", f[1], "METHOD", f[3], "URL", f[4], "PROTO", f[5], "CODE", f[6], "AGENT", f[7], "HOST", "shop.example.com").Replace(line)
			next := strings.NewReplacer("ISO", at.Format("2006-01-02T15:04:05-07:00"), "UNIX", strconv.FormatInt(at.Unix(), 10), "LOCAL", f[2], "IP", "192.0.2.77", "METHOD", "GET", "URL", "/", "PROTO", "HTTP/1.1", "CODE", "200", "AGENT", "x", "HOST", "blog.example.com").Replace(line)
			return mine + "\n" + next
		})
		if got := read(other, format); got != want {
			t.Errorf("%s\n%s\nжду\n%s", format, got, want)
		}
	}
	w := ParseWhy("@@conf\ncommon /a.log\n" + digest(t, `echo @@log; FMT='$time_iso8601 $remote_addr "$request" $status'; outages /a.log`, "2026-12-25T23:06:30+00:00 192.0.2.7 \"GET / HTTP/2.0\" 200\n") + "\n@@end\n")
	if !w.Shared || len(w.Logs) != 1 || !w.Logs[0].Readable() || !w.Logs[0].Nameless {
		t.Errorf("без имени сайта общий журнал остается общим: %+v", w)
	}
}

// Строку журнала наполовину пишет посетитель: подставить свой код, время или адрес он не должен.
func TestWhyForged(t *testing.T) {
	const js = `{"at":"$time_iso8601","ip":"$remote_addr","request":"$request","code":$status,"ua":"$http_user_agent"}`
	for name, c := range map[string]struct{ format, line, want string }{
		"обычная строка":              {js, `{"at":"2026-12-25T23:06:30+00:00","ip":"192.0.2.7","request":"GET / HTTP/2.0","code":502,"ua":"x"}`, "192.0.2.7 502 10 +0000"},
		"дата в адресе страницы":      {js, `{"at":"2026-12-26T02:06:30+03:00","ip":"192.0.2.7","request":"GET /?t=2026-12-26T00:00:00+05:00 HTTP/2.0","code":502,"ua":"\"[25/Dec/2026:03:00:00 +0700]"}`, "192.0.2.7 502 10 +0300"},
		"пробел в адресе":             {`ts=$msec ip=$remote_addr uri=$request_uri status=$status ua="$http_user_agent"`, `ts=1798239990.250 ip=192.0.2.7 uri=/? status=200 status=502 ua="x"`, ""},
		"имя с кодом":                 {`ts=$msec ip=$remote_addr user=$remote_user status=$status ua="$http_user_agent"`, `ts=1798239990.250 ip=192.0.2.7 user=x status=200 status=502 ua="x"`, ""},
		"имя со временем":             {`$remote_addr - $remote_user [$time_iso8601] "$request" $status "$http_user_agent"`, `192.0.2.7 - a [2026-12-25T02 [2026-12-25T23:06:30+00:00] "GET / HTTP/2.0" 502 "x"`, ""},
		"имя без подвоха":             {`$remote_addr - $remote_user [$time_iso8601] "$request" $status "$http_user_agent"`, `192.0.2.7 - ivan [2026-12-25T23:06:30+00:00] "GET / HTTP/2.0" 502 "x"`, "192.0.2.7 502 10 +0000"},
		"пустое имя сдвигает слова":   {`$time_iso8601 $remote_addr $remote_user $status $body_bytes_sent "$request" "$http_user_agent"`, `2026-12-25T23:06:30+00:00 192.0.2.7  502 157 "GET / HTTP/2.0" "x"`, ""},
		"посетитель закрыл кавычку":   {"?", `{"at":"2026-12-25T23:06:30+00:00","ip":"192.0.2.7","request":"GET / HTTP/2.0","code":502,"ua":"x"}`, ""},
		"nginx повторил запрос":       {`$remote_addr - $remote_user [$time_local] "$request" $upstream_status $status "$http_user_agent"`, `192.0.2.7 - - [25/Dec/2026:23:06:30 +0000] "GET / HTTP/2.0" 502, 200 200 "x"`, ""},
		"код после ответа приложения": {`$remote_addr - $remote_user [$time_local] "$request" $upstream_status $status "$http_user_agent"`, `192.0.2.7 - - [25/Dec/2026:23:06:30 +0000] "GET / HTTP/2.0" 502 502 "x"`, "192.0.2.7 502 10 +0000"},
		"адрес с портом":              {`$remote_addr:$remote_port - $remote_user [$time_local] "$request" ${status} "$http_user_agent"`, `2001:db8::7:40112 - - [25/Dec/2026:23:06:30 +0000] "GET / HTTP/2.0" 502 "x"`, "2001:db8::7 502 10 +0000"},
		"адрес прислал посетитель":    {`$http_x_real_ip - $remote_user [$time_local] "$request" $status $body_bytes_sent "$http_referer" "$http_user_agent"`, `192.0.2.7 - - [25/Dec/2026:23:06:30 +0000] "GET / HTTP/2.0" 502 5 "-" "x"`, "192.0.2.7 502 10 +0000"},
		"кода на обычном месте нет":   {`$remote_addr - $remote_user [$time_local] "$request" $upstream_response_length $upstream_status $status "$http_user_agent"`, `192.0.2.7 - - [25/Dec/2026:23:06:30 +0000] "GET / HTTP/2.0" 512 200 200 "x"`, ""},
	} {
		// Свой запрос с адресом посетителя: по нему видно, какие адрес, код и время прочитаны.
		out := digest(t, "FMT='"+c.format+"'; outages /a.log", strings.Replace(c.line, `"x"`, `"(Macintosh) tim"`, 1)+"\n")
		if c.want == "" {
			if !strings.Contains(out, "log|/a.log|1|1|") {
				t.Errorf("%s: строка принята: %s", name, out)
			}
			continue
		}
		f := strings.Fields(c.want)
		ago, _ := strconv.Atoi(f[2])
		for _, want := range []string{"log|/a.log|1|0|", "me|" + f[0] + "\n", fmt.Sprintf("own|1|%d|%d|%s|", whyNow-ago, whyNow-ago, f[1]), "zone|" + f[3] + "\n"} {
			if name != "дата в адресе страницы" || !strings.HasPrefix(want, "own|") && !strings.HasPrefix(want, "me|") {
				if !strings.Contains(out, want) {
					t.Errorf("%s: нет %q в %s", name, want, out)
				}
			}
		}
	}
}

// Общий журнал с именем сайта: сбой соседа не наш, но его посетители доказывают, что до сервера доходят.
func TestWhySorted(t *testing.T) {
	line := func(ago int, ip, host, code, agent string) string {
		return fmt.Sprintf("%s %s %s \"GET / HTTP/2.0\" %s 5 \"%s\"\n", time.Unix(int64(whyNow-ago), 0).UTC().Format("2006-01-02T15:04:05-07:00"), ip, host, code, agent)
	}
	read := func(log string) Why {
		return ParseWhy("@@conf\nconf|files\nblock exact\nname blog.example.com\nname shop.example.com\ncommon /a.log\n" +
			digest(t, `echo @@log; COMMON=1; HU='blog.example.com shop.example.com _'; FMT='$time_iso8601 $remote_addr $host "$request" $status $body_bytes_sent "$http_user_agent"'; outages /a.log`, log) + "\n@@end\n")
	}
	log := ""
	for ago := 9000; ago > 0; ago -= 30 {
		log += line(ago, "192.0.2.40", "blog.example.com", "502", "x")
		if ago == 390 {
			log += line(ago, "192.0.2.41", "shop.example.com", "200", "x")
		}
		if ago == 90 {
			log += line(ago, "192.0.2.41", "SHOP.example.com:443", "502", "x")
		}
	}
	w := read(log + line(3, "192.0.2.9", "shop.example.com", "502", "(Macintosh) tim"))
	l := w.Logs[0]
	if w.Shared || len(l.Outages) != 2 || whyNow-l.Outages[0].From.Unix() != 90 || l.Outages[0].Bad != 1 || l.Own != 1 || l.OwnHit.IsZero() || l.Nameless {
		t.Errorf("свой сбой: %+v", w)
	}
	if whyNow-l.SeenTil.Unix() != 30 || whyNow-l.SiteTil.Unix() != 90 {
		t.Errorf("последний на сервере %v, к сайту %v", l.SeenTil, l.SiteTil)
	}
	if l = read(log + line(3, "192.0.2.9", "127.0.0.1", "502", "(Macintosh) tim")).Logs[0]; !l.Nameless || l.Own != 0 {
		t.Errorf("CDN подменил Host, а запрос назван непришедшим: %+v", l)
	}
	if l = read(strings.NewReplacer("shop.", "shop2.", "SHOP.", "shop2.").Replace(log)).Logs[0]; !l.Nameless {
		t.Errorf("строк сайта нет, а журнал назван полным: %+v", l)
	}
	if w = read(strings.ReplaceAll(log, " blog.example.com", "")); !w.Shared {
		t.Errorf("в большинстве строк имени нет, а журнал разобран: %+v", w)
	}
}

func TestWhyBans(t *testing.T) {
	const self = "198.51.100.7"
	for name, c := range map[string]struct {
		rules string
		want  bool
	}{
		"адрес в INPUT":                   {"-P INPUT ACCEPT\n-A INPUT -s " + self + "/32 -j DROP\n", true},
		"только на 443":                   {"-A INPUT -s " + self + "/32 -p tcp -m multiport --dports 80,443 -j REJECT --reject-with tcp-reset\n", true},
		"почтовая цепочка":                {"-A INPUT -p tcp -m multiport --dports 110,143,993 -j f2b-dovecot\n-A f2b-dovecot -s " + self + "/32 -j REJECT\n", false},
		"веб-цепочка":                     {"-A f2b-web -s " + self + "/32 -j REJECT\n-A INPUT -p tcp -m multiport --dports 80,443 -j f2b-web\n", true},
		"всех, кроме меня":                {"-A INPUT ! -s " + self + "/32 -p tcp --dport 443 -j DROP\n", false},
		"другой адрес, начало то же":      {"-A INPUT -s " + self + "7/32 -j DROP\n", false},
		"цепочка ни к чему не подключена": {"-A old -s " + self + "/32 -j DROP\n", false},
		"новые соединения открыты раньше": {"-A INPUT -p tcp -m state --state NEW -m tcp --dport 443 -j ACCEPT\n-A INPUT -s " + self + "/32 -j DROP\n", false},
		"всем закрыто, не только мне":     {"-A INPUT -j DROP\n-A INPUT -s " + self + "/32 -j DROP\n", false},
		"мешает только ping":              {"-A INPUT -s " + self + "/32 -p icmp -j DROP\n", false},
		"запись в журнал":                 {"-A INPUT -s " + self + "/32 -j LOG --log-prefix \"drop \"\n", false},
		"слово в пояснении":               {"-A INPUT -s " + self + "/32 -m comment --comment \"do not drop\" -j ACCEPT\n", false},
		"запрет с пояснением":             {"-A INPUT -i lo -j ACCEPT\n-A INPUT -s " + self + "/32 -m comment --comment \"scan bot\" -j DROP\n", true},
		"nft со счетчиком":                {"table ip filter {\n\tchain INPUT {\n\t\ttype filter hook input priority filter; policy accept;\n\t\tip saddr " + self + " counter packets 9 bytes 540 drop comment \"bot\"\n\t}\n}\n", true},
		"443 открыт раньше запрета":       {"-A INPUT -p tcp --dport 443 -j ACCEPT\n-A INPUT -s " + self + "/32 -j DROP\n", false},
		"nft":        {"table inet f {\n\tchain in {\n\t\ttype filter hook input priority 0; policy accept;\n\t\ttcp dport { 80, 443 } ip saddr { 192.0.2.1, " + self + " } drop\n\t}\n}\n", true},
		"nft, почта": {"table inet f {\n\tchain in {\n\t\ttype filter hook input priority 0;\n\t\ttcp dport 25 ip saddr " + self + " drop\n\t}\n}\n", false},
	} {
		if got := strings.Contains(digest(t, "bans", c.rules), "ban|"); got != c.want {
			t.Errorf("%s: %v, жду %v", name, got, c.want)
		}
	}
}

// blockOf подает разбору скрипта готовые файлы nginx: имя - текст.
func blockOf(t *testing.T, site, net string, files map[string]string, inc string) string {
	t.Helper()
	_, rest, _ := strings.Cut(whyScript, "# Выбираем блок server")
	_, rest, _ = strings.Cut(rest, "\n")
	code, _, ok := strings.Cut(rest, "# Конец настроек nginx")
	if !ok {
		t.Fatal("в скрипте нет выбора блока")
	}
	text := ""
	for _, name := range slices.Sorted(maps.Keys(files)) {
		text += "\x01file " + name + "\n" + files[name] + "\n"
	}
	_, lib, _ := strings.Cut(whyScript, "\nPCRE=")
	lib, _, _ = strings.Cut(lib, "\n\n")
	out, err := runner.OutputStdin(text+inc, "sh", "-c", "PCRE="+lib+"\nexport LC_ALL=C; C=$(cat); SITE="+site+"; NET="+net+"; CONF=/etc/nginx/nginx.conf; DIR=/etc/nginx; PR=/usr/share/nginx; DA=/var/log/nginx/access.log; DE=/var/log/nginx/error.log\n"+code+"\nprintf '%s\\n' \"$N\"")
	if err != nil {
		t.Fatal(err)
	}
	return strings.TrimSpace(out)
}

func TestWhyBlock(t *testing.T) {
	const site = "shop.example.com"
	onlyPlain := `server { listen 80; server_name shop.example.com; access_log /l/80.log; } server { listen 443 ssl; server_name b.test; access_log /l/b.log; }`
	for name, c := range map[string]struct{ conf, want string }{
		"имя _ и нет других": {`server { listen 443 ssl default_server; server_name _; root /var/www/a; access_log /l/a.log; error_log /l/e.log; }`,
			"block default\nname _\nroot /var/www/a\naccess_log /l/a.log\nerror_log /l/e.log error"},
		"комментарий вплотную": {"server { listen 443 ssl;#http2\n server_name shop.example.com;#}\n access_log /l/a.log;}\nserver { listen 443 ssl; server_name b.example.com; }",
			"block exact\nname shop.example.com\naccess_log /l/a.log\nerror_log /var/log/nginx/error.log error"},
		"регулярное имя раньше умолчания": {`server { listen 443 ssl; server_name a.test; } server { listen 443 ssl; server_name ~^(www\.)?shop\.example\.com$; access_log /l/r.log; }`,
			"block regex\nname ~^(www\\.)?shop\\.example\\.com$\naccess_log /l/r.log\nerror_log /var/log/nginx/error.log error"},
		"маска подлиннее": {`server { listen 443 ssl; server_name *.com; } server { listen 443 ssl; server_name .example.com; access_log /l/$server_name.log; }`,
			"block wild\nname example.com\naccess_log /l/example.com.log\nerror_log /var/log/nginx/error.log error"},
		"имя со всеми поддоменами после точного nginx отбросил": {`server { listen 443 ssl default_server; server_name example.com; access_log /l/a.log; } server { listen 443 ssl; server_name .example.com; access_log /l/w.log; }`,
			"block default\nname example.com\naccess_log /l/a.log\nerror_log /var/log/nginx/error.log error"},
		"то же имя, но на другом адресе": {`server { listen [::]:443 ssl; server_name example.com; access_log /l/a.log; } server { listen 443 ssl; server_name .example.com; access_log /l/w.log; }`,
			"block wild\nname example.com\naccess_log /l/w.log\nerror_log /var/log/nginx/error.log error"},
		"на 80 только перенаправление": {`server { listen 80; server_name shop.example.com; return 301 https://$host$request_uri; } server { listen 443 ssl default_server; server_name _; access_log /l/a.log; }`,
			"block default\nname _\naccess_log /l/a.log\nerror_log /var/log/nginx/error.log error"},
		"у блока на 80 одна старая ссылка ведет на https": {`server { listen 80; server_name a.test; } server { listen 80; server_name shop.example.com; rewrite ^/news/(.*)$ https://news.test/$1 permanent; location / { proxy_pass http://127.0.0.1:3000; } access_log /l/80.log; }`,
			"block exact\nname shop.example.com\naccess_log /l/80.log\nerror_log /var/log/nginx/error.log error\nproxy_pass http://127.0.0.1:3000"},
		"сосед с общим журналом закрыт на 503": {`server { listen 443 ssl; server_name shop.example.com; } server { listen 443 ssl; server_name b.test; return 503; }`,
			"block exact\nname shop.example.com\naccess_log /var/log/nginx/access.log\nerror_log /var/log/nginx/error.log error\ncommon /var/log/nginx/access.log"},
		"то же имя на 8443 и на 443": {`server { listen 8443 ssl; server_name shop.example.com; access_log /l/admin.log; } server { listen 443 ssl; server_name shop.example.com; access_log /l/a.log; error_log off; }`,
			"block exact\nname shop.example.com\naccess_log /l/a.log\nerror_log /usr/share/nginx/off error"},
		"на 443 чужая маска, а имя на 80": {`server { listen 80; server_name shop.example.com; access_log /l/80.log; } server { listen 443 ssl; server_name *.example.com; access_log /l/w.log; }`,
			"block wild\nname *.example.com\nalso shop.example.com\naccess_log /l/w.log\nerror_log /var/log/nginx/error.log error"},
		"имя есть только на 80, https принимает другой": {onlyPlain,
			"block plain\nname shop.example.com\nalso b.test\naccess_log /l/80.log\nerror_log /var/log/nginx/error.log error"},
		"общий журнал, иконка без журнала": {`access_log /l/all.log; server { listen 443 ssl; server_name shop.example.com; root /var/www/a; location = /favicon.ico { access_log off; } location = /50x.html { root /usr/share/nginx/html; } } server { listen 443 ssl; server_name b.test; location / { return 200; } }`,
			"block exact\nname shop.example.com\nroot /var/www/a\naccess_log /l/all.log\nerror_log /var/log/nginx/error.log error\ncommon /l/all.log"},
		"журнал с задержкой и в syslog": {`server { listen 443 ssl; server_name shop.example.com; access_log /l/a.log combined buffer=32k; access_log syslog:server=192.0.2.5; error_log /l/e.log crit; }`,
			"block exact\nname shop.example.com\naccess_log /l/a.log soft\naccess_log syslog:server=192.0.2.5\nerror_log /l/e.log crit"},
		"свой формат журнала": {`log_format  main escape=json  '$time_iso8601 $host "$request" $status '
    "\"$http_user_agent\" rt=$request_time"; access_log /l/a.log main; server { listen 443 ssl; server_name shop.example.com; }`,
			"block exact\nname shop.example.com\naccess_log /l/a.log main\nformat /l/a.log $time_iso8601 $host \"$request\" $status \"$http_user_agent\" rt=$request_time\nerror_log /var/log/nginx/error.log error"},
		"приложение по имени": {`upstream app { server 127.0.0.1:3000 weight=2; server 127.0.0.1:3009 down; server unix:/run/app.sock backup; } server { listen 443 ssl; server_name shop.example.com; location / { proxy_pass http://app/x; } }`,
			"block exact\nname shop.example.com\naccess_log /var/log/nginx/access.log\nerror_log /var/log/nginx/error.log error\nproxy_pass http://app/x\nup app 127.0.0.1:3000 unix:/run/app.sock"},
	} {
		t.Run(name, func(t *testing.T) {
			got := blockOf(t, site, "0", map[string]string{"/etc/nginx/nginx.conf": "http { include sites/*; }", "/etc/nginx/sites/a": c.conf}, "\x01inc /etc/nginx/sites/* /etc/nginx/sites/a\n")
			if got != c.want {
				t.Errorf("%s\nжду\n%s", got, c.want)
			}
		})
	}
	if got := blockOf(t, site, "2", map[string]string{"/etc/nginx/nginx.conf": "http { " + onlyPlain + " }"}, ""); !strings.HasPrefix(got, "block default\nname b.test\n") {
		t.Errorf("чужой сертификат показал блок по умолчанию, а назван %s", got)
	}
}

// localhost - это два адреса, и приложение на 0.0.0.0 слушает только один из них.
func TestWhyUp(t *testing.T) {
	_, code, _ := strings.Cut(whyScript, "\necho @@up\n")
	code, _, ok := strings.Cut(code, "\necho @@units")
	if !ok {
		t.Fatal("в скрипте нет раздела up")
	}
	out, err := runner.OutputStdin("", "sh", "-c", `S=; TO=; IPS=192.0.2.17; SOCKS='LISTEN 0 9 0.0.0.0:3000 0.0.0.0:*'
N='proxy_pass http://localhost:3000
proxy_pass http://app/x
up app 127.0.0.1:3000 192.0.2.40'
ER='e|1|1|1|1|0|x -> http://[::1]:3000/
e|1|1|1|1|0|no live upstreams -> http://localhost/'
`+code)
	if err != nil {
		t.Fatal(err)
	}
	want := "l|localhost:3000|-|listen||\ng|app|127.0.0.1:3000 192.0.2.40\nl|127.0.0.1:3000|-|listen||\nl|192.0.2.40:80|-|unknown||\nl|[::1]:3000|-|silent||\n"
	if out != want {
		t.Errorf("%s\nжду\n%s", out, want)
	}
}
