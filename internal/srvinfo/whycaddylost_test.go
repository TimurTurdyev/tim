package srvinfo

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// planted: папка сайта на диске. Имя с косой чертой в конце - пустая папка.
func planted(t *testing.T, files ...string) string {
	t.Helper()
	dir := t.TempDir()
	for _, f := range files {
		at := filepath.Join(dir, f)
		if err := os.MkdirAll(filepath.Dir(at), 0o755); err != nil {
			t.Fatal(err)
		}
		if strings.HasSuffix(f, "/") {
			_ = os.MkdirAll(at, 0o755)
		} else if err := os.WriteFile(at, []byte("x"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

// Кто ответил 404: одна и та же настройка в том виде, в каком ее сохранили 2.11.9 и 2.6.2. $D - папка сайта.
func TestCaddyLost(t *testing.T) {
	t.Parallel()
	dir := planted(t, "index.html", "about.html", ".env", "old/x", "docs/", "blog/post.html", "blog/tag/", "dist/404.html", "shut/x.html", "shut/index.php")
	const files, tried = "|$D||index.html index.txt|e|||", "|$D|||e|||/blog/*"
	for file, script := range map[string]string{"caddy-lost.json": "index.php", "caddy-lost-262.json": "none.php"} { // новый все равно идет в PHP
		conf := strings.ReplaceAll(sample(t, file), "/srv/shop", dir)
		closed := "loc|php|$D/index.php|$D||index.php index.html||||*.php\n#lost bar|$D/shut"
		if script == "none.php" {
			closed = "loc|file|$D/shut|$D||index.html index.txt|e|||\n#lost bar|$D/shut"
		}
		for name, c := range map[string]struct{ site, page, code, lines string }{
			"файла нет":                   {"shop", "/price.html?x=1", "404", "loc|file|$D/price.html" + files},
			"в адресе знаки %":            {"shop", "/%D1%86%D0%B5%D0%BD%D0%B0", "404", "loc|file|$D/цена" + files},
			"лишние косые":                {"shop", "//a/./b//price.html", "404", "loc|file|$D/a/b/price.html" + files},
			"папка без главной страницы":  {"shop", "/docs/", "404", "loc|file|$D/docs" + files},
			"файл велено прятать":         {"shop", "/.env", "404", "loc|hide|$D/.env" + files},
			"правило respond":             {"shop", "/old/x", "410", "loc|return|410||||b|||/old/*"},
			"правило error":               {"shop", "/private/x", "404", "loc|return|404||||r|||/private/*"},
			"правило по регулярке":        {"shop", "/a/b.zip", "404", `loc|return|404|||||||\.(zip|bak)$`},
			"у приложения адрес короче":   {"shop", "/api/users", "404", "loc|proxy|127.0.0.1:3000||/users||c|||/api/*"},
			"приложению адрес целиком":    {"shop", "/admin/users", "404", "loc|proxy|127.0.0.1:3001|||||||/admin/*"},
			"try_files кончился кодом":    {"shop", "/blog/none", "404", "loc|try|$D/blog/none" + tried},
			"try_files папку не ищет":     {"shop", "/blog/tag", "404", "loc|try|$D/blog/tag" + tried},
			"код не тот, что в правиле":   {"shop", "/old/x", "404", "loc|return|410||||b|||/old/*"},
			"скрипта нет":                 {"php", "/none.php", "404", "loc|php|$D/" + script + "|$D||index.php index.html||||*.php"},
			"общий вход":                  {"spa", "/none", "404", "loc|file|$D/dist/index.html|$D/dist||index.html index.txt|eg||handle_errors|"},
			"папка сайта не названа":      {"bare", "/x", "404", "loc|file|/nowhere/x|/nowhere||index.html index.txt|ew|||"},
			"под условием такой же код":   {"auth", "/x", "404", "loc|proxy|127.0.0.1:3000 127.0.0.1:9091||||o|404||"},
			"служба входа или приложение": {"auth", "/x", "403", "loc|proxy|127.0.0.1:3000 127.0.0.1:9091||||o|||"},
			"файл есть, а код такой":      {"shop", "/about.html", "404", "loc|file|$D/about.html" + files},
			"черта после имени файла":     {"shop", "/about.html/", "404", "loc|file|$D/about.html" + files + "\n#lost slash"},
			"черта, а код другой":         {"shop", "/about.html/", "403", "loc|file|$D/about.html" + files},
			"закрыто для Caddy":           {"shop", "/shut/x.html", "403", "loc|file|$D/shut/x.html" + files + "\n#lost bar|$D/shut"},
			"закрыта папка с index.php":   {"php", "/shut/", "404", closed},
			"знак, которым делятся поля":  {"shop", "/a|b", "404", ""},
			"страница открылась":          {"shop", "/", "200", ""},
		} {
			t.Run(file+" "+name, func(t *testing.T) {
				call := `EYES="sh -c 'case \$1 in */shut/*) echo p \${1%/*};; *) if test -d \"\$1\"; then echo d; elif test -f \"\$1\"; then echo f; else echo n; fi;; esac' sh" ROOTS="sh -c 'test -e \"\$1\" && echo y' sh"
SITE=` + c.site + `.example.com; CODE=` + c.code + `; PAGE='` + c.page + `'
PAGE="$PAGE" WHERE="$(decode "${PAGE%%\?*}")" EYES="$EYES" ROOTS="$ROOTS" CWD=/nowhere ERR=x OUT=x caddy_block | grep '^loc|\|^#lost'; :`
				got := strings.TrimSpace(strings.TrimPrefix(digest(t, call, conf), "@@nosudo\n"))
				if want := strings.ReplaceAll(c.lines, "$D", dir); got != want {
					t.Errorf("%q, жду\n%q", got, want)
				}
			})
		}
	}
}

// Файл настройки новее, чем та, с которой Caddy работает. Говорим об этом, только если из файла пропало то, с чем он ответил.
func TestCaddyDropped(t *testing.T) {
	t.Parallel()
	const (
		inShop = "loc|file|/srv/old/x.html|/srv/old||index.html|e|||"
		toApp  = "loc|proxy|127.0.0.1:3000|||||||"
		byRule = "loc|return|404||||b|||/docs/*"
	)
	shop := func(lines string) string { return "shop.example.com {\n" + lines + "\n}\n" }
	for name, c := range map[string]struct{ loc, text, want string }{
		"папку поменяли":               {inShop, shop("\troot * /srv/shop\n\tfile_server"), "/srv/old"},
		"папка прежняя":                {inShop, shop("\troot * /srv/old\n\tfile_server"), ""},
		"прежняя, но с чертой в конце": {inShop, shop("\troot * \"/srv/old/\"\n\tfile_server"), ""},
		"осталась только в примечании": {inShop, shop("\troot * /srv/shop # было /srv/old\n\tfile_server"), "/srv/old"},
		"папка похожа именем":          {inShop, shop("\troot * /srv/old-2\n\tfile_server"), "/srv/old"},
		"папка из окружения":           {inShop, shop("\troot * {$SHOP_ROOT}\n\tfile_server"), ""},
		"папка с подстановкой":         {inShop, shop("\troot * /srv/{host}\n\tfile_server"), ""},
		"есть невидимая часть":         {inShop, "import ? /etc/caddy/closed\n" + shop("\troot * /srv/shop\n\tfile_server"), ""},
		"порт поменяли":                {toApp, shop("\treverse_proxy localhost:3999"), "127.0.0.1:3000"},
		"порт прежний, имя другое":     {toApp, shop("\treverse_proxy localhost:3000"), ""},
		"порт назван без адреса":       {toApp, shop("\treverse_proxy :3000"), ""},
		"порт длиннее":                 {toApp, shop("\treverse_proxy localhost:30001"), "127.0.0.1:3000"},
		"порты перечислены":            {toApp, shop("\treverse_proxy 127.0.0.1:3000-3005"), ""},
		"правило убрали":               {byRule, shop("\troot * /srv/shop\n\tfile_server"), "/docs/*"},
		"правило на месте":             {byRule, shop("\trespond /docs/* \"no\" 404"), ""},
		"в правиле регулярка":          {`loc|return|404|||||||\.(zip|bak)$`, shop("\tfile_server"), ""},
		"файл пуст":                    {inShop, "\n", ""},
	} {
		t.Run(name, func(t *testing.T) {
			at := filepath.Join(t.TempDir(), "Caddyfile")
			if err := os.WriteFile(at, []byte(c.text), 0o644); err != nil {
				t.Fatal(err)
			}
			call := `stat() { echo 200; }; TO=; SAVED=100; began=50; CMD='caddy run --environ --config ` + at + `'; N="block exact
` + strings.ReplaceAll(c.loc, `\`, `\\`) + `"; caddy_dropped`
			want := ""
			if c.want != "" {
				want = "conf|200|100|" + at + "\ndrop|" + c.want
			}
			if got := strings.TrimSpace(strings.TrimPrefix(digest(t, call, ""), "@@nosudo\n")); got != want {
				t.Errorf("%q, жду %q", got, want)
			}
		})
	}
}
