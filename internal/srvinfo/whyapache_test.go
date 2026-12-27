package srvinfo

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"
)

const (
	apacheNow  = 1798316780 // Sat Dec 26 20:26:20 2026
	apacheVars = "WEB=apache; NOW=%d; FROM=$((NOW-86400)); OFF=+0000; ROOT=/var/www/shop/public; MARK=k3xq7mabz2; MIXED=; CORE=; PLOG=; BEGUN=; FAILS=; FALLS=; DOC=; INNER=; SOLO=; f=/l/error.log; N='fastcgi_pass unix:/run/php/php8.2-fpm.sock'; "
	fpmDown    = `[Sat Dec 26 20:26:18.379606 2026] [proxy:error] [pid 740:tid 773] (2)No such file or directory: AH02454: FCGI: attempt to connect to Unix domain socket /run/php/php8.2-fpm.sock (localhost:8000) failed
[Sat Dec 26 20:26:18.379618 2026] [proxy_fcgi:error] [pid 740:tid 773] [remote 192.0.2.9:53028] AH01079: failed to make connection to backend: localhost
`
	phpFatal = `[Sat Dec 26 20:26:18.075821 2026] [proxy_fcgi:error] [pid 740:tid 757] [remote 192.0.2.9:44670] AH01071: Got error 'PHP message: PHP Fatal error:  Uncaught Error: Call to undefined function nope() in /var/www/shop/public/a.php:1\nStack trace:\n#0 /var/www/shop/public/a.php(1): pay('S3cretPass')\n#1 {main}\n  thrown in /var/www/shop/public/a.php on line 1', referer: https://ref.example.com/x?q=S3cretKey
`
)

var tried = regexp.MustCompile(`(?m)^(?:e|p\|\d+)\|\d+\|\d+\|(\d+)\|(\d)\|(\d)\|(.*)$`)

// ours: те же записи, но от нашего запроса - в его referer метка.
func ours(log string) string {
	return regexp.MustCompile(`(?m)(\] \[(?:client|remote) .*|: \[(?:client|remote) .*?)(, referer: .*)?$`).ReplaceAllString(log, "$1, referer: https://shop.example.com/?tim=k3xq7mabz2")
}

// told: ошибки из ответа скрипта: "сколько наша приложение текст".
func told(out string) (list []string) {
	for _, m := range tried.FindAllStringSubmatch(out, -1) {
		list = append(list, strings.Join(m[1:], " "))
	}
	return slices.Sorted(slices.Values(list))
}

