package srvinfo

import (
	"fmt"
	"strings"
	"testing"
	"time"
)

// История страницы, которой нет: регистр и расширение важны, чужие 404 не в счет, а чужие адреса и параметры наружу не идут.
func TestWhyMissed(t *testing.T) {
	line := func(ago, client, code int, url, from string) string {
		return fmt.Sprintf("192.0.2.%d - - [%s] \"GET %s HTTP/2.0\" %d 5 \"%s\" \"Mozilla/5.0 guest\"\n", client, stampAgo(ago), url, code, from)
	}
	const own, foreign = "https://shop.example.com/catalog?user=ivan", "https://news.example.net/post/7?utm=ivan"
	log := line(9000, 30, 200, "/", "-") + line(8000, 31, 200, "/Price.pdf?v=1", "-") + line(7000, 32, 304, "/Price.pdf", "-")
	for i := range 4 {
		log += line(6000-i, 40+i, 404, "/Price.pdf", own) + line(5000-i, 50+i, 404, "/Price.pdf?x=ivan", foreign) + line(4500-i, 60, 404, "/.env", "-") + line(4400-i, 61, 404, "/price.pdf", "-")
	}
	log += line(4000, 70, 404, "/Price.pdf", "https://shop.example.com/lone?key=ivan") + strings.Replace(line(2, 9, 404, "/Price.pdf", "-"), "Mozilla/5.0 guest", "Mozilla/5.0 (Macintosh) tim", 1)
	out := digest(t, "echo; echo @@log; CODE=404; PAGE=/Price.pdf; outages /a.log", log)
	if strings.Contains(out, "ivan") || strings.Contains(out, "lone") {
		t.Errorf("личное вышло наружу:\n%s", out)
	}
	l := ParseWhy(out + "\n@@end\n").Logs[0]
	ago := func(s int) time.Time { return time.Unix(int64(whyNow-s), 0) }
	if !l.PageSince.Equal(ago(9000)) || l.PageAsked != 11 || !l.OwnHit.Equal(ago(2)) {
		t.Errorf("журнал с %s, страницу открывали %d раз, наш запрос %s", l.PageSince, l.PageAsked, l.OwnHit)
	}
	if len(l.Outages) != 1 || !l.Outages[0].Before.Equal(ago(7000)) || !l.Outages[0].From.Equal(ago(6000)) || l.Outages[0].Bad != 9 {
		t.Errorf("пропажа %+v", l.Outages)
	}
	if fmt.Sprint(l.Links) != "[{ news.example.net 4} {/catalog  4}]" {
		t.Errorf("откуда приходят: %+v", l.Links)
	}
}

