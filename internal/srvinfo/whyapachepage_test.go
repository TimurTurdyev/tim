package srvinfo

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const (
	wordpress = `<IfModule mod_rewrite.c>
RewriteEngine On
RewriteBase /
RewriteRule ^index\.php$ - [L]
RewriteCond %{REQUEST_FILENAME} !-f
RewriteCond %{REQUEST_FILENAME} !-d
RewriteRule . /index.php [L]
</IfModule>
`
	symfony = `DirectoryIndex index.php
RewriteEngine On
RewriteCond %{REQUEST_URI}::$0 ^(/.+)/(.*)::\2$
RewriteRule .* - [E=BASE:%1]
RewriteCond %{ENV:REDIRECT_STATUS} =""
RewriteRule ^index\.php(?:/(.*)|$) %{ENV:BASE}/$1 [R=301,L]
RewriteCond %{REQUEST_FILENAME} !-f
RewriteRule ^ %{ENV:BASE}/index.php [L]
`
)

// gone: чем кончается адрес page, если на диске лежат files, а настройка сайта - conf. Папку сайта в ответе заменяет /w.
func gone(t *testing.T, conf, page string, code int, files map[string]string) string {
	t.Helper()
	return walked(t, conf, page, fmt.Sprintf("CODE=%d", code), `printf '%s\n' "$N" | grep '^loc|\|^rule|\|^front|\|^spare|'`, files)
}