// В записях Apache нет ни сайта, ни страницы, есть только referer. Наша ошибка - с нашей меткой в нем.
func TestApacheFaults(t *testing.T) {
	t.Parallel()
	const nope = "[error] PHP Fatal error:  Uncaught Error: Call to undefined function nope() in /var/www/shop/public/a.php:1"
	const sock = "[proxy:error] (2)No such file or directory: AH02454: FCGI: attempt to connect to Unix domain socket /run/php/php8.2-fpm.sock (localhost:8000) failed -> fcgi://unix:/run/php/php8.2-fpm.sock"
	const past = "MARK=; PAST=1; WINS='1798316770-1798316779- ';"
	guest := func(s string) string { return strings.ReplaceAll(s, "192.0.2.9:", "192.0.2.30:") }
	piece := func(text string) string {
		head := "[Sat Dec 26 20:26:18.626627 2026] [proxy_fcgi:error] [pid 16325:tid 16375] [remote 192.0.2.9:43222] AH01071: Got error '"
		return head + text + "'\n"
	}
	for name, c := range map[string]struct {
		vars, log string
		want      []string
	}{
		"адрес клиента - в следующей записи потока": {"", ours(fpmDown) + guest(fpmDown), []string{"1 0 0 " + sock, "1 1 0 " + sock}},
		"FPM не успел": {"", ours(`[Sat Dec 26 20:26:18.085238 2026] [proxy_fcgi:error] [pid 15091:tid 15157] (70007)The timeout specified has expired: [client 192.0.2.9:49334] AH01075: Error dispatching request to : (polling)
`), []string{"1 1 0 [proxy_fcgi:error] (70007)The timeout specified has expired: AH01075: Error dispatching request to : (polling) -> fcgi://unix:/run/php/php8.2-fpm.sock"}},
		"приложение оборвало": {"", ours(`[Sat Dec 26 20:26:18.885740 2026] [proxy_http:error] [pid 2768:tid 2857] (104)Connection reset by peer: [client 192.0.2.9:45672] AH01102: error reading status line from remote server 127.0.0.1:3000
[Sat Dec 26 20:26:18.885784 2026] [proxy:error] [pid 2768:tid 2857] [client 192.0.2.9:45672] AH00898: Error reading from remote server returned by /app/none
`), []string{"1 1 0 [proxy_http:error] (104)Connection reset by peer: AH01102: error reading status line from remote server 127.0.0.1:3000 -> http://127.0.0.1:3000"}},
		"имени нет в DNS": {"", ours(`[Sat Dec 26 20:26:18.399072 2026] [proxy:error] [pid 2008:tid 2058] (EAI 2)Name or service not known: [remote 192.0.2.9:59016] AH00898: DNS lookup failure for: nohost.example.com returned by /index.php?key=S3cretKey
`), []string{"1 1 0 [proxy:error] (EAI 2)Name or service not known: AH00898: DNS lookup failure for: nohost.example.com"}},
		"трасса и referer отрезаны": {"", ours(phpFatal), []string{"1 1 1 " + nope}},
		"mod_php": {"", ours(`[Sat Dec 26 20:26:18.578212 2026] [php:error] [pid 8466:tid 8466] [client 192.0.2.9:55824] PHP Fatal error:  Allowed memory size of 16777216 bytes exhausted (tried to allocate 8388608 bytes) in /var/www/shop/public/mem.php on line 1
[Sat Dec 26 20:26:18.578212 2026] [php:error] [pid 8466:tid 8466] [client 192.0.2.30:55824] script '/var/www/shop/public/wp-login.php' not found or unable to stat
`), []string{"1 1 1 [error] PHP Fatal error:  Allowed memory size of 16777216 bytes exhausted (tried to allocate 8388608 bytes) in /var/www/shop/public/mem.php on line 1"}},
		"сообщение приложения рядом с падением": {"", ours(strings.Replace(phpFatal, "PHP message: ", "PHP message: app says hello; PHP message: ", 1)), []string{"1 1 1 [error] app says hello", "1 1 1 " + nope}},
		"запись разрезана посреди слова, между кусками - чужая": {"", piece("PHP message: "+strings.Repeat("m", 7990)+"; PHP mess") + guest(fpmDown) +
			ours(piece("age: PHP Fatal error:  Uncaught Error: Call to undefined function nope() in /var/www/shop/public/a.php:1\\nStack trace:\\n#0 {main}")),
			[]string{"1 0 0 " + sock, "1 1 1 [error] " + strings.Repeat("m", 252), "1 1 1 " + nope}},
		"сломан .htaccess": {"", ours(`[Sat Dec 26 20:26:18.469815 2026] [core:alert] [pid 5757:tid 5809] [remote 192.0.2.9:48580] /var/www/shop/public/.htaccess: Invalid command 'S3cretPass9', perhaps misspelled or defined by a module not included in the server configuration
`), []string{"1 1 0 [core:alert] /var/www/shop/public/.htaccess: Invalid command '***', perhaps misspelled or defined by a module not included in the server configuration"}},
		"ModSecurity": {"", ours(`[Sat Dec 26 20:26:18.230409 2026] [security2:error] [pid 16171:tid 16230] [client 192.0.2.9:44632] [client 192.0.2.9] ModSecurity: Access denied with code 403 (phase 2). String match "evil" at ARGS:x. [file "/etc/modsecurity/modsecurity.conf"] [line "241"] [id "1001"] [msg "Test rule"] [hostname "shop.example.com"] [uri "/"] [unique_id "azAhy3G13-R6kxMoqC2NigAAAEA"]
`) + `[Sat Dec 26 20:26:18.230409 2026] [security2:error] [pid 16171:tid 16230] [client 192.0.2.9:44632] [client 192.0.2.9] ModSecurity: Access denied with code 403 (phase 2). String match "evil" at ARGS:x. [id "1002"] [hostname "shop.example.com"] [uri "/"] [unique_id "azAhy3G13-R6kxMoqC2NigAAAEA"]
`, []string{`1 1 0 [security2:error] ModSecurity: Access denied with code 403 (phase 2) [id "1001"]`}},
		"чужие отказы и пароли - дело сканеров": {"", `[Sat Dec 26 20:26:18.850005 2026] [authz_core:error] [pid 5756:tid 5796] [remote 192.0.2.30:48686] AH01630: client denied by server configuration: /var/www/shop/public/.env
[Sat Dec 26 20:26:18.083290 2026] [ssl:warn] [pid 16511:tid 16511] AH01873: Init: Session Cache is not configured [hint: SSLSessionCache]
` + ours(`[Sat Dec 26 20:26:18.221945 2026] [auth_basic:error] [pid 5757:tid 5793] [remote 192.0.2.9:48764] AH01617: user ivan: authentication failure for "/": Password Mismatch
[Sat Dec 26 20:26:18.850005 2026] [authz_core:error] [pid 5756:tid 5796] [remote 192.0.2.9:48686] AH01630: client denied by server configuration: /var/www/shop/public/
`), []string{"1 1 0 [authz_core:error] AH01630: client denied by server configuration: /var/www/shop/public/"}},
		"файла нет: нужна только своя запись, и только когда спросили о пропаже": {"ASKED=1;", `[Sat Dec 26 20:26:18.350005 2026] [core:info] [pid 5756:tid 5796] [client 192.0.2.30:48686] AH00128: File does not exist: /var/www/shop/public/.env
` + ours(`[Sat Dec 26 20:26:18.850005 2026] [core:info] [pid 5756:tid 5796] [client 192.0.2.9:48686] AH00128: File does not exist: /var/www/shop/public/price.pdf
[Sat Dec 26 20:26:18.850105 2026] [cgid:error] [pid 5756:tid 5796] [client 192.0.2.9:48686] AH01264: stderr from /var/www/shop/cgi/x: script not found or unable to stat
[Sat Dec 26 20:26:18.850205 2026] [php:error] [pid 5756:tid 5756] [client 192.0.2.9:48686] script '/var/www/shop/public/old.php' not found or unable to stat
`), []string{"1 1 0 [cgid:error] AH01264: stderr from /var/www/shop/cgi/x: script not found or unable to stat", "1 1 0 [core:info] AH00128: File does not exist: /var/www/shop/public/price.pdf", "1 1 0 [php:error] script '/var/www/shop/public/old.php' not found or unable to stat"}},
		"а об ошибке 500 такие записи не говорят":                 {"", ours("[Sat Dec 26 20:26:18.850005 2026] [core:info] [pid 5756:tid 5796] [client 192.0.2.9:48686] AH00128: File does not exist: /var/www/shop/public/price.pdf\n"), nil},
		"с нашего адреса в ту же секунду открыли другую страницу": {"", phpFatal + ours(fpmDown), []string{"1 0 1 " + nope, "1 1 0 " + sock}},
		"отказал сам Apache, а потом упала страница ошибки":       {"", ours(fpmDown + phpFatal), []string{"1 1 0 " + sock, "1 1 2 " + nope}},
		"ошибку приложения заменяет страница на том же PHP":       {"DOC=/err.php;", ours(phpFatal), []string{"1 2 2 " + nope}},
		"пожаловалась сама страница ошибки":                       {"DOC=/a.php;", ours(phpFatal), []string{"1 0 1 " + nope}},
		"общий журнал, наша по метке":                             {"MIXED=' /l/error.log ';", ours(fpmDown), []string{"1 1 0 " + sock}},
		"общий журнал, папка сайта в тексте":                      {"MIXED=' /l/error.log ';", phpFatal, []string{"1 0 1 " + nope}},
		"общий журнал, папка соседа внутри нашей":                 {"MIXED=' /l/error.log '; ROOT=/var/www/shop; INNER=/var/www/shop/public;", phpFatal, nil},
		"общий журнал, сокет делят с соседями":                    {"MIXED=' /l/error.log ';", fpmDown, nil},
		"общий журнал, сокет только наш":                          {"MIXED=' /l/error.log '; SOLO=' unix:/run/php/php8.2-fpm.sock ';", fpmDown, []string{"1 0 0 " + sock}},
		// О прошлом метки нет. Посетитель ошибки не получал - запись не о сбое, а три строки одного соединения - одна ошибка.
		"прошлое: у посетителя все открывалось":         {past + "FALLS='b|192.0.2.30|1798316778';", phpFatal, nil},
		"прошлое: один запрос, три строки":              {past + "FALLS='b|192.0.2.9|1798316778';", phpFatal + phpFatal + phpFatal, []string{"1 0 1 " + nope}},
		"прошлое: открывал и другое":                    {past + "FALLS='b|192.0.2.9|1798316778\ng|192.0.2.9|1798316777';", phpFatal, []string{"1 2 1 " + nope}},
		"прошлое: открывал и другое, но отказал Apache": {past + "FALLS='b|192.0.2.9|1798316778\ng|192.0.2.9|1798316777';", fpmDown, []string{"1 0 0 " + sock}},
		"прошлое: на другой странице 404":               {past + "FALLS='b|192.0.2.9|1798316778\nn|192.0.2.9|1798316777';", phpFatal, []string{"1 0 1 " + nope}},
		"прошлое: посетителей больше, чем помним":       {past + "FALLS='o||1798316700';", phpFatal, []string{"1 2 1 " + nope}},
	} {
		t.Run(name, func(t *testing.T) {
			out := digest(t, fmt.Sprintf(apacheVars, apacheNow)+c.vars+" apache_faults", c.log)
			if got := told(out); !slices.Equal(got, slices.Sorted(slices.Values(c.want))) {
				t.Errorf("%s\nжду\n%s", strings.Join(got, "\n"), strings.Join(c.want, "\n"))
			}
			if strings.Contains(out, "S3cret") || strings.Contains(out, "192.0.2.") || strings.Contains(out, "k3xq7mabz2") {
				t.Errorf("лишнее: %s", out)
			}
		})
	}
}

