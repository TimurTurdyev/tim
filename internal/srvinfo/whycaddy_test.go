package srvinfo

import (
	"os"
	"slices"
	"strings"
	"testing"
)

func sample(t *testing.T, name string) string {
	t.Helper()
	b, err := os.ReadFile("testdata/" + name)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// Настройка - та, что Caddy 2.11 сохранил сам: семь сайтов на 443, по одному на 80 и 8443, handle_errors у одного из них.
func TestCaddyBlock(t *testing.T) {
	conf := sample(t, "caddy-autosave.json")
	for name, c := range map[string]struct {
		site, page, net string
		want            []string
		not             string
	}{
		"порт": {"one.example.com", "/", "0", []string{"#how files", "block exact", "name two.example.com", "proxy_pass http://127.0.0.1:3000", "access_log off", "error_log journal:caddy error", "src|журнал ошибок|muted"}, "root "},
		"свой журнал и сертификат": {"path.example.com", "/", "0", []string{"proxy_pass https://backend.example.net:443", "access_log /var/log/caddy/path.log caddy",
			`format /var/log/caddy/path.log $msec $remote_addr $status $host "$request" "$http_user_agent" "$http_referer" $request_time`, "ssl_certificate /etc/ssl/path.crt"}, "4000"},
		"страница по своему правилу":         {"path.example.com", "/api/x", "0", []string{"proxy_pass http://127.0.0.1:4000"}, "backend.example.net"},
		"файлы из другой папки":              {"path.example.com", "/static/x", "0", []string{"root /srv/static"}, "_pass"},
		"маска, внутри нее свое имя":         {"foo.wild.example.com", "/", "0", []string{"name foo.wild.example.com", "proxy_pass http://127.0.0.1:3100"}, "answer"},
		"маска, ответ из настройки":          {"bar.wild.example.com", "/", "0", []string{"block wild", "name *.wild.example.com", "answer 404"}, "_pass"},
		"PHP и имя сайта в пути":             {"env.example.com", "/", "0", []string{"fastcgi_pass 127.0.0.1:9000", "root /srv/env.example.com/public"}, "answer"},
		"сокет":                              {"inc.example.com", "/", "0", []string{"proxy_pass http://unix:/run/app/app.sock"}, "answer"},
		"адрес через DNS":                    {"dyn.example.com", "/", "0", []string{"proxy_pass http://app.internal:80"}, "answer"},
		"по https за него отдает общий блок": {"plain.example.com", "/", "0", []string{"#how unclear"}, "block"},
		"сайт на порту, куда не ходят":       {"port.example.com", "/", "0", []string{"#how unclear"}, "block"},
		"имени нет, есть общий блок":         {"none.example.com", "/", "0", []string{"block default", "name _"}, "answer"},
	} {
		t.Run(name, func(t *testing.T) {
			out := digest(t, "SITE="+c.site+" PAGE="+c.page+" NET="+c.net+" ERR=journal:caddy OUT=special caddy_block", conf)
			lines := strings.Split(out, "\n")
			for _, w := range c.want {
				if !slices.Contains(lines, w) {
					t.Errorf("нет строки %q", w)
				}
			}
			if strings.Contains(out, c.not) || strings.Contains(out, "SECRET") || strings.Contains(out, "$2a$") {
				t.Errorf("лишнее: %q", c.not)
			}
			if t.Failed() {
				t.Log(out)
			}
		})
	}
}

// Два имени в одном блоке - это два сайта с общим журналом. Код под условием - не ответ, а только возможность.
func TestCaddyShared(t *testing.T) {
	conf := sample(t, "caddy-shared.json")
	for site, want := range map[string][]string{
		"shop.example.com":  {"block exact", "common /var/log/caddy/sites.log", "perhaps 503", "proxy_pass http://127.0.0.1:3000"},
		"plain.example.com": {"block plain", "proxy_pass http://127.0.0.1:3002"},
	} {
		out := digest(t, "SITE="+site+" PAGE=/ NET=1 ERR=journal:caddy OUT=special caddy_block", conf)
		for _, w := range want {
			if !slices.Contains(strings.Split(out, "\n"), w) || strings.Contains(out, "answer") || strings.Contains(out, "3001") {
				t.Errorf("%s: жду %q\n%s", site, w, out)
			}
		}
	}
}

// Время вышло на чтении журнала службы: самого свежего в нем нет, и об этом должно быть сказано.
func TestJournalLate(t *testing.T) {
	out := digest(t, `TO="timeout 4"; NICE=; S=; NOW=$(date +%s); state() { echo ok; }; timeout() { shift; "$@"; return 124; }; journalctl() { echo "строк $8"; }; rd journal:caddy 8000`, "")
	if !strings.HasSuffix(out, "строк 10\n\n\x01late\n") {
		t.Errorf("%q", out)
	}
}

// Кавычки посетителя Caddy экранирует, и подделать время, сайт или код он не может.
func TestCaddyRequests(t *testing.T) {
	out := digest(t, "f=/var/log/caddy/shop.log caddy_requests", sample(t, "caddy-access.jsonl"))
	want := []string{
		`1798315630.000 127.0.0.1 200 logged.example.com "GET /ok?token=SECRETQ&a=1 HTTP/2.0" "curl/7.88.1" "-" 0.001`,
		`1798315631.000 127.0.0.1 500 logged.example.com "GET /500 HTTP/2.0" "curl/7.88.1" "-" 0.001`,
		`1798315640.000 127.0.0.1 499 logged.example.com "GET /hang HTTP/2.0" "curl/7.88.1" "-" 1.001`,
		`1798315636.000 127.0.0.1 200 logiso.example.com "GET /ok?token=SECRETQ&a=1 HTTP/2.0" "curl/7.88.1" "-" -`,
	}
	lines := strings.Split(strings.TrimSpace(strings.TrimPrefix(out, "@@nosudo\n")), "\n")
	if len(lines) != 12 || !slices.Equal(lines[:4], want) {
		t.Fatalf("строк %d\n%s", len(lines), out)
	}
	for _, l := range lines[4:] {
		if strings.Count(l, `"`) != 6 || !strings.HasPrefix(l, "1798316581.000 127.0.0.1 502 ") && !strings.HasPrefix(l, "1798316582.000 127.0.0.1 502 ") {
			t.Errorf("поля подделаны: %s", l)
		}
	}
	log := digest(t, `f=/var/log/caddy/shop.log COMMON=1 NOW=1798316590 FROM=1798300000 SITE=shop.example.com FMT='$msec $remote_addr $status $host "$request" "$http_user_agent" "$http_referer" $request_time'; caddy_requests | outages /var/log/caddy/shop.log`, sample(t, "caddy-access.jsonl"))
	if !strings.Contains(log, "log|/var/log/caddy/shop.log|12|0|1\n") {
		t.Errorf("журнал не прочитан:\n%s", log)
	}
	// 2.6.2 отвечает кодом 500 на имя файла, какого не бывает.
	failed := withText(sample(t, "caddy-access.jsonl"), `"uri":"/500"`)
	for uri, want := range map[string]int{"/500": 1, "/wp-config.php%00": 0, "/a/" + strings.Repeat("%d0", 256): 0, "/" + strings.Repeat("%d0", 255) + "?x=%00": 1} {
		if out := digest(t, "f=/var/log/caddy/shop.log caddy_requests", strings.Replace(failed, `"uri":"/500"`, `"uri":"`+uri+`"`, 1)); strings.Count(out, " 500 ") != want {
			t.Errorf("%.40s: %s", uri, out)
		}
	}
}

func TestCaddyFaults(t *testing.T) {
	log := sample(t, "caddy-errors.jsonl")
	ours := strings.ReplaceAll(log, `"User-Agent":["curl/7.88.1"]`, `"User-Agent":["Mozilla/5.0 (Macintosh) tim"],"Referer":["https://shop.example.com/?tim=k3xq7mabz2"]`)
	odd := sample(t, "caddy-odd.jsonl")
	const app = "|net/http: HTTP/1.x transport connection broken: bad Content-Length \"...\" -> http://127.0.0.1:3000"
	for name, c := range map[string]struct {
		call, log string
		want      []string
		not       string
	}{
		"чужие запросы": {"NOW=1798315500", log, []string{
			"e|1798315464|1798315464|1|0|0|dial tcp 127.0.0.1:3000: connect: connection refused -> http://127.0.0.1:3000",
			"e|1798315499|1798315499|1|0|0|read tcp 127.0.0.1:51324->127.0.0.1:3000: read: connection reset by peer -> http://127.0.0.1:3000",
			"e|1798315469|1798315469|1|0|0|aborting with incomplete response: reading: unexpected EOF -> http://127.0.0.1:3000"}, "|1|1|"},
		"слова приложения в ошибке Caddy не нужны": {"NOW=1798315500", log, []string{"e|1798315468|1798315468|1|0|0|net/http: HTTP/1.x transport connection broken: malformed HTTP status code -> http://127.0.0.1:3000"}, "not"},
		"наш запрос":                {"NOW=1798315500 PAGE=/reset", ours, []string{"e|1798315499|1798315499|1|1|0|read tcp 127.0.0.1:51324->127.0.0.1:3000: read: connection reset by peer -> http://127.0.0.1:3000"}, "reading: unexpected EOF|1|1|"},
		"наш, но код другой":        {"NOW=1798315500 PAGE=/reset CODE=504", ours, nil, "|1|0|read"},
		"сокет PHP":                 {"NOW=1798315500 SITE=php.example.com", ours, []string{"e|1798315484|1798315484|1|1|0|dialing backend: dial unix /run/php/php8.2-fpm.sock: connect: no such file or directory -> http://unix:/run/php/php8.2-fpm.sock"}, "SECRET"},
		"ошибка PHP":                {"NOW=1798317400 SITE=php.example.com CODE=500 PAGE='/fatal.php?token=SECRETQ' N='fastcgi_pass unix:/run/php/php8.2-fpm.sock'", ours, []string{"e|1798317381|1798317381|1|1|1|[error] PHP Fatal error:  Uncaught Error: Call to undefined function nofunc() in /var/www/php/public/fatal.php:1 -> http://unix:/run/php/php8.2-fpm.sock"}, "SECRET"},
		"текст директивы error":     {"NOW=1798315620 SITE=errdir.example.com CODE=503", ours, []string{"e|1798315609|1798315609|1|1|0|status 503 (caddyhttp.StaticError.ServeHTTP)"}, "purpose"},
		"подделки остались в своем": {"NOW=1798316600", log, []string{"e|1798316581|1798316581|4|0|0|dial tcp 127.0.0.1:3001: connect: connection refused -> http://127.0.0.1:3001"}, "evil"},
		"отказ после удачи":         {"NOW=1798317300", log, []string{"t|1798317200|1798317200|obtain|localhost:14001-dir|HTTP 429 urn:ietf:params:acme:error:rateLimited - too many certificates (5) already issued for this exact set of identifiers in the last 168h0m0s: see https://letsencrypt.org/docs/rate-limits/"}, "SECRET"},
		"наша ошибка рядом с чужой": {"NOW=1798326500", odd + strings.Replace(withText(odd, "bad Content"), "Mozilla/5.0 guest", "x (Macintosh) tim", 1) +
			strings.Replace(withText(odd, "bad Content"), "https://ref.example.com/x?token=S3cretRef", "https://shop.example.com/?tim=a1b2c3d4e5", 1) +
			strings.Replace(withText(odd, "bad Content"), "https://ref.example.com/x?token=S3cretRef", "https://shop.example.com/?tim=k3xq7mabz2", 1),
			[]string{"e|1798326461|1798326461|3|0|0" + app, "e|1798326461|1798326461|1|1|0" + app}, "S3cret"},
		"метка наша, а метод чужой":        {"NOW=1798315500 PAGE=/reset", strings.ReplaceAll(ours, `"method":"GET"`, `"method":"POST"`), []string{"e|1798315499|1798315499|1|0|0|read tcp 127.0.0.1:51324->127.0.0.1:3000: read: connection reset by peer -> http://127.0.0.1:3000"}, "|1|1|0|"},
		"испорченные запросы":              {"NOW=1798326900", odd, []string{"odd|3"}, "Ivan"},
		"отказ на свое имя, а не на маску": {"NOW=1798326700", odd, []string{"t|1798326651|1798326651|obtain|localhost:14001-dir|HTTP 429 urn:ietf:params:acme:error:rateLimited - too many certificates (5) already issued for this exact set of identifiers in the last 168h0m0s"}, "no solvers"},
		"за своим именем не ходил":         {"NOW=1798326700", withText(odd, "no solvers"), []string{"t|1798326651|1798326651|obtain|localhost:14001-dir|[*.example.com] solving challenges: *.example.com: no solvers available for remaining challenges (configured=[http-01 tls-alpn-01] offered=[dns-01] remaining=[dns-01]) (order=https://localhost:14001/order/1) (ca=https://localhost:14001/dir)"}, "429"},
		"удача после отказа":               {"NOW=1798317300", log + strings.ReplaceAll(withText(log, "obtained successfully"), "1798317113", "1798317250"), nil, "t|"},
	} {
		t.Run(name, func(t *testing.T) {
			out := digest(t, `N="proxy_pass http://127.0.0.1:3000"; ME="198.51.100.7 127.0.0.1"; MARK=k3xq7mabz2; FROM=1798300000; `+c.call+"; caddy_faults", c.log)
			lines := strings.Split(out, "\n")
			for _, w := range c.want {
				if !slices.Contains(lines, w) {
					t.Errorf("нет строки %q", w)
				}
			}
			if strings.Contains(out, c.not) {
				t.Errorf("лишнее: %q", c.not)
			}
			if t.Failed() {
				t.Log(out)
			}
		})
	}
}

func withText(log, with string) string {
	for l := range strings.Lines(log) {
		if strings.Contains(l, with) {
			return l
		}
	}
	return ""
}

func TestCaddyEmerg(t *testing.T) {
	const old, good = "1798315790.1 prod caddy[12]: ", `1798315791.2 prod caddy[12]: {"level":"info","ts":1798315791.2,"msg":"autosaved config (load with --resume flag)","file":"/var/lib/caddy/.config/caddy/autosave.json"}`
	for name, c := range map[string]struct{ on, log, want string }{
		"опечатка":                  {"", old + `{"level":"error","ts":1798315790.9484441,"msg":"adapting config using caddyfile: /etc/caddy/Caddyfile:2: unrecognized directive: reverse_proxi"}`, "n|1798315790|/etc/caddy/Caddyfile:2: unrecognized directive: reverse_proxi"},
		"в 2.6.2 простым текстом":   {"", old + "Error: loading initial config: loading new config: http app module: start: listening on :443: listen tcp :443: bind: address already in use", "n|1798315790|http app module: start: listening on :443: listen tcp :443: bind: address already in use"},
		"пароль на месте директивы": {"", old + "Error: adapting config using caddyfile: /etc/caddy/Caddyfile:2: unrecognized directive: S3cretPass", "n|1798315790|/etc/caddy/Caddyfile:2: unrecognized directive: ***"},
		"пароль в кавычках":         {"", old + `Error: adapting config using caddyfile: /etc/caddy/Caddyfile:2 - Syntax error: Unexpected token 'S3cretPass', expecting '}'`, "n|1798315790|/etc/caddy/Caddyfile:2 - Syntax error: Unexpected token '***', expecting '}'"},
		"работает с прежней":        {"1", old + `{"level":"error","ts":1798315783.6859784,"msg":"sending configuration to instance: caddy responded with error: HTTP 400: {\"error\":\"loading config: loading new config: loading tls app module: provision tls: loading certificates: open /etc/ssl/none.crt: no such file or directory\"}\n"}`, "r|1798315783|loading tls app module: provision tls: loading certificates: open /etc/ssl/none.crt: no such file or directory"},
		"удачу помнит systemd":      {`1; DONE="1798315795.1 prod systemd[1]: Reloaded caddy.service"`, old + "Error: adapting config using caddyfile: /etc/caddy/Caddyfile:2: unrecognized directive: reverse_proxi", ""},
		"удачу помнит сам файл":     {`1; SAVED=1798315795`, old + "Error: adapting config using caddyfile: /etc/caddy/Caddyfile:2: unrecognized directive: reverse_proxi", ""},
		"удача была раньше":         {`1; SAVED=1798315700`, old + "Error: adapting config using caddyfile: /etc/caddy/Caddyfile:2: unrecognized directive: reverse_proxi", "r|1798315790|/etc/caddy/Caddyfile:2: unrecognized directive: reverse_proxi"},
		"потом настройку принял":    {"1", good + "\n" + old + `{"level":"error","ts":1798315790.94,"msg":"adapting config using caddyfile: /etc/caddy/Caddyfile:2: unrecognized directive: reverse_proxi"}`, ""},
		"окружение службы":          {"", old + "CF_API_TOKEN=Error: loading S3cretToken\n" + old + "HOME=/var/lib/caddy", ""},
		"слова посетителя":          {"1", old + `{"level":"error","ts":1798315790.94,"logger":"http.log.error","msg":"EOF","request":{"headers":{"User-Agent":["x prod caddy[1]: Error: loading \"msg\":\"adapting config evil"]}}}`, ""},
	} {
		t.Run(name, func(t *testing.T) {
			out := digest(t, "TO=; S=; E=; ON="+c.on+`; journalctl() { case "$*" in *JOB_RESULT=done*) echo "$DONE";; *) cat;; esac; }; caddy_emerg`, c.log+"\n")
			if out = strings.TrimSpace(strings.TrimPrefix(out, "@@nosudo\n")); out != c.want {
				t.Errorf("%q, жду %q", out, c.want)
			}
		})
	}
}

func TestParseCaddy(t *testing.T) {
	w := ParseWhy("@@clock\n1798320000|+0500|1798000000\n@@web\nweb|caddy|yes|caddy\n443|listen|caddy\n@@conf\nconf|files\nblock exact\nname shop.example.com\nanswer 503\nperhaps 502\n@@errors\nesince|1798300000\nesince|1798310000\nhurt|3\nodd|2\n" +
		"t|1798319000|1798319900|obtain|acme-v02.api.letsencrypt.org-directory|HTTP 400 urn:ietf:params:acme:error:connection - 198.51.100.4: Fetching http://shop.example.com/.well-known/acme-challenge/S3cret: Timeout\n" +
		"e|1798319990|1798319990|1|1|1|[error] PHP Fatal error:  Uncaught App\\OrderException: visitor 198.51.100.88 S3cretPass in /var/www/shop/a.php:7 -> http://unix:/run/php/php8.2-fpm.sock\n" +
		"e|1798319991|1798319991|1|1|1|[error] PHP Fatal error:  Uncaught PDOException: SQLSTATE[HY000] [2002] S3cretHost refused in /var/www/shop/b.php:9 -> http://unix:/run/php/php8.2-fpm.sock\n" +
		"e|1798319992|1798319992|1|1|1|[error] S3cretPass for ivan@example.com -> http://unix:/run/php/php8.2-fpm.sock\n" +
		"@@units\ns|caddy.service|reloading|reload\nr|1798319000|/etc/caddy/Caddyfile:2: unrecognized directive: reverse_proxi\n" +
		"u|1798310000|start|caddy.service|\nu|1798310001|fail|caddy.service|exit-code\nu|1798310100|start|caddy.service|\n@@end\n")
	if w.SelfCode != "503" || w.Hurt != 3 || w.Refused.Renew || w.Refused.Last.Unix() != 1798319900 || w.Reload.Text == "" {
		t.Errorf("разобрано не то: %+v", w)
	}
	if !slices.Equal(w.SelfMaybe, []string{"502"}) || w.Odd != 2 || w.ErrorsSince.Unix() != 1798310000 {
		t.Errorf("разобрано не то: %v %d %v", w.SelfMaybe, w.Odd, w.ErrorsSince)
	}
	if w.Units["caddy.service"] != "active" || len(w.Events) != 2 || w.Events[0].Kind != Failed {
		t.Errorf("служба: %v %v", w.Units, w.Events)
	}
	var said []string
	for _, e := range w.Errors {
		said = append(said, e.Text)
	}
	want := []string{`PHP Fatal error:  Uncaught App\OrderException in /var/www/shop/a.php:7`, `PHP Fatal error:  Uncaught PDOException: SQLSTATE[HY000] [2002] in /var/www/shop/b.php:9`, "сообщение приложения"}
	if !slices.Equal(said, want) {
		t.Errorf("показали бы %q", said)
	}
	if s := w.Refused.Text; strings.Contains(s, "S3cret") || strings.Contains(s, "198.51.100") {
		t.Errorf("в отказе лишнее: %s", s)
	}
}