// walked: то же, но что задать до разбора и что напечатать после, решает вызов.
func walked(t *testing.T, conf, page, set, show string, files map[string]string) string {
	t.Helper()
	w, etc := t.TempDir(), t.TempDir()
	if real, err := filepath.EvalSymlinks(w); err == nil {
		w = real
	}
	files["apache2.conf"] = "LoadModule alias_module /m/mod_alias.so\nLoadModule dir_module /m/mod_dir.so\nListen 443\nErrorLog /l/error.log\n<Directory />\nAllowOverride None\nRequire all denied\n</Directory>\n" +
		"<FilesMatch \\.php$>\nSetHandler \"proxy:unix:/run/php.sock|fcgi://localhost\"\n</FilesMatch>\n" + conf
	files["sbin/apache2"] = "#!/bin/sh\ncase $1 in -v) echo 'Server version: Apache/2.4.66 (Debian)';; -l) printf 'Compiled in modules:\\n  core.c\\n  mod_so.c\\n';; esac\n"
	for name, text := range files {
		at := filepath.Join(etc, name)
		if s, ok := strings.CutPrefix(name, "/w/"); ok {
			at = filepath.Join(w, s)
		}
		if err := os.MkdirAll(filepath.Dir(at), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(at, []byte(strings.ReplaceAll(text, "/w/", w+"/")), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	out := digest(t, fmt.Sprintf("S=; TO=; NICE=; WEB=apache; ADDR=192.0.2.17; PID=; W=; SOCKS=; %s; PAGE='%s'; BIN=%s/sbin/apache2; NOW=$(date +%%s); CMD=\"$BIN -d %s -k start\"; apache_conf; echo; echo @@tree; %s", set, page, etc, etc, show), "")
	_, out, _ = strings.Cut(out, "@@tree\n")
	return strings.TrimSpace(strings.ReplaceAll(out, w+"/", "/w/"))
}

// Чем кончается адрес в Apache: правила сервера, папок и .htaccess. Все ответы сверены с настоящим Apache.
func TestApachePlace(t *testing.T) {
	t.Parallel()
	const rewrite = "LoadModule rewrite_module /m/mod_rewrite.so\n"
	site := func(override, more string) string {
		return "<VirtualHost *:443>\nServerName shop.example.com\nDocumentRoot /w/public\n<Directory /w/public>\nAllowOverride " + override + "\nRequire all granted\n</Directory>\n" + more + "</VirtualHost>\n"
	}
	const php, file, tail = "loc|php|/w/public/index.php|/w/public||", "loc|file|/w/public", "|/w/public||index.html|e|||"
	for name, c := range map[string]struct {
		conf, page string
		code       int
		files      map[string]string
		want       string
	}{
		"WordPress": {rewrite + site("All", ""), "/about/us?x=1", 404, map[string]string{"/w/public/.htaccess": wordpress}, php + "index.html||||"},
		"есть только картинка": {rewrite + site("All", ""), "/a%20b/logo.png", 404, map[string]string{"/w/public/.htaccess": strings.Replace(wordpress, "RewriteRule . ", `RewriteRule !\.png$ `, 1)},
			file + "/a b/logo.png" + tail + "\nfront|rules|/w/public/.htaccess"},
		"AllowOverride None": {rewrite + site("None", ""), "/about", 404, map[string]string{"/w/public/.htaccess": wordpress},
			file + "/about" + tail + "\nfront| override|/w/public/.htaccess"},
		"mod_rewrite не включен": {site("All", ""), "/about", 404, map[string]string{"/w/public/.htaccess": wordpress},
			file + "/about" + tail + "\nfront| module|/w/public/.htaccess"},
		"нет ни модуля, ни разрешения": {site("None", ""), "/about", 404, map[string]string{"/w/public/.htaccess": wordpress},
			file + "/about" + tail + "\nfront| override module|/w/public/.htaccess"},
		"RewriteEngine забыли": {rewrite + site("All", ""), "/about", 404, map[string]string{"/w/public/.htaccess": strings.Replace(wordpress, "RewriteEngine On\n", "", 1)},
			file + "/about" + tail + "\nfront| engine|/w/public/.htaccess"},
		"RewriteEngine включен в самой настройке": {rewrite + site("All", "RewriteEngine On\n"), "/about", 404, map[string]string{"/w/public/.htaccess": strings.Replace(wordpress, "RewriteEngine On\n", "", 1)}, php + "index.html||||"},
		"RewriteBase папки выше не действует": {rewrite + site("All", "ProxyPass /css !\nProxyPass / http://127.0.0.1:3000/\n"), "/css/b.css", 404,
			map[string]string{"/w/public/.htaccess": "RewriteEngine On\nRewriteBase /docs\nRewriteRule ^x$ y\n", "/w/public/css/.htaccess": "RewriteRule .* index.php [L]\n"}, "loc|php|/w/public/css/index.php|/w/public||index.html||||"},
		"с пробелом правила не сработали бы": {rewrite + site("None", ""), "/a%20b/c", 404, map[string]string{"/w/public/.htaccess": "RewriteEngine On\nRewriteRule ^(.*)$ index.php?url=$1 [QSA,L]\n"}, file + "/a b/c" + tail},
		".htaccess пропал, а копия рядом": {rewrite + site("All", ""), "/about", 404, map[string]string{"/w/public/htaccess.txt": wordpress},
			file + "/about" + tail + "\nfront|none|/w/public/.htaccess\nspare|htaccess.txt"},
		"в .htaccess нет таких правил": {rewrite + site("All", ""), "/about", 404, map[string]string{"/w/public/.htaccess": "Options -Indexes\n"},
			file + "/about" + tail + "\nfront|rules|/w/public/.htaccess"},
		"Symfony":           {rewrite + site("All", ""), "/about/us", 404, map[string]string{"/w/public/.htaccess": symfony}, php + "index.php||||"},
		"FallbackResource":  {site("All", "FallbackResource /index.php\n"), "/about", 404, map[string]string{}, php + "index.html||||"},
		"правило с [G]":     {rewrite + site("All", ""), "/old/x", 410, map[string]string{"/w/public/.htaccess": "RewriteEngine On\nRewriteRule ^old/ - [G]\n"}, "loc|return|410|/w/public||index.html||||\nrule|/w/public/.htaccess|RewriteRule ^old/ - [G]"},
		"Redirect gone":     {site("All", "Redirect gone /old\n"), "/old/x", 410, map[string]string{}, "loc|return|410|/w/public||index.html||||\nrule||Redirect gone /old"},
		"код другой":        {site("All", "Redirect gone /old\n"), "/old/x", 404, map[string]string{}, "loc|?||/w/public||||||"},
		"ProxyPass":         {site("All", "ProxyPass /api/in !\nProxyPass /api http://127.0.0.1:3000\n"), "/api/v1", 404, map[string]string{}, "loc|proxy||/w/public||||||"},
		"исключение":        {site("All", "ProxyPass /api/in !\nProxyPass /api http://127.0.0.1:3000\n"), "/api/in/x", 404, map[string]string{}, file + "/api/in/x" + tail + "\nfront|none|/w/public/.htaccess"},
		"Alias":             {site("All", "Alias /docs /w/files\n"), "/docs/a.pdf", 404, map[string]string{"/w/files/b.pdf": "x"}, "loc|file|/w/files/a.pdf|/w/public|/w/files|index.html|e|||/docs"},
		"условие не понять": {rewrite + site("All", ""), "/about", 404, map[string]string{"/w/public/.htaccess": "RewriteEngine On\nRewriteCond %{REMOTE_ADDR} ^10\\.\nRewriteRule ^about /index.php [L]\n"}, "loc|?||/w/public||||||"},
		"условие не понять, но отказ бы не изменился": {rewrite + site("All", ""), "/about", 404, map[string]string{"/w/public/.htaccess": "RewriteEngine On\nRewriteCond %{REMOTE_ADDR} ^10\\.\nRewriteRule ^ - [F]\n"},
			file + "/about" + tail + "\nfront|rules|/w/public/.htaccess"},
		"ErrorDocument ведет в index.php": {site("All", "ErrorDocument 404 /index.php\n"), "/about", 404, map[string]string{}, "loc|kept|/w/public/about|/w/public||index.html|e||/index.php|"},
		"Redirect в Location раньше прокси": {site("All", "ProxyPass / http://127.0.0.1:3000/\n<Location /old>\nRedirect gone /old\n</Location>\n"), "/old/x", 410, map[string]string{},
			"loc|return|410|/w/public||||||\nrule||Redirect gone /old"},
		"Redirect внутри Proxy":        {site("All", "ProxyPass / http://127.0.0.1:3000/\n<Proxy *>\nRedirect gone /old\n</Proxy>\n"), "/new", 404, map[string]string{}, "loc|?||/w/public||||||"},
		"прокси отменяет переменная":   {site("All", "SetEnvIf Request_URI ^/local no-proxy\nProxyPass / http://127.0.0.1:3000/\n"), "/local/x", 404, map[string]string{}, "loc|?||/w/public||||||"},
		"ответ приложения подменяют":   {site("All", "ProxyPass / http://127.0.0.1:3000/\nProxyErrorOverride On\n"), "/x", 404, map[string]string{}, "loc|proxy||/w/public|||o|||"},
		"DocumentRoot с двумя точками": {strings.Replace(site("All", ""), "DocumentRoot /w/public", "DocumentRoot /w/old/../public", 1), "/docs/a.pdf", 404, map[string]string{}, file + "/docs/a.pdf" + tail + "\nfront|none|/w/public/.htaccess"},
		"чужое в правиле закрыто": {rewrite + site("All", ""), "/old/x", 410, map[string]string{"/w/public/.htaccess": "RewriteEngine On\nRewriteRule ^(old|hidden-sale)/ - [E=KEY:S3cretPass,G]\n"},
			"loc|return|410|/w/public||index.html||||\nrule|/w/public/.htaccess|RewriteRule ^(old|***)/ - [E=***,G]"},
		"непонятное условие в настройке": {site("All", "<If \"%{QUERY_STRING} =~ /x/\">\nRedirect gone /\n</If>\n"), "/about", 404, map[string]string{}, "loc|?||/w/public||||||"},
	} {
		t.Run(name, func(t *testing.T) {
			c.files["/w/public/index.php"] = "<?php\n"
			if got := gone(t, c.conf, c.page, c.code, c.files); got != c.want {
				t.Errorf("%s\nжду\n%s", got, c.want)
			}
		})
	}
}

// Кто собирает страницу: приложение по адресу, сам Apache ("-") или не понять. Запросы к чужим приложениям за свой не считаем.
func TestApacheGoes(t *testing.T) {
	t.Parallel()
	const api = "ProxyPass /api http://127.0.0.1:3000/api\nProxyPass /old http://app.example.com/\n"
	site := func(more string) string {
		return "LoadModule rewrite_module /m/mod_rewrite.so\n<VirtualHost *:443>\nServerName shop.example.com\nDocumentRoot /w/public\n<Directory /w/public>\nAllowOverride All\nRequire all granted\n</Directory>\n" + more + "</VirtualHost>\n"
	}
	for name, c := range map[string]struct{ conf, page, want string }{
		"главная на PHP":          {site(api), "/", "unix:/run/php.sock"},
		"страница WordPress":      {site(api), "/about", "unix:/run/php.sock"},
		"приложение":              {site(api), "/api/v1", "127.0.0.1:3000"},
		"приложение по имени":     {site(api), "/old/x", "app.example.com:80"},
		"файл отдает сам Apache":  {site(api), "/logo.png", "-"},
		"CGI собирает сам Apache": {site(api + "ScriptAlias /cgi-bin/ /w/cgi/\n"), "/cgi-bin/report", "-"},
		"несколько приложений":    {site("ProxyPass / balancer://app/\n") + "<Proxy balancer://app>\nBalancerMember http://127.0.0.1:3001\nBalancerMember http://127.0.0.1:3002\n</Proxy>\n", "/x", "127.0.0.1:3001\n127.0.0.1:3002"},
		"условие не понять":       {site(api + "RewriteEngine On\nRewriteCond %{REMOTE_ADDR} ^10\\.\nRewriteRule ^/about http://127.0.0.1:3005/ [P]\n"), "/about", "?"},
	} {
		files := map[string]string{"/w/public/index.php": "<?php\n", "/w/public/logo.png": "x", "/w/cgi/report": "#!/bin/sh\n", "/w/public/.htaccess": strings.ReplaceAll(wordpress, "RewriteBase /\n", "RewriteBase /\nDirectoryIndex index.php\n")}
		if got := walked(t, c.conf, c.page, "CODE=200; WATCH=1", `echo "$GOES"`, files); got != c.want {
			t.Errorf("%s: %s, жду %s", name, got, c.want)
		}
	}
}

// Регулярки PCRE, которых в awk нет: группы, ленивые повторы, просмотр вперед и обратные ссылки.
func TestApacheRegex(t *testing.T) {
	in := ""
	want := []string{}
	for _, c := range [][4]string{ // регулярка, строка, без учета регистра, что вышло: группы 1 и 2, "0" или "?"
		{`^index\.php(?:/(.*)|$)`, "index.php/a/b", "0", "a/b:"},
		{`^(.+?)/+(\d{2,3})$`, "news//2026/12", "0", "news//2026:12"},
		{`^(?!api/)(.*)$`, "api/x", "0", "0"},
		{`^(/.+)/(.*)::\2$`, "/shop/about::about", "0", "/shop:about"},
		{`\.(jpe?g|png)$`, "A.JPG", "1", "JPG:"},
		{`^[\w-]+$`, "a b", "0", "0"},
		{`(a|ab)(c|bcd)$`, "abcd", "0", "a:bcd"},
		{`^[[:alpha:]]+$`, "abc", "0", "?"},
		{`(?<=x)y`, "xy", "0", "?"},
		{`^(a+)+$`, strings.Repeat("a", 40) + "b", "0", "?"},
		{`^(.*)$`, strings.Repeat("a", 400), "0", strings.Repeat("a", 400) + ":"}, // на длинных mawk не хватало стека
		{"^(" + strings.Repeat("bot|", 300) + "spider)", "spider/1", "0", "spider:"},
	} {
		in += strings.Join(c[:3], "\t") + "\n"
		want = append(want, c[3])
	}
	out := digest(t, `awk "$ARX"'{ split($0,f,"\t"); r=rx(f[1],f[2],f[3]); print (r==1 ? Gm[1] ":" Gm[2] : r) }'`, in)
	if got := strings.TrimSpace(strings.TrimPrefix(out, "@@nosudo\n")); got != strings.Join(want, "\n") {
		t.Errorf("вышло\n%s\nжду\n%s", got, strings.Join(want, "\n"))
	}
}