// В журнале самого PHP нет ни клиента, ни страницы: свежее падение в папке сайта только похоже на наше. Пояс у журнала свой.
func TestApachePHP(t *testing.T) {
	log := `[26-Dec-2026 20:12:40 UTC] PHP Fatal error:  Maximum execution time of 1 second exceeded in /var/www/shop/public/time.php on line 1
[26-Dec-2026 20:26:18 UTC] PHP Warning:  mysqli_connect(): (HY000/2002): Connection refused in /var/www/shop/public/a.php on line 1
[26-Dec-2026 20:26:18 UTC] PHP Warning:  Undefined variable $S3cret in /var/www/shop/public/a.php on line 1
[26-Dec-2026 20:26:18 UTC] visitor 192.0.2.30 S3cret
[26-Dec-2026 20:26:18 UTC] PHP Fatal error:  Uncaught Error: Call to a member function query() on bool in /var/www/shop/public/a.php:1
Stack trace:
#0 /var/www/shop/public/a.php(3): pay('S3cret')
#1 {main}
  thrown in /var/www/shop/public/a.php on line 1
[26-Dec-2026 20:26:18 UTC] PHP Fatal error:  Uncaught Error: Call to undefined function x() in /var/www/blog/index.php:1
`
	want := []string{"1 0 1 [error] PHP Fatal error:  Maximum execution time of 1 second exceeded in /var/www/shop/public/time.php on line 1",
		"1 2 1 [error] PHP Fatal error:  Uncaught Error: Call to a member function query() on bool in /var/www/shop/public/a.php:1",
		"1 2 1 [error] PHP Warning:  mysqli_connect(): (HY000/2002): Connection refused in /var/www/shop/public/a.php on line 1"}
	out := digest(t, fmt.Sprintf(apacheVars, apacheNow)+"OFF=+0500; PLOG=$f; BEGUN=1798316778; FAILS='1798316778 '; apache_faults", log)
	if got := told(out); !slices.Equal(got, want) || strings.Contains(out, "S3cret") || strings.Contains(out, "192.0.2.") {
		t.Errorf("%s\nжду\n%s", out, strings.Join(want, "\n"))
	}
	if out = digest(t, fmt.Sprintf(apacheVars, apacheNow)+"PLOG=$f; BEGUN=1798316778; FAILS='1798316778 1798316779 '; apache_faults", log); strings.Contains(out, "|1|2|1|") {
		t.Errorf("ошибкой отвечала и другая страница, а запись одна: %s", out)
	}
	if out = digest(t, fmt.Sprintf(apacheVars, apacheNow)+"PLOG=$f; BEGUN=1798316778; FAILS='1798316778 '; OPENED='/b.php /a.php '; apache_faults", log); strings.Contains(out, "|1|2|1|") {
		t.Errorf("запись о странице, которую открывал кто-то другой: %s", out)
	}
}