// Какой location отвечает за адрес и чем кончается путь.
func TestWhyPlace(t *testing.T) {
	const conf = `http { index main.html; server { listen 443 ssl; server_name shop.example.com; root /srv/shop/public; index index.php;
  location / { try_files $uri $uri/ /index.php?$query_string; }
  location ~ \.php(/|$) { try_files $fastcgi_script_name =404; fastcgi_pass unix:/run/php.sock; }
  location ~ /\.(?!well-known).* { deny all; }
  location ~ ^/(?!(ru|en)/)[a-z]+(?<!s)\.pdf$ { return 404; }
  location ~* \.(css|js)$ { access_log off; log_not_found off; }
  location /files/ { alias /srv/files; }
  location /old/ { return 404; }
  location /docs/ { try_files $uri =404; if ($arg_x) { return 404; } location ~ ^/docs/in/ { internal; } }
  location /api { try_files $uri @app; }
  location @app { proxy_pass http://127.0.0.1:3000; }
  location /go { rewrite ^/go/(.*)$ /x/$1 last; }
  location /lazy { error_page 404 = /index.php; root /srv/lazy; }
  location ~ ^/v2/[\w-]+$ { proxy_pass http://127.0.0.1:3000; }
  location ~* "\.[0-9a-f]{8,}\.(css|js)$" { return 404; }
  location /users/ { rewrite ^/users/([\w-]+)$ /index.php?id=$1 last; if ($bad) { return 403; } if ($arg_y) { return 405; } return 404; }
  location /named/ { error_page 404 = @app; return 404; }
  location /muted/ { error_page 404 /index.php?q=$uri; }
  location /pretty/ { error_page 404 /404.php; }
  location /lua/ { content_by_lua_file x.lua; }
  location /spa/ { try_files $uri /spa/index.html =404; }
  location /shop/ { if (!-e $request_filename) { rewrite ^/shop/(.*)$ /index.php?r=$1 last; } }
  location /bots/ { if ($http_user_agent ~ bot) { rewrite ^ /index.php last; } }
  location = /inner.php { internal; }
} }`
	plan := blockOf(t, "shop.example.com", "0; CODE=404", map[string]string{"/etc/nginx/nginx.conf": conf}, "")
	for page, want := range map[string]string{
		"/about":             `php|/srv/shop/public/index.php|/srv/shop/public||index.php|s|||~ \.php(/|$)`,
		"/a.css":             `file|/srv/shop/public/a.css|/srv/shop/public||index.php|ae|||~* \.(css|js)$`,
		"/files/a.pdf":       `file|/srv/filesa.pdf|/srv/shop/public|/srv/files|index.php||||/files/`,
		"/old/page":          `return|404|/srv/shop/public||index.php||||/old/`,
		"/docs/a":            `try|/srv/shop/public/docs/a|/srv/shop/public||index.php|| 404||/docs/`,
		"/docs/in/a":         `internal||/srv/shop/public||index.php||||~ ^/docs/in/`,
		"/api/users?a=1":     `proxy||/srv/shop/public||index.php||||@app`,
		"/go/there":          `?||/srv/shop/public||index.php||||`,
		"/lazy/x":            `page|/srv/lazy/lazy/x|/srv/lazy||index.php|||=/index.php|/lazy`,
		"/v2/user-list":      `proxy||/srv/shop/public||index.php||||~ ^/v2/[\w-]+$`,
		"/x.0a1b2c3d.js":     `file|/srv/shop/public/x.0a1b2c3d.js|/srv/shop/public||index.php|ae|||~* \.(css|js)$`,
		"/users/ivan-7":      `php|/srv/shop/public/index.php|/srv/shop/public||index.php|s| 403 405||~ \.php(/|$)`,
		"/users/a/b":         `return|404|/srv/shop/public||index.php|| 403 405||/users/`,
		"/named/x":           `page|404|/srv/shop/public||index.php|||=@app|/named/`,
		"/muted/x":           `kept|/srv/shop/public/muted/x|/srv/shop/public||index.php|||/index.php|/muted/`,
		"/pretty/x":          `file|/srv/shop/public/pretty/x|/srv/shop/public||index.php|||/404.php|/pretty/`,
		"/lua/x":             `?||/srv/shop/public||index.php||||`,
		"/spa/profile":       `try|/srv/shop/public/spa/index.html|/srv/shop/public||index.php||||/spa/`,
		"/shop/a":            `php|/srv/shop/public/index.php|/srv/shop/public||index.php|s|||~ \.php(/|$)`,
		"/bots/a":            `?||/srv/shop/public||index.php||||`,
		"/index.php/catalog": `php|/srv/shop/public/index.php|/srv/shop/public||index.php|s|||~ \.php(/|$)`,
		"/.env":              `?||/srv/shop/public||index.php||||`,
		"/price.pdf":         `?||/srv/shop/public||index.php||||`,
		"/price2.pdf":        `php|/srv/shop/public/index.php|/srv/shop/public||index.php|s|||~ \.php(/|$)`,
		"/inner.php":         `internal||/srv/shop/public||index.php||||= /inner.php`,
		"/inner.php 2":       `file|/srv/shop/public/inner.php|/srv/shop/public||index.php||||= /inner.php`,
	} {
		page, _, _ = strings.Cut(page, "?")
		if got := strings.TrimSpace(strings.TrimPrefix(digest(t, "CODE=404; trace "+page, plan+"\n"), "@@nosudo\n")); got != "loc|"+want {
			t.Errorf("%s: %s\nжду loc|%s", page, got, want)
		}
	}
}

// Имена не латиницей Apache пишет в журнал байтами, а обратная черта в них бывает и своя.
func TestApacheBytes(t *testing.T) {
	for in, want := range map[string]string{
		`/srv/shop/\xd0\xbf\xD1\x80/a b.html`: "/srv/shop/пр/a b.html",
		`/srv/a\\b\nc 100%`:                   `/srv/a\\b\nc 100%`,
	} {
		if got := strings.TrimSpace(strings.TrimPrefix(digest(t, "bytes '"+in+"'", ""), "@@nosudo\n")); got != want {
			t.Errorf("%s: %q, жду %q", in, got, want)
		}
	}
}
