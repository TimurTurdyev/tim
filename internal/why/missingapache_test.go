package why

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/TimurTurdyev/tim/internal/reach"
	"github.com/TimurTurdyev/tim/internal/srvinfo"
)

// О файле, которого нет, Apache не пишет: решают настройка, .htaccess, диск и вид страницы ошибки.
func TestMissingApache(t *testing.T) {
	const (
		root  = "/srv/shop/public"
		ht    = root + "/.htaccess"
		entry = root + "/index.php"
	)
	removed := []srvinfo.WhyMove{{At: ago(61 * time.Second), What: "in", Path: root + "/docs"}}
	stock, own := &reach.Refusal{Stock: "apache"}, &reach.Refusal{}
	at := func(state, path string) srvinfo.WhyPath {
		p := srvinfo.WhyPath{State: state, Path: path}
		if p.Missing() {
			p.Part = path
		}
		return p
	}
	lost := func(how, state, path string) srvinfo.WhyLost {
		return srvinfo.WhyLost{How: how, Root: at(srvinfo.PathOK, root), Index: "index.php", File: at(state, path), OwnErrors: how == srvinfo.ByFile}
	}
	// front: файла нет, а до index.php адрес не дошел.
	front := func(app string, why ...string) func(w *srvinfo.Why) {
		return func(w *srvinfo.Why) {
			w.Lost = lost(srvinfo.ByFile, srvinfo.PathNone, root+"/about")
			w.Lost.Front, w.Lost.FrontIn, w.Lost.App = why, ht, app
		}
	}
	for name, c := range map[string]struct {
		status    int
		body      *reach.Refusal
		page      string
		set       func(w *srvinfo.Why)
		key, sure string
		say, not  string
	}{
		"файла нет": {404, stock, "/price.pdf", func(w *srvinfo.Why) {
			w.Lost = lost(srvinfo.ByFile, srvinfo.PathNone, root+"/price.pdf")
			w.Lost.Front, w.Lost.FrontIn = []string{srvinfo.FrontNone}, ht
		}, "nofile", Seen, "Файла этой страницы на сервере нет: " + root + "/price.pdf", ".htaccess"},
		"при LogLevel info Apache сам назвал файл": {404, stock, "/price.pdf", func(w *srvinfo.Why) {
			mine(w, "", "[core:info] AH00128: File does not exist: "+root+"/price.pdf")
			w.Lost = lost(srvinfo.ByFile, srvinfo.PathNone, root+"/price.pdf")
			w.Lost.OwnErrors, w.Lost.Said = false, w.Lost.File
		}, "nofile", Seen, "AH00128", ""},
		"при LogLevel info о файле ни слова": {404, stock, "/price.pdf", func(w *srvinfo.Why) {
			w.Lost = lost(srvinfo.ByFile, srvinfo.PathNone, root+"/price.pdf")
			w.Lost.OwnErrors = false
		}, "unknown", Unknown, "", "Файла этой страницы"},
		"страница ошибки не от Apache": {404, own, "/price.pdf", func(w *srvinfo.Why) {
			w.Lost = lost(srvinfo.ByFile, srvinfo.PathNone, root+"/price.pdf")
		}, "unknown", Unknown, "", "Файла этой страницы"},
		"страница ошибки своя, по ErrorDocument": {404, own, "/price.pdf", func(w *srvinfo.Why) {
			w.Lost = lost(srvinfo.ByFile, srvinfo.PathNone, root+"/price.pdf")
			w.Lost.Page = "/404.html"
		}, "nofile", Seen, "Файла этой страницы", ""},
		"AllowOverride None": {404, stock, "/about", front("wordpress", srvinfo.FrontOverride), "front", Seen, "его не разрешает AllowOverride", "Файла этой страницы"},
		"mod_rewrite выключен": {404, stock, "/about", func(w *srvinfo.Why) {
			front("laravel", srvinfo.FrontModule)(w)
			w.WebUnit = "apache2"
		}, "front", Seen, "a2enmod rewrite", ""},
		"пропал .htaccess, а копия рядом": {404, stock, "/about", func(w *srvinfo.Why) {
			front("wordpress", srvinfo.FrontNone)(w)
			w.Lost.Spare = "htaccess.txt"
		}, "front", Seen, "Рядом лежит htaccess.txt", ""},
		".htaccess нет, а что это за сайт, не видно": {404, stock, "/about", front("", srvinfo.FrontNone), "nofile", Seen, "в index.php не передаются", "не дошел до сайта"},
		"папка сайта ведет в никуда": {403, stock, "/", func(w *srvinfo.Why) {
			mine(w, "", "[core:error] AH00037: Symbolic link not allowed or link target not accessible: /srv/cur")
			w.Root, w.Lost.Root = root, srvinfo.WhyPath{State: srvinfo.PathLink, Path: root, Part: "/srv/cur", To: "/srv/rel/8"}
		}, "noroot", Seen, "/srv/cur указывает на /srv/rel/8", ""},
		"Redirect gone в .htaccess": {410, stock, "/old", func(w *srvinfo.Why) {
			w.Lost = lost(srvinfo.ByReturn, "", "")
			w.Lost.Code, w.Lost.Rule, w.Lost.RuleIn = 410, "Redirect gone /old", ht
		}, "route", Seen, "Адрес закрыт в .htaccess: Redirect отвечает кодом 410", ""},
		"правило есть, а код другой": {404, stock, "/old", func(w *srvinfo.Why) {
			w.Lost = lost(srvinfo.ByReturn, "", "")
			w.Lost.Code, w.Lost.Rule = 410, "Redirect gone /old"
		}, "unknown", Unknown, "", "Адрес закрыт"},
		"404 ответил сайт": {404, own, "/about", func(w *srvinfo.Why) {
			w.Lost = lost(srvinfo.ByPHP, srvinfo.PathOK, entry)
		}, "app-404", Seen, "404 ответило оно", ""},
		"mod_php не нашел файл": {404, stock, "/old.php", func(w *srvinfo.Why) {
			w.Lost = lost(srvinfo.ByPHP, srvinfo.PathNone, root+"/old.php")
			w.Lost.Strict = true
		}, "nofile", Seen, root + "/old.php", "ответило оно"},
		"ErrorDocument ведет в index.php": {404, own, "/about", func(w *srvinfo.Why) {
			w.Lost = lost(srvinfo.ByKept, srvinfo.PathNone, root+"/about")
			w.Lost.Page, w.Lost.WebAt = "/index.php", ago(61*time.Second)
		}, "kept", Seen, "через ErrorDocument", "error_page"},
		"вход через ErrorDocument был и раньше, а файл удалили": {404, own, "/docs/price.html", func(w *srvinfo.Why) {
			w.Lost = lost(srvinfo.ByKept, srvinfo.PathNone, root+"/docs/price.html")
			w.Lost.Page, w.Lost.WebAt, w.Lost.Moves = "/index.php", ago(time.Hour), removed
		}, "nofile", Seen, "Файла этой страницы", "Страницу собирает"},
		"вход через ErrorDocument был и раньше, страницу убрал сам сайт": {404, own, "/about", func(w *srvinfo.Why) {
			w.Lost = lost(srvinfo.ByKept, srvinfo.PathNone, root+"/about")
			w.Lost.Page, w.Lost.WebAt = "/index.php", ago(time.Hour)
		}, "app-404", Near, "ответило оно", "Страницу собирает"},
		"вход через ErrorDocument, страницу никто не открывал": {404, own, "/contacts", func(w *srvinfo.Why) {
			w.Logs[0].Outages = nil
			w.Lost = lost(srvinfo.ByKept, srvinfo.PathNone, root+"/contacts")
			w.Lost.Page, w.Lost.WebAt = "/index.php", ago(time.Hour)
		}, "kept", Near, "этой страницы нет в самом сайте", ""},
		"AllowOverride None был и раньше, а файл удалили": {404, stock, "/docs/price.html", func(w *srvinfo.Why) {
			front("wordpress", srvinfo.FrontOverride)(w)
			w.Lost.File, w.Lost.WebAt, w.Lost.Moves = at(srvinfo.PathNone, root+"/docs/price.html"), ago(time.Hour), removed
		}, "nofile", Seen, "до самого сайта не доходят", "не дошел до сайта"},
		".htaccess не было и раньше, а файл удалили": {404, stock, "/docs/price.html", func(w *srvinfo.Why) {
			front("wordpress", srvinfo.FrontNone)(w)
			w.Lost.File, w.Lost.Moves = at(srvinfo.PathNone, root+"/docs/price.html"), append([]srvinfo.WhyMove{{At: ago(time.Hour), What: "dir", Path: root}}, removed...)
		}, "nofile", Seen, "до самого сайта не доходят", "не дошел до сайта"},
		"правила отключили, и страница пропала": {404, stock, "/news.html", func(w *srvinfo.Why) {
			front("bitrix", srvinfo.FrontOverride)(w)
			w.Lost.File, w.Lost.WebAt = at(srvinfo.PathNone, root+"/news.html"), ago(61*time.Second)
		}, "front", Seen, "его не разрешает AllowOverride", "только главная"},
		"WordPress без .htaccess, и страницу никто не открывал": {404, stock, "/about", func(w *srvinfo.Why) {
			front("wordpress", srvinfo.FrontNone)(w)
			w.Logs[0].Outages = nil
		}, "front", Near, "нет файла .htaccess", ""},
		"адрес забрал общий Alias": {404, stock, "/icons/price.png", func(w *srvinfo.Why) {
			w.Logs[0].Outages = nil
			w.Lost = lost(srvinfo.ByFile, srvinfo.PathNone, "/usr/share/apache2/icons/price.png")
			w.Lost.Place, w.Lost.Alias, w.Lost.Hidden = "/icons/", "/usr/share/apache2/icons/", root+"/icons/price.png"
		}, "covered", Seen, "сервер ищет его в другой папке", "вернуть файл"},
		"имени нет в настройке, а ответило приложение соседа": {404, own, "/docs/price.html", func(w *srvinfo.Why) {
			w.Block, w.Names = "default", []string{"app.example.com"}
			w.Lost = lost(srvinfo.ByProxy, "", "")
		}, "stranger", Seen, "отвечает блок другого сайта, app.example.com", "Такой страницы нет"},
		"имени нет в настройке, а файлов нет у соседа": {404, stock, "/docs/price.html", func(w *srvinfo.Why) {
			w.Block, w.Names = "default", []string{"blog.example.com"}
			w.Lost = lost(srvinfo.ByFile, srvinfo.PathNone, "/srv/blog/docs/price.html")
		}, "stranger", Seen, "добавить имя в настройку сервера", "Файла этой страницы"},
		"имени нет в настройке, но сайт тот же": {404, stock, "/price.pdf", func(w *srvinfo.Why) {
			w.Block, w.Names = "default", []string{"www.shop.example.com"}
			w.Lost = lost(srvinfo.ByFile, srvinfo.PathNone, root+"/price.pdf")
		}, "nofile", Seen, "Файла этой страницы", "другого сайта"},
		"блок без имени: сайт на сервере один": {404, stock, "/price.pdf", func(w *srvinfo.Why) {
			w.Block, w.Unnamed, w.Names = "default", true, []string{"web1.example.com"}
			w.Lost = lost(srvinfo.ByFile, srvinfo.PathNone, root+"/price.pdf")
		}, "nofile", Seen, "Файла этой страницы", "другого сайта"},
		"404 от Apache за ProxyPass, а настройка новее": {404, stock, "/about", func(w *srvinfo.Why) {
			w.Lost = lost(srvinfo.ByProxy, "", "")
			w.Lost.ConfAt, w.Lost.WebAt, w.Lost.ConfFile = ago(time.Minute), ago(time.Hour), "/etc/apache2/sites-enabled/shop.conf"
		}, "app-404", Near, "ответило оно", "работает с прежней"},
		"страницу ошибки приложения подменил Apache": {404, stock, "/about", func(w *srvinfo.Why) {
			w.Lost = lost(srvinfo.ByPHP, srvinfo.PathOK, entry)
			w.Lost.Swapped = true
		}, "app-404", Seen, "ProxyErrorOverride", "за ним стоит еще один"},
		"у файла настройки сменили права": {404, stock, "/price.pdf", func(w *srvinfo.Why) {
			w.Lost = lost(srvinfo.ByFile, srvinfo.PathOK, root+"/price.pdf")
			w.Lost.ConfAt, w.Lost.WebAt, w.Lost.ConfFile, w.Lost.ConfSoft = ago(time.Minute), ago(time.Hour), "/etc/apache2/sites-enabled/shop.conf", true
		}, "stale", Near, "работает с прежней", ""},
		"настройку поправили и не перечитали": {404, stock, "/price.pdf", func(w *srvinfo.Why) {
			w.Lost = lost(srvinfo.ByFile, srvinfo.PathOK, root+"/price.pdf")
			w.Lost.ConfAt, w.Lost.WebAt, w.Lost.ConfFile = ago(time.Minute), ago(time.Hour), "/etc/apache2/sites-enabled/shop.conf"
		}, "stale", Seen, "systemctl reload", "Файла этой страницы"},
		"когда Apache читал настройку, не узнать": {404, stock, "/price.pdf", func(w *srvinfo.Why) {
			w.Lost = lost(srvinfo.ByFile, srvinfo.PathNone, root+"/price.pdf")
			w.Lost.ConfAt, w.Lost.ConfFile = ago(time.Minute), "/etc/apache2/sites-enabled/shop.conf"
		}, "nofile", Near, "перечитал ли его Apache, не видно", ""},
		"DocumentRoot на папку выше": {404, stock, "/about", func(w *srvinfo.Why) {
			w.Lost = lost(srvinfo.ByFile, srvinfo.PathNone, "/srv/shop/about")
			w.Lost.Root, w.Lost.Index, w.Lost.Below = at(srvinfo.PathOK, "/srv/shop"), "", "public/index.php"
		}, "nofile", Seen, "DocumentRoot в настройке должен указывать туда", ""},
		"настройку до конца не понять": {404, stock, "/about", func(w *srvinfo.Why) {
			w.Lost = srvinfo.WhyLost{How: "?", Root: at(srvinfo.PathOK, root)}
		}, "unknown", Unknown, "", "Файла этой страницы"},
	} {
		t.Run(name, func(t *testing.T) {
			w := prod()
			w.Web, w.WebUnit, w.PortBy = srvinfo.Apache, "httpd", "httpd"
			w.Logs[0].Outages[0].Bad, w.Logs[0].OwnCode = 9, c.status
			c.set(w)
			r := code5(c.status)
			r.Refusal = c.body
			a, _ := Outside(Views{Site: "shop.example.com", Path: c.page, First: r}, asked)
			a = Inside(a, r, *w, Visit{Alias: "prod", Took: 3 * time.Second, Page: c.page})
			raw, _ := json.Marshal(a.Page())
			text := strings.NewReplacer(`\"`, `"`, `\u003e`, ">").Replace(string(raw))
			if a.Key != c.key || a.Sure != c.sure {
				t.Errorf("%s, %s; жду %s, %s\n%s", a.Key, a.Sure, c.key, c.sure, text)
			}
			if !strings.Contains(text, c.say) || c.not != "" && strings.Contains(text, c.not) {
				t.Errorf("жду %q и не жду %q:\n%s", c.say, c.not, text)
			}
			for _, word := range []string{"try_files", "error_page", "location ", "$uri", "open_file_cache", "nginx"} {
				if strings.Contains(text, word) {
					t.Errorf("слово nginx %q в ответе об Apache:\n%s", word, text)
				}
			}
		})
	}
}