// treeOf подает разбору настоящие файлы настроек. В ответе вместо временной папки снова /etc/apache2.
func treeOf(t *testing.T, files map[string]string) string {
	t.Helper()
	dir := t.TempDir()
	files["sbin/apache2"] = "#!/bin/sh\ncase $1 in -v) echo 'Server version: Apache/2.4.66 (Debian)';; -l) printf 'Compiled in modules:\\n  core.c\\n  mod_so.c\\n';; esac\n"
	for name, text := range files {
		if err := os.MkdirAll(filepath.Dir(filepath.Join(dir, name)), 0o755); err != nil {
			t.Fatal(err)
		}
		mode := os.FileMode(0o755)
		if strings.HasPrefix(name, "closed/") {
			mode = 0
		}
		if err := os.WriteFile(filepath.Join(dir, name), []byte(strings.ReplaceAll(text, "/etc/apache2", dir)), mode); err != nil {
			t.Fatal(err)
		}
	}
	out := digest(t, "getent() { case $* in *'ahosts shop.example.com') echo '192.0.2.17 STREAM';; esac; }; S=; TO=; WEB=apache; ADDR=192.0.2.17; PID=; W=; SOCKS=; NOW=$(date +%s); BIN="+dir+"/sbin/apache2; CMD=\"$BIN -d "+dir+" -k start\"; "+`apache_conf; echo; echo @@tree; echo "how $HOW"; printf '%s\n' "$N"; echo "https$HTTPS"; echo "mixed$MIXED"`, "")
	_, out, _ = strings.Cut(out, "@@tree\n")
	return strings.TrimSpace(strings.ReplaceAll(out, dir, "/etc/apache2"))
}

// Имя, которое стоит в VirtualHost вместо адреса, тоже подходит сайту, хотя в ServerName другое.
func TestApacheNamedAddress(t *testing.T) {
	got := treeOf(t, map[string]string{"apache2.conf": "Listen 443\n<VirtualHost 192.0.2.17:443>\nServerName a.test\n</VirtualHost>\n<VirtualHost shop.example.com:443>\nServerName b.test\n</VirtualHost>\n"})
	if !strings.HasPrefix(got, "how files\nblock exact\nname b.test\n") {
		t.Error(got)
	}
}

