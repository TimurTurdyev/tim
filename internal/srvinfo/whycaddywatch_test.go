package srvinfo

import (
	"fmt"
	"strings"
	"testing"
)

// Caddy держит соединения с приложением на сокете открытыми. Наш запрос мог уйти по любому, поэтому называем процесс, только
// если все они ведут к одному.
func TestWhyWatchCaddy(t *testing.T) {
	t.Parallel()
	const me = "192.0.2.9:50001"
	base := "u_str LISTEN 0 128 /run/shop.sock 5 * 0 users:((\"python3\",pid=71,fd=3))\nu_str LISTEN 0 128 /run/blog.sock 6 * 0 users:((\"python3\",pid=81,fd=3))\ntcp LISTEN 0 511 *:443 *:* users:((\"caddy\",pid=31,fd=6))\n"
	caddy := func(ago int) string { return strings.ReplaceAll(client(31, me, ago), "nginx", "caddy") }
	open := func(id, pid int, sock string) string {
		return fmt.Sprintf("u_str ESTAB 0 0 * %d * %d users:((\"caddy\",pid=31,fd=11))\nu_str ESTAB 0 0 %s %d * %d users:((\"python3\",pid=%d,fd=4))\n", id, id+1, sock, id+1, id, pid)
	}
	shop, second, blog := open(100, 71, "/run/shop.sock"), open(110, 72, "/run/shop.sock"), open(200, 81, "/run/blog.sock")
	fpm := func(id, pid int) string { return strings.ReplaceAll(php(31, id, pid), "nginx", "caddy") }
	port := func(ago int) string {
		return strings.ReplaceAll(tcp(31, ago, "127.0.0.1:3000", "python3", 91), "nginx", "caddy")
	}
	const both = "/run/shop.sock 127.0.0.1:3000 #2 =/run/shop.sock =127.0.0.1:3000"
	for name, c := range map[string]struct {
		ticks []string
		want  string
	}{
		"процесс один, соединение старое":       {[]string{base + shop, base + shop + caddy(150), base + shop + caddy(350), base + shop}, "ours 71 71"},
		"рядом чужой запрос к соседу":           {[]string{base + shop, base + shop + caddy(150) + blog, base + shop + caddy(350) + blog, base + shop + blog}, "ours 71 71"},
		"процессов два":                         {[]string{base + shop + second, base + shop + second + caddy(150), base + shop + second + caddy(350), base + shop + second}, "many"},
		"второй процесс появился по дороге":     {[]string{base + shop, base + shop + caddy(150), base + shop + second + caddy(350), base + shop + second}, "many"},
		"кончился и запрос к другому":           {[]string{base + shop, base + shop + caddy(150) + port(150), base + shop + caddy(350) + port(350), base + shop}, "many"},
		"приложение закрывает соединения":       {[]string{base, base + shop + caddy(150), base + shop + caddy(350), base}, "ours 71 71"},
		"соединение только что освободил чужой": {[]string{base + port(900), base + caddy(150) + port(150), base + caddy(350) + port(350), base}, "ours 91 91"},
		"соединение тут же взял чужой":          {[]string{base, base + caddy(150) + port(150), base + caddy(350) + port(350), base + port(50)}, "ours 91 91"},
		"чужой занял его давно":                 {[]string{base + port(900), base + caddy(150) + port(1100), base + caddy(350) + port(1300), base + port(1500)}, "none"},
		"PHP отпустил запрос вместе с ответом":  {[]string{base, base + fpm(300, 71) + fpm(400, 72) + caddy(150), base + fpm(300, 71) + fpm(400, 72) + caddy(350), base + fpm(300, 71)}, "ours, остались 72 72"},
		"посетитель ушел, а PHP еще занят":      {[]string{base, base + fpm(300, 71) + caddy(150), base + fpm(300, 71) + caddy(350), base + fpm(300, 71)}, "kept, остались 71 71"},
		"остались двое":                         {[]string{base, base + fpm(300, 71) + fpm(400, 72) + caddy(150), base + fpm(300, 71) + fpm(400, 72) + caddy(350), base + fpm(300, 71) + fpm(400, 72)}, "lost, остались"},
		"остался не PHP":                        {[]string{base, base + caddy(150) + port(150), base + caddy(350) + port(350), base + port(550)}, "lost"},
		"остался запрос к соседу":               {[]string{base, base + caddy(150) + blog, base + caddy(350) + blog, base + blog}, "none"},
	} {
		t.Run(name, func(t *testing.T) {
			w := shots(t, "0", both+" ^/run/php.sock", c.ticks, func(int) map[int]string {
				return map[int]string{71: "232 0x3", 72: "232 0x3", 81: "232 0x3", 91: "232 0x3"}
			})
			got := w.End
			if w.Kept {
				got += ", остались"
			}
			for _, x := range w.Ticks {
				got += fmt.Sprint(" ", x.PID)
			}
			if got != c.want {
				t.Errorf("вышло %q, жду %q\n%+v", got, c.want, w)
			}
		})
	}
}

