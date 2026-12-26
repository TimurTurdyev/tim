package why

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/TimurTurdyev/tim/internal/reach"
	"github.com/TimurTurdyev/tim/internal/srvinfo"
)

// Почему страницы нет: по журналу ошибок, настройке, диску и самой странице ошибки. Неясное остается неясным.
func TestMissing(t *testing.T) {
	const (
		root  = "/srv/shop/public"
		file  = root + "/price.html"
		entry = root + "/index.php"
		sock  = "unix:/run/php/php8.2-fpm.sock"
	)
	stock, own := &reach.Refusal{Stock: "nginx"}, &reach.Refusal{}
	says := func(status int, body *reach.Refusal) *reach.Result {
		r := code5(status)
		r.Refusal = body
		return r
	}
	at := func(state, path string) srvinfo.WhyPath {
		p := srvinfo.WhyPath{State: state, Path: path}
		if p.Missing() {
			p.Part = path
		}
		return p
	}
	lost := func(how string, f srvinfo.WhyPath) srvinfo.WhyLost {
		return srvinfo.WhyLost{Place: "/", How: how, Root: at(srvinfo.PathOK, root), Index: "index.php", File: f}
	}
	noFile := `[error] open() "` + file + `" failed (2: No such file or directory)`
	for name, c := range map[string]struct {
		r         *reach.Result
		page      string
		set       func(w *srvinfo.Why)
		key, sure string
		say, not  string // что обязано быть в ответе и чего быть не должно
	}{
		"файла нет": {says(404, stock), "/price.html", func(w *srvinfo.Why) {
			mine(w, "", noFile)
			w.Lost = lost(srvinfo.ByFile, at(srvinfo.PathNone, file))
			w.Lost.Said = w.Lost.File
			w.Lost.Moves = []srvinfo.WhyMove{{At: ago(70 * time.Minute), What: "git pull"}, {At: ago(80 * time.Second), What: "dir", Path: root}, {At: ago(65 * time.Second), What: "git checkout"}}
			w.Logs[0].Outages[0].Before, w.Logs[0].PageSince = ago(90*time.Second), ago(20*time.Hour)
		}, "nofile", Seen, "выполнен git checkout", "git pull"},
		"другой регистр": {says(404, stock), "/price.html", func(w *srvinfo.Why) {
			mine(w, "", noFile)
			w.Lost = lost(srvinfo.ByFile, at(srvinfo.PathNone, file))
			w.Lost.Alike = "Price.html"
		}, "case", Seen, "На диске есть Price.html", ""},
		"nginx промолчал, файла нет": {says(404, stock), "/price.html", func(w *srvinfo.Why) {
			w.Lost = lost(srvinfo.ByTry, at(srvinfo.PathNone, file))
		}, "nofile", Seen, "нет " + file, "отдало приложение"},
		"папки сайта нет": {says(404, stock), "/", func(w *srvinfo.Why) {
			w.Root, w.Lost = root, lost(srvinfo.ByTry, at(srvinfo.PathNone, root+"/index.html"))
			w.Lost.Root = srvinfo.WhyPath{State: srvinfo.PathNone, Path: root, Part: "/srv/shop"}
		}, "noroot", Seen, "Нет уже /srv/shop", "этой страницы"},
		"ссылка на выпуск ведет в никуда": {says(404, &reach.Refusal{Said: reach.NoScript}), "/", func(w *srvinfo.Why) {
			mine(w, sock, "[error] Primary script unknown")
			w.Root, w.Lost = "/srv/current/public", lost(srvinfo.ByPHP, at(srvinfo.PathNone, "/srv/current/public/index.php"))
			w.Lost.Root = srvinfo.WhyPath{State: srvinfo.PathLink, Path: "/srv/current/public", Part: "/srv/current", To: "/srv/releases/42"}
		}, "noroot", Seen, "/srv/current указывает на /srv/releases/42", "главного файла"},
		"root на папку выше": {says(404, &reach.Refusal{Said: reach.NoScript}), "/about", func(w *srvinfo.Why) {
			mine(w, sock, "[error] Primary script unknown")
			w.Lost = lost(srvinfo.ByPHP, at(srvinfo.PathNone, "/srv/shop/index.php"))
			w.Lost.Root, w.Lost.Index, w.Lost.Below = at(srvinfo.PathOK, "/srv/shop"), "", "public/index.php"
		}, "noindex", Seen, "root в настройке должен указывать туда", ""},
		"php не видит файл, а он есть": {says(404, &reach.Refusal{Said: reach.NoScript}), "/", func(w *srvinfo.Why) {
			mine(w, sock, "[error] Primary script unknown")
			w.Lost = lost(srvinfo.ByPHP, at(srvinfo.PathOK, entry))
		}, "php-blind", Seen, "хотя файл на месте", "нет главного файла"},
		"php помнит прежнюю папку": {says(404, &reach.Refusal{Said: reach.NoOpen}), "/", func(w *srvinfo.Why) {
			mine(w, sock, "[error] Unable to open primary script: "+entry+" (No such file or directory)")
			w.Lost = lost(srvinfo.ByPHP, at(srvinfo.PathOK, entry))
			w.Lost.Said = w.Lost.File
		}, "php-old", Seen, "systemctl restart php8.2-fpm", ""},
		"страницы нет в самом сайте": {says(404, own), "/about", func(w *srvinfo.Why) {
			w.Lost = lost(srvinfo.ByPHP, at(srvinfo.PathOK, entry))
			w.Lost.Strict = true
		}, "app-404", Seen, "404 ответило оно", ""},
		"журнал ошибок закрыт, а страница ошибки стандартная": {says(404, stock), "/about", func(w *srvinfo.Why) {
			w.Lost = lost(srvinfo.ByPHP, at(srvinfo.PathOK, entry))
			w.Unread = []srvinfo.WhyUnread{{What: srvinfo.WhyErrors + " /l/e.log", Why: srvinfo.Denied}}
		}, "unknown", Unknown, "нет прав", "передал запрос приложению"},
		"адрес закрыт в настройке": {says(404, own), "/old", func(w *srvinfo.Why) {
			w.Lost = srvinfo.WhyLost{Place: "/old", How: srvinfo.ByReturn, Code: 404}
		}, "route", Seen, "location /old { ... return 404; }", ""},
		"return под условием": {says(404, stock), "/about", func(w *srvinfo.Why) {
			w.Lost = lost(srvinfo.ByPHP, at(srvinfo.PathOK, entry))
			w.Lost.If = []int{404}
		}, "route", Near, "Возможная причина", "передал запрос"},
		"настройку поправили и не перечитали": {says(404, stock), "/price.html", func(w *srvinfo.Why) {
			mine(w, "", `[error] open() "/srv/old/price.html" failed (2: No such file or directory)`)
			w.Lost = lost(srvinfo.ByFile, at(srvinfo.PathOK, file))
			w.Lost.Said, w.Lost.ConfAt, w.Lost.WebAt, w.Lost.ConfFile = at(srvinfo.PathNone, "/srv/old/price.html"), ago(time.Minute), ago(time.Hour), "/etc/nginx/shop.conf"
		}, "stale", Seen, "systemctl reload nginx", "Файла этой страницы"},
		"файл на месте, и почему 404, не видно": {says(404, stock), "/price.html", func(w *srvinfo.Why) {
			mine(w, "", noFile)
			w.Lost = lost(srvinfo.ByFile, at(srvinfo.PathOK, file))
			w.Lost.Said = w.Lost.File
		}, "unseen", Unknown, "сейчас файл на месте", "клиенту"},
		"старые адреса через error_page": {says(404, own), "/about", func(w *srvinfo.Why) {
			mine(w, "", noFile)
			w.Lost = lost(srvinfo.ByPage, at(srvinfo.PathNone, root+"/about"))
		}, "app-404", Seen, "", "Файла этой страницы"},
		"файла нет, но nginx о нем и не писал": {says(404, own), "/orders/5", func(w *srvinfo.Why) {
			w.Lost = lost(srvinfo.ByFile, at(srvinfo.PathNone, root+"/orders/5"))
		}, "unknown", Unknown, "", "Файла этой страницы"},
		"настройку меняли, но отвечает приложение": {says(404, own), "/about", func(w *srvinfo.Why) {
			w.Lost = lost(srvinfo.ByPHP, at(srvinfo.PathOK, entry))
			w.Lost.ConfAt, w.Lost.WebAt, w.Lost.ConfFile = ago(time.Minute), ago(time.Hour), "/etc/nginx/shop.conf"
		}, "app-404", Seen, "менялся после того", "systemctl reload"},
		"одно из условий": {says(403, stock), "/", func(w *srvinfo.Why) {
			w.Lost = lost(srvinfo.ByPHP, at(srvinfo.PathOK, entry))
			w.Lost.If = []int{403, 405}
		}, "route", Near, "return 403", "передал запрос"},
		"PHP отдал бы свою страницу": {says(403, stock), "/", func(w *srvinfo.Why) {
			w.Lost = lost(srvinfo.ByPHP, at(srvinfo.PathOK, entry))
		}, "app-403", Near, "Возможная причина", ""},
		"PHP в контейнере": {says(404, &reach.Refusal{Said: reach.NoScript}), "/old.php", func(w *srvinfo.Why) {
			mine(w, "127.0.0.1:9000", "[error] Primary script unknown")
			w.Root, w.Lost = "/var/www/html", lost(srvinfo.ByPHP, at(srvinfo.PathNone, "/var/www/html/old.php"))
			w.Lost.Root = at(srvinfo.PathNone, "/var/www/html")
			w.Backends = []srvinfo.WhyBackend{{Addr: "127.0.0.1:9000", State: "listen", Program: "docker-proxy"}}
		}, "php-blind", Seen, "его диска отсюда не видно", "Папки сайта на сервере нет"},
		"open_basedir": {says(404, &reach.Refusal{Said: reach.NoOpen}), "/", func(w *srvinfo.Why) {
			mine(w, sock, "[error] Unable to open primary script: "+entry+" (Operation not permitted)")
			w.Lost = lost(srvinfo.ByPHP, at(srvinfo.PathOK, entry))
			w.Lost.Said = w.Lost.File
		}, "php-blind", Seen, "open_basedir", "прежнюю папку"},
		"настройка непонятна, приложения нет": {says(404, own), "/about", func(w *srvinfo.Why) {
			w.Lost, w.Backends = srvinfo.WhyLost{Root: at(srvinfo.PathOK, root)}, nil
		}, "unknown", Unknown, "", "ответило оно"},
		"настройка непонятна, приложение есть": {says(404, own), "/about", func(w *srvinfo.Why) {
			w.Lost = srvinfo.WhyLost{Root: at(srvinfo.PathOK, root)}
		}, "app-404", Near, "Возможная причина", ""},
		"нет и страницы ошибки": {says(404, stock), "/about", func(w *srvinfo.Why) {
			mine(w, "", `[error] open() "`+root+`/404.html" failed (2: No such file or directory)`)
			w.Lost = lost(srvinfo.ByTry, at(srvinfo.PathNone, root+"/about"))
			w.Lost.Page, w.Lost.NoPage = "/404.html", root+"/404.html"
		}, "nofile", Seen, "на сервере нет: " + root + "/about", "на сервере нет: " + root + "/404.html"},
		"страницы ошибки нет, а отвечало приложение": {says(404, stock), "/about", func(w *srvinfo.Why) {
			mine(w, "", `[error] open() "`+root+`/404.html" failed (2: No such file or directory)`)
			w.Lost = lost(srvinfo.ByProxy, srvinfo.WhyPath{})
			w.Lost.Page, w.Lost.NoPage = "/404.html", root+"/404.html"
		}, "app-404", Seen, "404 ответило оно", "Файла этой страницы"},
		"error_page без знака =": {says(404, own), "/about", func(w *srvinfo.Why) {
			mine(w, "", `[error] open() "`+root+`/about" failed (2: No such file or directory)`)
			w.Lost = lost(srvinfo.ByKept, at(srvinfo.PathNone, root+"/about"))
			w.Lost.Page = "/index.php"
		}, "kept", Seen, "не хватает знака =", "Файла этой страницы"},
		"отвечает то так, то так": {says(404, own), "/about", func(w *srvinfo.Why) {
			w.Lost = lost(srvinfo.ByProxy, srvinfo.WhyPath{})
			w.Logs[0].PageSince, w.Logs[0].Outages[0].Inside = ago(20*time.Hour), 6
		}, "app-404", Seen, "отказов 9 из 15 ответов", "Хороших ответов"},
		"отвечает чужой блок": {says(404, stock), "/", func(w *srvinfo.Why) {
			w.Block, w.Names = "default", []string{"blog.example.com"}
			w.Lost = lost(srvinfo.ByTry, at(srvinfo.PathNone, "/srv/blog/index.html"))
		}, "stranger", Seen, "blog.example.com", "Файла"},
		"сайт сам ограничивает запросы": {says(429, own), "/", func(*srvinfo.Why) {}, "limited-app", Seen, "сам сайт", ""},
		"нашего запроса в журнале нет": {says(404, stock), "/about", func(w *srvinfo.Why) {
			w.Lost = lost(srvinfo.ByFile, at(srvinfo.PathNone, root+"/about"))
			silence(w, time.Second)
		}, "moved", Unknown, "ответил не он", "Файла"},
	} {
		t.Run(name, func(t *testing.T) {
			w := prod()
			c.set(w)
			a, inside := Outside(Views{Site: "shop.example.com", Path: strings.TrimSuffix(c.page, "/"), First: c.r}, asked)
			if !inside {
				t.Fatalf("на сервер не пошел: %+v", a)
			}
			a = Inside(a, c.r, *w, Visit{Alias: "prod", Took: 3 * time.Second, Page: c.page})
			raw, _ := json.Marshal(a.Page())
			text := strings.NewReplacer(`\"`, `"`, `\u003e`, ">").Replace(string(raw))
			if a.Key != c.key || a.Sure != c.sure {
				t.Errorf("%s, %s; жду %s, %s\n%s", a.Key, a.Sure, c.key, c.sure, text)
			}
			if !strings.Contains(text, c.say) || c.not != "" && strings.Contains(text, c.not) {
				t.Errorf("жду %q и не жду %q:\n%s", c.say, c.not, text)
			}
		})
	}
}