// Блок сайта Apache выбирает не так, как nginx: сначала по адресу, потом по порядку файлов, и маска раньше точного имени.
func TestApacheBlock(t *testing.T) {
	t.Parallel()
	const (
		main = "ServerRoot /etc/apache2\nErrorLog /l/error.log\nLoadModule ssl_module /m/mod_ssl.so\nListen 80\nListen 443\nInclude sites/*.conf\n"
		shop = "<VirtualHost *:443>\nServerName shop.example.com\nDocumentRoot /w/shop\nCustomLog /l/a.log combined\nErrorLog /l/e.log\n</VirtualHost>\n"
		own  = "how files\nblock exact\nname shop.example.com\nroot /w/shop\naccess_log /l/a.log combined\n"
	)
	for name, c := range map[string]struct {
		files map[string]string
		want  string // начало ответа, без строк "format"
	}{
		"маска в файле раньше точного имени": {map[string]string{"sites/a.conf": "<VirtualHost *:443>\nServerName all.test\nServerAlias *.example.com\nErrorLog /l/all.log\n</VirtualHost>\n", "sites/b.conf": shop},
			"how files\nblock wild\nname all.test\nname *.example.com\naccess_log off\nerror_log /l/all.log warn"},
		"имени нет: первый блок по порядку файлов": {map[string]string{"sites/b.conf": strings.Replace(shop, "shop.example.com", "b.test", 1), "sites/a.conf": "<VirtualHost *:443>\nServerName a.test\nErrorLog /l/first.log\n</VirtualHost>\n"},
			"how files\nblock default\nname a.test\naccess_log off\nerror_log /l/first.log warn"},
		"блок на самом адресе сильнее звездочки": {map[string]string{"sites/a.conf": shop, "sites/b.conf": "<VirtualHost 192.0.2.17:443>\nServerName b.test\nErrorLog /l/ip.log\n</VirtualHost>\n"},
			"how files\nblock default\nname b.test\naccess_log off\nerror_log /l/ip.log warn"},
		"выключенные куски, переменная и макрос": {map[string]string{"sites/a.conf": "Define L /l\n<IfModule !mod_ssl.c>\n<VirtualHost *:443>\nServerName shop.example.com\n</VirtualHost>\n</IfModule>\n<IfDefine NOPE>\nServerName x\n</IfDefine>\n" +
			"<Macro Site $n $d>\n<VirtualHost *:443>\nServerName $n\nDocumentRoot $d\nErrorLog ${L}/$n.log\n</VirtualHost>\n</Macro>\nUse Site shop.example.com /w/shop\n"},
			"how files\nblock exact\nname shop.example.com\nroot /w/shop\naccess_log off\nerror_log /l/shop.example.com.log warn"},
		"журнал ошибок общий с соседом": {map[string]string{"sites/a.conf": strings.Replace(shop, "ErrorLog /l/e.log\n", "", 1), "sites/b.conf": strings.Replace(strings.Replace(shop, "shop.example.com", "b.test", 1), "ErrorLog /l/e.log\n", "", 1)},
			own + "common /l/a.log\nerror_log /l/error.log warn\nhttps /l/a.log \nmixed /l/error.log"},
		"приложение за ProxyPass и PHP через сокет": {map[string]string{"sites/a.conf": strings.Replace(shop, "</V", "ProxyPass /.well-known !\nProxyPass / http://127.0.0.1:3000/ timeout=5\n<FilesMatch \\.php$>\nSetHandler \"proxy:unix:/run/php/a.sock|fcgi://localhost\"\n</FilesMatch>\n</V", 1)},
			own + "error_log /l/e.log warn\nproxy_pass http://127.0.0.1:3000\nfastcgi_pass unix:/run/php/a.sock"},
		"на 80 только перенаправление": {map[string]string{"sites/a.conf": "<VirtualHost *:80>\nServerName shop.example.com\nCustomLog /l/a.log combined\nRedirect permanent / https://shop.example.com/\n</VirtualHost>\n" + shop},
			own + "error_log /l/e.log warn"},
	} {
		t.Run(name, func(t *testing.T) {
			c.files["apache2.conf"] = main
			got := regexp.MustCompile(`(?m)^(?:format|cert) .*\n`).ReplaceAllString(treeOf(t, c.files), "")
			if !strings.HasPrefix(got+"\n", c.want+"\n") {
				t.Errorf("%s\nжду\n%s", got, c.want)
			}
		})
	}
	// Условие, которое не проверить: без сайтов внутри оно ничего не меняет.
	if got := treeOf(t, map[string]string{"apache2.conf": main + "<IfDirective SSLVHostSNIPolicy>\nSSLVHostSNIPolicy authonly\n</IfDirective>\n", "sites/a.conf": shop}); !strings.HasPrefix(got, "how files\nblock exact\n") {
		t.Errorf("условие без сайтов внутри: %s", got)
	}
	if got := treeOf(t, map[string]string{"apache2.conf": "<IfDirective Nope>\nInclude sites/*.conf\n</IfDirective>\n" + main, "sites/a.conf": shop}); !strings.HasPrefix(got, "how part\n") {
		t.Errorf("условие с сайтами внутри: %s", got)
	}
	// Файл не открыть: блок, который нашелся без него, может быть и не тем.
	got := treeOf(t, map[string]string{"apache2.conf": "Listen 443\nInclude closed/*.conf\nInclude sites/*.conf\n", "closed/a.conf": shop, "sites/b.conf": strings.Replace(shop, "shop.example.com", "b.test", 1)})
	if os.Getuid() != 0 && !strings.HasPrefix(got, "how part") {
		t.Errorf("закрытый файл не замечен: %s", got)
	}
}