// Наш запрос бывает там, где его не видно: внутри TLS или у процесса, который отвечает сразу многим. Единственный видимый тогда
// еще не наш, а чем занят такой процесс, о нашей странице не говорит.
func TestWhyWatchCaddyBlind(t *testing.T) {
	t.Parallel()
	const (
		listen = "u_str LISTEN 0 128 /run/shop.sock 5 * 0 users:((\"python3\",pid=71,fd=3))\nu_str LISTEN 0 128 /run/php.sock 6 * 0 users:((\"php-fpm8.2\",pid=72,fd=6))\n" +
			"tcp LISTEN 0 128 127.0.0.1:3000 *:* users:((\"python3\",pid=91,fd=3))\ntcp LISTEN 0 511 *:443 *:* users:((\"caddy\",pid=31,fd=6))\n"
		rests, works, turns, loop = "45 0x4", "35 0x0", "232 0x3", "running -> anon_inode:[eventpoll]"
	)
	caddy := func(s string) string { return strings.ReplaceAll(s, "nginx", "caddy") }
	sock := strings.ReplaceAll(caddy(php(31, 100, 71)), "/run/php.sock", "/run/shop.sock")
	sock = strings.ReplaceAll(sock, "(\"sleep\",pid=900,fd=4),(\"php-fpm8.2\"", "(\"python3\"")
	fpm, journal := caddy(php(31, 300, 72)), strings.ReplaceAll(strings.ReplaceAll(sock, "/run/shop.sock", "/run/systemd/journal/stdout"), "pid=71", "pid=61")
	app := func(ago int) string { return caddy(tcp(31, ago, "127.0.0.1:3000", "python3", 91)) }
	// said: вопрос и ответ в одном делении часов ss.
	said := func(ago, asked, got int) string {
		at := fmt.Sprintf("lastsnd:%d lastrcv:%d data_segs_out:%d bytes_received:%d", ago, ago, asked, got)
		return strings.Replace(app(ago), fmt.Sprintf("lastsnd:%d lastrcv:%d", ago, ago+1), at, 1)
	}
	inside := func(ago int) string { return strings.ReplaceAll(app(ago), "python3", "hub") }
	ended := func(ago int) string {
		return strings.Replace(inside(ago), fmt.Sprintf("lastsnd:%d lastrcv:%d", ago, ago+1), fmt.Sprintf("lastsnd:%d lastrcv:%d", ago+1, ago), 1)
	}
	seen := func(still string, during func(ago int) string) []string {
		out := []string{listen + still}
		for i := range 4 {
			out = append(out, listen+caddy(client(31, "192.0.2.9:50001", 150+200*i))+during(150+200*i))
		}
		return append(out, listen+still)
	}
	for name, c := range map[string]struct {
		apps, call string
		ticks      []string
		want       string
	}{
		"вход на сокете простаивает, приложение внутри TLS": {"#2 ^/run/shop.sock ~127.0.0.1:3000", rests, seen(sock, func(ago int) string { return sock + ended(ago) }), "ours 91 app"},
		"вход, за которым не проследить, и TLS":             {"#2 ^/run/shop.sock ~127.0.0.1:3000", turns, seen(sock, func(ago int) string { return sock + ended(ago) }), "many"},
		"с входом внутри TLS говорили, а с приложением нет": {"#2 !127.0.0.1:3000 =/run/shop.sock", rests, seen(sock, func(ago int) string { return sock + ended(ago) }), "many"},
		"TLS молчал с прошлого раза":                        {"#2 =/run/shop.sock ~127.0.0.1:3000", works, seen(ended(9000), func(ago int) string { return sock + ended(9000+ago) }), "ours 71 sleep"},
		"запрос соседа к PHP, наш внутри TLS":               {"#1 ~127.0.0.1:3000", works, seen("", func(ago int) string { return fpm + ended(ago) }), "ours 91 app"},
		"то же, а настройки не узнать":                      {"any", works, seen("", func(ago int) string { return fpm + ended(ago) }), "many"},
		"настройки не узнать, рядом журнал systemd":         {"any", works, seen(journal, func(ago int) string { return journal + app(ago) }), "ours 91 sleep"},
		"настройки не узнать, сокет в стороне":              {"any", turns, seen(sock, func(ago int) string { return sock + app(ago) }), "many"},
		"процесс отвечает сразу многим":                     {"#1 =127.0.0.1:3000", loop, seen("", app), "ours 91 app"},
		"у процесса еще одно соединение": {"#1 =127.0.0.1:3000", works, seen("", func(ago int) string {
			return app(ago) + strings.NewReplacer("127.0.0.1:4091", "192.0.2.77:4092", "\"caddy\",pid=31", "\"curl\",pid=3").Replace(app(ago))
		}), "ours 91 app"},
		"ответ пришел сразу":          {"#2 =127.0.0.1:3000 =/run/shop.sock", works, seen("", func(ago int) string { return said(ago, 1, 90) + sock }), "ours 71 sleep"},
		"спросили дважды, ответ один": {"#2 =127.0.0.1:3000 =/run/shop.sock", works, seen("", func(ago int) string { return said(ago, 2, 90) + sock }), "many"},
		"имя вместо адреса":           {"#1 =app.internal:3000", works, seen("", app), "ours 91 sleep"},
	} {
		t.Run(name, func(t *testing.T) {
			w := shots(t, "0", c.apps, c.ticks, func(int) map[int]string { return map[int]string{61: works, 71: c.call, 72: works, 91: c.call} })
			got := w.End
			if len(w.Ticks) > 0 {
				got += fmt.Sprint(" ", w.Ticks[0].PID, " ", w.Ticks[0].Doing)
			}
			if got != c.want {
				t.Errorf("вышло %q, жду %q\n%+v", got, c.want, w)
			}
		})
	}
}

// Что съемке говорят о приложениях сайта: откуда ответа ждать некому, где запрос увидеть и где это служба входа.
func TestCaddyApps(t *testing.T) {
	conf := sample(t, "caddy-apps.json")
	for page, want := range map[string]string{
		"auth/":      " #3 ^/run/auth.sock ~10.0.0.7:443 ~app.internal:443",
		"auth/api/x": " #2 =127.0.0.1:3001 ^/run/auth.sock",
		"two/":       " #2 !10.0.0.9:9091 ~127.0.0.1:3000",
		"next/":      " any", "env/": " any", "find/": " any", "broken/": " any",
		"files/": "",
	} {
		site, path, _ := strings.Cut(page, "/")
		got := digest(t, "SITE="+site+".example.com; PAGE=/"+path+`; WEB=caddy; HOW=files; export LC_ALL=C; SEES=$(PAGE="$PAGE" ERR=x OUT=x caddy_block | sed -n 's/^#sees //p' | sort -u); echo "[$(caddy_apps)]"`, conf)
		if !strings.Contains(got, "["+want+"]") {
			t.Errorf("%s: %s, жду [%s]", page, got, want)
		}
	}
}
