package srvinfo

import (
	"strings"
	"testing"
)

// Код один, а причины разные: правило под условием о файле, общий вход из try_files, замена кода, служба входа. $D - папка сайта.
func TestCaddyCause(t *testing.T) {
	t.Parallel()
	dir := planted(t, "index.html", "docs/list.html", "news/one/index.html", "sale.flag", "shut/app.html", "own/dump.sql", "own/price.html")
	const (
		std  = "|$D||index.html index.txt|"
		mask = "loc|?||||||||"
	)
	for file, php := range map[string]string{
		"caddy-cause.json":     "loc|proxy|127.0.0.1:9000 127.0.0.1:9091||||o|||",
		"caddy-cause-262.json": "loc|proxy|127.0.0.1:9091||||t|||", // без index.php старый Caddy к PHP и не идет
	} {
		conf := strings.ReplaceAll(sample(t, file), "/srv/shop", dir)
		for name, c := range map[string]struct{ site, page, code, lines string }{
			"общего входа нет":                   {"spa", "/profile", "404", "loc|file|$D/docs/index.html|$D/docs||index.html index.txt|eg|||"},
			"общего входа нет, главная":          {"spa", "/", "404", "loc|file|$D/docs/index.html|$D/docs||index.html index.txt|eg|||"},
			"общий вход с параметрами":           {"query", "/profile?a=1", "404", "loc|file|$D/index.php" + std + "eg|||"},
			"общий вход перед кодом":             {"coded", "/profile", "404", "loc|try|$D/app/index.html|$D|||eg|||"},
			"последней стоит страница ошибки":    {"page", "/profile", "404", "loc|file|$D/profile" + std + "e|||\n#lost nopage|$D/404.html"},
			"общий вход закрыт":                  {"shut", "/profile", "404", "loc|file|$D/shut/app.html" + std + "eg|||\n#lost bar|$D/shut"},
			"общий вход закрыт для нас":          {"shut", "/profile", "404 вслепую", mask},
			"правило для тех, кого нет":          {"rule", "/docs/price.html", "404", "loc|file|$D/docs/price.html" + std + "nb|||/docs/*"},
			"файл есть, правило ни при чем":      {"rule", "/docs/list.html", "404", "loc|file|$D/docs/list.html" + std + "e|||"},
			"error для тех, кого нет":            {"rule", "/news/two", "410", "loc|file|$D/news/two" + std + "ner|||/news/*"},
			"правило, пока файл есть":            {"rule", "/sale/x", "403", "loc|return|403|||||||/sale/*\n#lost while|is|$D/sale.flag"},
			"правило, пока файла нет":            {"rule", "/new/x", "404", "loc|return|404|||||||/new/*\n#lost while|no|$D/ready.flag"},
			"внутри свой образец":                {"static", "/admin/x", "404", "loc|return|404|||||||/admin/*"},
			"внутри свой handle":                 {"static", "/blog/x", "404", "loc|return|404|||||||/blog/*"},
			"соседнее условие о файле":           {"other", "/x", "404", "loc|return|404|||||||"},
			"код заменен всем":                   {"swap", "/all/x", "404", "loc|kept||||||||/all/*"},
			"код заменен другим":                 {"swap", "/other/x", "404", "loc|proxy|127.0.0.1:3000|||||||/other/*"},
			"код мог заменить Caddy":             {"swap", "/x", "404", "loc|?|127.0.0.1:3000||||x|||"},
			"код мог заменить intercept":         {"catch", "/app/x", "404", "loc|?|127.0.0.1:3000||||x|||"},
			"intercept, а файла нет":             {"catch", "/x", "404", "loc|file|$D/x" + std + "e|||"},
			"отказать могла только служба входа": {"gate", "/price.html", "403", "loc|proxy|127.0.0.1:9091||||t|||"},
			"служба входа или файла нет":         {"gate", "/price.html", "404", "loc|?|127.0.0.1:9091||||t|||"},
			"адрес приложения из окружения":      {"gate", "/app/x", "404", "loc|proxy|? 127.0.0.1:9091||||o|||"},
			"служба входа или PHP":               {"gate", "/php/x", "404", php},
			"соседние образцы не выходят":        {"token", "/old/page", "404", "loc|return|404|||||||/old/*"},
			"чужие слова из регулярки":           {"token", "/price/x", "404", "loc|return|404|||||||path_regexp ..."},
			"регулярка без слов":                 {"token", "/a.zip", "404", `loc|return|404|||||||\.(zip|bak)$`},
			"спрятан и закрыт":                   {"hide", "/own/dump.sql", "404", "loc|hide|$D/own/dump.sql" + std + "e|||"},
			"спрятан и закрыт для нас":           {"hide", "/own/dump.sql", "404 вслепую", "loc|hide|$D/own/dump.sql" + std + "e|||"},
			"закрыт":                {"hide", "/own/price.html", "403", "loc|file|$D/own/price.html" + std + "e|||\n#lost bar|$D/own/price.html"},
			"закрыт для нас":        {"hide", "/own/price.html", "403 вслепую", mask},
			"папка закрыта для нас": {"hide", "/shut/x", "403 вслепую", mask},
		} {
			if c.site == "catch" && strings.Contains(file, "262") {
				continue
			}
			t.Run(file+" "+name, func(t *testing.T) {
				code, blind, _ := strings.Cut(c.code, " ")
				call := `EYES="sh -c 'case \$1 in */shut/*) echo p \${1%/*};; */own/*) echo s;; *) if test -d \"\$1\"; then echo d; elif test -f \"\$1\"; then echo f; else echo n; fi;; esac' sh" ROOTS="sh -c 'test -e \"\$1\" && echo y' sh"
SITE=` + c.site + `.example.com; CODE=` + code + `; PAGE='` + c.page + `'; BLIND=` + blind + `
PAGE="$PAGE" WHERE="$(decode "${PAGE%%\?*}")" EYES="$EYES" ROOTS="$ROOTS" BLIND="$BLIND" CWD=/nowhere ERR=x OUT=x caddy_block | grep '^loc|\|^#lost'; :`
				got := strings.TrimSpace(strings.TrimPrefix(digest(t, call, conf), "@@nosudo\n"))
				if want := strings.ReplaceAll(c.lines, "$D", dir); got != want {
					t.Errorf("%q, жду\n%q", got, want)
				}
			})
		}
	}
}