// LogFormat переводится в строку log_format, и журнал дальше разбирается так же, как у nginx.
func TestApacheFormats(t *testing.T) {
	t.Parallel()
	for format, line := range map[string]string{
		`"%h %l %u %t \"%r\" %>s %b" common`:                                                                           `192.0.2.9 - - [26/Dec/2026:20:26:18 +0000] "GET / HTTP/1.1" 500 3`,
		`"%v:%p %h %l %u %t \"%r\" %>s %O \"%{Referer}i\" \"%{User-Agent}i\"" vhost_combined`:                          `shop.example.com:443 192.0.2.9 - - [26/Dec/2026:20:26:18 +0000] "GET / HTTP/1.1" 500 245 "-" "Mozilla/5.0 (Macintosh) tim"`,
		`"%{%Y-%m-%dT%H:%M:%S%z}t %a %{Host}i \"%r\" %>s %D \"%{User-Agent}i\"" iso`:                                   `2026-12-26T20:26:18+0000 192.0.2.9 shop.example.com "GET / HTTP/1.1" 500 113 "Mozilla/5.0 (Macintosh) tim"`,
		`"{\"t\":\"%{%s}t.%{msec_frac}t\",\"ip\":\"%a\",\"r\":\"%r\",\"s\":%>s,\"ua\":\"%{User-Agent}i\"}" json`:       `{"t":"1798316778.683","ip":"192.0.2.9","r":"GET / HTTP/1.1","s":500,"ua":"Mozilla/5.0 (Macintosh) tim"}`,
		`"{\"t\":\"%{%Y-%m-%dT%H:%M:%S%z}t\",\"ip\":\"%a\",\"u\":\"%U%q\",\"s\":%>s,\"ua\":\"%{User-Agent}i\"}" parts`: `{"t":"2026-12-26T20:26:18+0000","ip":"192.0.2.9","u":"/index.php","s":500,"ua":"Mozilla/5.0 (Macintosh) tim"}`,
	} {
		name := format[strings.LastIndex(format, " ")+1:]
		t.Run(name, func(t *testing.T) {
			tree := treeOf(t, map[string]string{"apache2.conf": "Listen 443\nLogFormat " + format + "\n<VirtualHost *:443>\nServerName shop.example.com\nCustomLog /l/a.log " + name + "\n</VirtualHost>\n"})
			_, fmtLine, ok := strings.Cut(tree, "\nformat /l/a.log ")
			if fmtLine, _, _ = strings.Cut(fmtLine, "\n"); !ok {
				t.Fatalf("формат не переведен: %s", tree)
			}
			out := digest(t, fmt.Sprintf("WEB=apache; NOW=%d; FROM=0; CODE=500; PAGE=/; VHOST=shop.example.com; echo; echo @@log; FMT='%s'; outages /l/a.log", apacheNow, fmtLine), line+"\n")
			w := ParseWhy(out + "\n@@end\n")
			if len(w.Logs) != 1 || !w.Logs[0].Readable() || !strings.Contains(out, "\nbad|") && !strings.Contains(out, "|1|0|") {
				t.Errorf("%s\n%s", fmtLine, out)
			}
			if strings.Contains(line, "tim\"") && !strings.Contains(out, "\nbegun|1798316778") {
				t.Errorf("наш запрос не узнан: %s\n%s", fmtLine, out)
			}
		})
	}
	// По HTTP/2 об одном запросе бывает две строки, вторая без единого байта. Ушедший посетитель - это 200 и 0 байт.
	log := `192.0.2.30 - - [26/Dec/2026:20:26:18 +0000] "GET / HTTP/2.0" 200 0
192.0.2.31 - - [26/Dec/2026:20:26:18 +0000] "GET / HTTP/2.0" 502 0
192.0.2.31 - - [26/Dec/2026:20:26:18 +0000] "GET / HTTP/2.0" 500 612
`
	out := digest(t, fmt.Sprintf("WEB=apache; NOW=%d; FROM=0; CODE=500; FMT='$remote_addr - $remote_user [$time_local] \"$request\" $status $apache_out'; outages /l/a.log", apacheNow), log)
	if !strings.Contains(out, "o|r|1798316778|1798316778|1|0|0|0|0|500:1 ") {
		t.Errorf("запросов с ошибкой был один: %s", out)
	}
}

// Почему Apache не запустился, говорит вторая строка записи, а о занятом порте и о сертификате - своя.
func TestApacheEmerg(t *testing.T) {
	line := func(who, text string) string {
		return "1798316700.123 srv.example.com " + who + "[11064]: " + text + "\n"
	}
	start := line("systemd", "Starting apache2.service - The Apache HTTP Server...")
	tail := line("apachectl", "Action 'start' failed.") + line("apachectl", "The Apache error log may have more information.") + line("systemd", "Failed to start apache2.service - The Apache HTTP Server.")
	for name, c := range map[string]struct{ journal, log, want string }{
		"ошибка в настройках": {start + line("apachectl", "AH00526: Syntax error on line 1 of /etc/apache2/conf-enabled/zz-start.conf:") + line("apachectl", "Invalid command 'Totaly', perhaps misspelled or defined by a module not included in the server configuration") + tail, "",
			"n|1798316700|AH00526: Syntax error on line 1 of /etc/apache2/conf-enabled/zz-start.conf: Invalid command 'Totaly', perhaps misspelled or defined by a module not included in the server configuration"},
		"вместо директивы кусок пароля": {start + line("apachectl", "AH00526: Syntax error on line 1 of /a.conf:") + line("apachectl", "Invalid command 'S3cretPass9', perhaps misspelled or defined by a module not included in the server configuration") + tail, "",
			"n|1798316700|AH00526: Syntax error on line 1 of /a.conf: Invalid command '***', perhaps misspelled or defined by a module not included in the server configuration"},
		"порт занят": {start + line("apachectl", "(98)Address already in use: AH00072: make_sock: could not bind to address 0.0.0.0:443") + line("apachectl", "no listening sockets available, shutting down") + line("apachectl", "AH00015: Unable to open logs") + tail, "",
			"n|1798316700|(98)Address already in use: AH00072: make_sock: could not bind to address 0.0.0.0:443"},
		"потом запустился": {start + line("apachectl", "AH00526: Syntax error on line 1 of /a.conf:") + line("apachectl", "Invalid command 'x'") + tail + start + line("systemd", "Started apache2.service - The Apache HTTP Server."), "", ""},
		"причина только в журнале ошибок": {start + tail, "[Sat Dec 26 20:24:58.403798 2026] [ssl:emerg] [pid 11360:tid 11360] AH02565: Certificate and private key shop.example.com:443:0 from /s/a.crt and /s/b.key do not match\n[Sat Dec 26 20:24:58.403798 2026] [ssl:emerg] [pid 11360:tid 11360] AH02311: Fatal error initialising mod_ssl, exiting. See /l/error.log for more information\n",
			"n|1798316698|[ssl:emerg] AH02565: Certificate and private key shop.example.com:443:0 from /s/a.crt and /s/b.key do not match"},
	} {
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			for file, text := range map[string]string{"journal": c.journal, "error.log": c.log} {
				if err := os.WriteFile(filepath.Join(dir, file), []byte(text), 0o600); err != nil {
					t.Fatal(err)
				}
			}
			_, got, _ := strings.Cut(digest(t, fmt.Sprintf("echo; echo @@tree; S=; TO=; said() { cat %[1]s/journal; }; J=said; UNIT=apache2; E=%[1]s/error.log; PLOG=; OFF=+0000; NOW=$(date +%%s); FROM=0; apache_emerg", dir), ""), "@@tree\n")
			if got = strings.TrimSpace(got); got != c.want {
				t.Errorf("%s\nжду\n%s", got, c.want)
			}
		})
	}
}

// Слова приложения, посетителя и чужих настроек бывают любыми: остаются только известные сообщения PHP и Apache.
func TestHushed(t *testing.T) {
	const head, fatal = "[error] ", "[error] PHP Fatal error:  Uncaught "
	const invalid = ", perhaps misspelled or defined by a module not included in the server configuration"
	for in, want := range map[string]string{
		"1|" + fatal + "Exception: card of Ivan declined in /w/a.php:1":                                                                fatal + "Exception: *** in /w/a.php:1",
		"1|" + fatal + "App\\Oops: see /w/b.php in /tmp, Ivan in /w/a.php:1":                                                           fatal + "App\\Oops: *** in /w/a.php:1",
		"1|" + fatal + "UnhandledMatchError: Unhandled match case 'Ivan' in /w/a.php:1":                                                fatal + "UnhandledMatchError: *** in /w/a.php:1",
		"1|" + fatal + "RuntimeException: Ivan":                                                                                        fatal + "RuntimeException: ***",
		"1|" + fatal + "Error: Call to undefined function nope() in /w/a.php:1":                                                        fatal + "Error: Call to undefined function nope() in /w/a.php:1",
		"1|" + fatal + "PDOException: SQLSTATE[HY000] [2002] Connection refused in /w/a.php:1":                                         fatal + "PDOException: SQLSTATE[HY000] [2002] Connection refused in /w/a.php:1",
		"1|" + fatal + "PDOException: SQLSTATE[23000]: Integrity constraint violation: 1062 Duplicate entry 'ivan' in /w/a.php:1":      fatal + "PDOException: SQLSTATE[23000]: Integrity constraint violation: 1062 *** in /w/a.php:1",
		"1|" + fatal + "App\\ApiException: cURL error 6: Could not resolve host x in /w/a.php:1":                                       fatal + "App\\ApiException: cURL error 6: Could not resolve host x in /w/a.php:1",
		"1|" + fatal + "App\\ApiException: Ivan and cURL error 28: Operation timed out after Ivan in /w/a.php:1":                       fatal + "App\\ApiException: *** cURL error 28: Operation timed out *** in /w/a.php:1",
		"1|" + fatal + "UnexpectedValueException: The stream or file \"/l/x.log\" could not be opened":                                 fatal + "UnexpectedValueException: The stream or file \"/l/x.log\" could not be opened",
		"1|" + head + "PHP Fatal error:  card of Ivan declined in /srv/my shop/a.php on line 7":                                        head + "PHP Fatal error:  *** in /srv/my shop/a.php on line 7",
		"1|" + head + "PHP Warning:  mysqli_connect(): (HY000/1045): Access denied for user 'ivan'@'db' (using password: YES) in /w/a": head + "PHP Warning:  mysqli_connect(): (HY000/1045): Access denied for user *** (using password: YES) ***",
		"1|" + head + "order of Ivan": head + "***",
		"0|[proxy:error] (111)Connection refused: AH00957: http: attempt to connect to 127.0.0.1:3000 (127.0.0.1:3000) failed":                        "[proxy:error] (111)Connection refused: AH00957: http: attempt to connect to 127.0.0.1:3000 (127.0.0.1:3000) failed",
		"0|[http:error] AH02430: Response header 'Set-Cookie' value of 'sid=Ivan; it's' contains invalid characters, aborting request":                "[http:error] AH02430: Response header *** contains invalid characters, aborting request",
		"0|[access_compat:error] AH01797: client denied by server configuration: /w/shop":                                                             "[access_compat:error] AH01797: client denied by server configuration: /w/shop",
		"0|[auth_digest:error] (2)No such file or directory: AH01794: user Ivan: password mismatch: /":                                                "[auth_digest:error] (2)No such file or directory: AH01794: ***",
		"0|[proxy_http:error] AH01114: HTTP: failed to make connection to backend: ivan.example.net":                                                  "[proxy_http:error] AH01114: ***",
		"0|[core:alert] /w/.htaccess: Invalid command '***'" + invalid:                                                                                "[core:alert] /w/.htaccess: Invalid command '***'" + invalid,
		"0|[core:alert] /w/.htaccess: RewriteCond: bad flag delimiters Ivan":                                                                          "[core:alert] /w/.htaccess: RewriteCond: ***",
		"n|AH00526: Syntax error on line 1 of /a.conf: Invalid command 'Totaly'" + invalid:                                                            "AH00526: Syntax error on line 1 of /a.conf: Invalid command 'Totaly'" + invalid,
		"n|AH00526: Syntax error on line 1 of /a.conf: ProxyPass ProxyPassMatch unknown key Ivan=1":                                                   "AH00526: Syntax error on line 1 of /a.conf: ProxyPass ***",
		"n|AH00526: Syntax error on line 1 of /a.conf: SSLCertificateFile: file '/s/a.crt' does not exist or is empty":                                "AH00526: Syntax error on line 1 of /a.conf: SSLCertificateFile: file '/s/a.crt' does not exist or is empty",
		"n|apache2: Syntax error on line 2 of /a.conf: Syntax error on line 1 of /b.conf: </VirtualHost> without matching <VirtualHost> section Ivan": "apache2: Syntax error on line 2 of /a.conf: Syntax error on line 1 of /b.conf: ***",
		"n|(98)Address already in use: AH00072: make_sock: could not bind to address 0.0.0.0:443":                                                     "(98)Address already in use: AH00072: make_sock: could not bind to address 0.0.0.0:443",
		"n|Ivan said no": "***",
	} {
		w, got := Why{Web: Apache, Root: "/srv/my shop", Units: map[string]string{}}, ""
		if kind, text, _ := strings.Cut(in, "|"); kind == "n" {
			w.units([]string{"n|1|" + text})
			got = w.Emerg.Text
		} else {
			e, _ := w.failure("e|1|1|1|1|" + in)
			got = e.Text
		}
		if got != want {
			t.Errorf("%s ->\n%q, жду\n%q", in, got, want)
		}
	}
}

// Время ответа Apache пишет в микросекундах, миллисекундах или целых секундах.
func TestApacheTook(t *testing.T) {
	t.Parallel()
	for field, c := range map[string]struct {
		slow, quick, tim string
		took             time.Duration
	}{
		"%D":            {"2500000", "90000", "3200000", 3200 * time.Millisecond},
		"rt=%{ms}T":     {"rt=2500", "rt=90", "rt=3200", 3200 * time.Millisecond},
		"%T/%D":         {"2/2500000", "0/90000", "3/3200000", 0},
		"%T":            {"2", "0", "3", 0}, // целые секунды: 1 - это и почти 2
		"%{s}T %{us}T":  {"2 2500000", "0 90000", "3 3200000", 3200 * time.Millisecond},
		`\"%{us}T\" %I`: {`"2500000" 300`, `"90000" 300`, `"3200000" 300`, 3200 * time.Millisecond},
	} {
		tree := treeOf(t, map[string]string{"apache2.conf": "Listen 443\nLogFormat \"%h %l %u %t \\\"%r\\\" %>s %O \\\"%{User-Agent}i\\\" " + field + "\" took\n<VirtualHost *:443>\nServerName shop.example.com\nCustomLog /l/a.log took\n</VirtualHost>\n"})
		_, format, _ := strings.Cut(tree, "\nformat /l/a.log ")
		format, _, _ = strings.Cut(format, "\n")
		log := ""
		add := func(ago, ip int, page, agent, took string) {
			log += fmt.Sprintf("192.0.2.%d - - [%s] \"GET %s HTTP/1.1\" 200 245 \"%s\" %s\n", ip, stampAgo(ago), page, agent, took)
		}
		for i := range 40 {
			took := c.quick
			if i >= 25 {
				took = c.slow
			}
			add(4000-i*100, 20+i%4, "/lag.php", "Mozilla/5.0 guest", took)
		}
		add(2, 9, "/lag.php", "Mozilla/5.0 (Macintosh) tim", c.tim)
		out := digest(t, `echo; echo @@log; WEB=apache; SLOW=1.2; CODE=200; PAGE=/lag.php; FMT='`+format+`'; outages /a.log`, log)
		w := ParseWhy(out + "\n@@end\n")
		if len(w.Logs) != 1 || !w.Logs[0].Timed || w.Logs[0].OwnTook != c.took {
			t.Errorf("%s: время ответа не прочитано: %s\n%s", field, format, out)
			continue
		}
		if o := w.Logs[0].Outages; len(o) == 0 || o[0].Bad != 15 || whyNow-int(o[0].From.Unix()) != 1500 {
			t.Errorf("%s: медленная %+v; жду 15 раз и 1500 с назад", field, o)
		}
		if s := w.Logs[0].Slow; len(s) != 1 || s[0].Page != "/lag.php" || s[0].Slow != 15 {
			t.Errorf("%s: медленные страницы %+v", field, s)
		}
	}
}
