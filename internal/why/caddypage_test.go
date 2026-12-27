package why

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/TimurTurdyev/tim/internal/reach"
	"github.com/TimurTurdyev/tim/internal/srvinfo"
)

// Почему страницы нет у сайта на Caddy: по настройке, диску и заголовкам ответа. Где они спорят - не знаем.
func TestCaddyMissing(t *testing.T) {
	const root = "/srv/shop"
	bare, own, through, stock := &reach.Refusal{Empty: true}, &reach.Refusal{}, &reach.Refusal{Passed: true}, &reach.Refusal{Passed: true, Stock: "nginx"}
	at := func(state, path string) srvinfo.WhyPath {
		p := srvinfo.WhyPath{State: state, Path: path}
		if p.Missing() {
			p.Part = path
		}
		return p
	}
	lost := func(how string, f srvinfo.WhyPath) srvinfo.WhyLost {
		return srvinfo.WhyLost{How: how, Root: at(srvinfo.PathOK, root), Index: "index.html", File: f, OwnErrors: true}
	}
	gone, there := at(srvinfo.PathNone, root+"/price.html"), at(srvinfo.PathOK, root+"/price.html")
	edited := func(l *srvinfo.WhyLost, dropped string) {
		l.ConfAt, l.WebAt, l.ConfFile, l.Dropped = ago(time.Minute), ago(time.Hour), "/etc/caddy/Caddyfile", dropped
	}
	for name, c := range map[string]struct {
		status    int
		body      *reach.Refusal
		page      string
		set       func(w *srvinfo.Why, l *srvinfo.WhyLost)
		key, sure string
		say, not  string // что обязано быть в ответе и чего быть не должно
	}{
		"файла нет": {404, bare, "/price.html", func(_ *srvinfo.Why, l *srvinfo.WhyLost) { *l = lost(srvinfo.ByFile, gone) }, "nofile", Seen, "нет " + root + "/price.html", "ответило оно"},
		"файла нет, а ответ пришел от приложения": {404, through, "/price.html", func(_ *srvinfo.Why, l *srvinfo.WhyLost) { *l = lost(srvinfo.ByFile, gone) }, "unknown", Unknown, "", "Файла этой страницы"},
		"файла нет, а ответ с чужим текстом":      {404, own, "/price.html", func(_ *srvinfo.Why, l *srvinfo.WhyLost) { *l = lost(srvinfo.ByFile, gone) }, "unknown", Unknown, "", "Файла этой страницы"},
		"страницу ошибки собирает приложение": {404, through, "/price.html", func(_ *srvinfo.Why, l *srvinfo.WhyLost) {
			*l = lost(srvinfo.ByFile, gone)
			l.Page = "handle_errors"
		}, "nofile", Seen, "нет " + root + "/price.html", "ответило оно"},
		"одностраничное приложение": {404, bare, "/profile", func(_ *srvinfo.Why, l *srvinfo.WhyLost) {
			*l = lost(srvinfo.ByFile, at(srvinfo.PathNone, root+"/profile"))
			l.App = "spa"
		}, "nofile", Seen, "try_files {path} /index.html", "$uri"},
		"сайт на PHP без php_fastcgi": {404, bare, "/catalog", func(_ *srvinfo.Why, l *srvinfo.WhyLost) {
			*l = lost(srvinfo.ByFile, at(srvinfo.PathNone, root+"/catalog"))
			l.Index, l.Other = "", "index.php"
		}, "nofile", Seen, "php_fastcgi", "$uri"},
		"файл на месте": {404, bare, "/price.html", func(_ *srvinfo.Why, l *srvinfo.WhyLost) { *l = lost(srvinfo.ByFile, there) }, "unknown", Unknown, "он на месте", "Файла этой страницы"},
		"лишняя черта": {404, bare, "/price.html/", func(_ *srvinfo.Why, l *srvinfo.WhyLost) {
			*l = lost(srvinfo.ByFile, there)
			l.Slash = true
		}, "nofile", Seen, "лишняя косая черта", "на месте"},
		"главная не проходит через try_files": {404, bare, "/", func(_ *srvinfo.Why, l *srvinfo.WhyLost) {
			*l = lost(srvinfo.ByTry, srvinfo.WhyPath{State: srvinfo.PathDir, Path: root, Part: "index.html"})
			l.Folder, l.Top = true, true
		}, "misset", Seen, "Без =404 в конце", "нет главной страницы"},
		"папка сайта пуста": {404, bare, "/", func(_ *srvinfo.Why, l *srvinfo.WhyLost) {
			*l = lost(srvinfo.ByFile, at(srvinfo.PathDir, root))
			l.Root, l.Index = at(srvinfo.PathEmpty, root), ""
		}, "noroot", Seen, "Папка сайта на сервере пуста", "root в настройке"},
		"root на папку выше": {404, bare, "/", func(_ *srvinfo.Why, l *srvinfo.WhyLost) {
			*l = lost(srvinfo.ByFile, at(srvinfo.PathDir, root))
			l.Index, l.Below = "", "dist/index.html"
		}, "noindex", Seen, "глубже, в " + root + "/dist", ""},
		"root не задан": {404, bare, "/price.html", func(_ *srvinfo.Why, l *srvinfo.WhyLost) {
			*l = lost(srvinfo.ByFile, at(srvinfo.PathNone, "/price.html"))
			l.Root, l.Homeless = at(srvinfo.PathOK, "/"), true
		}, "misset", Seen, "root в его настройке не задан", ""},
		"правило": {404, bare, "/old/x", func(_ *srvinfo.Why, l *srvinfo.WhyLost) {
			*l = srvinfo.WhyLost{How: srvinfo.ByReturn, Code: 404, Place: "/old/*"}
		}, "route", Seen, "/old/* - respond 404", "return"},
		"правило без текста, а текст пришел": {404, own, "/old/x", func(_ *srvinfo.Why, l *srvinfo.WhyLost) {
			*l = srvinfo.WhyLost{How: srvinfo.ByReturn, Code: 404, Place: "/old/*"}
		}, "unknown", Unknown, "", "закрыт в настройке"},
		"правило с другим кодом": {404, bare, "/old/x", func(_ *srvinfo.Why, l *srvinfo.WhyLost) {
			*l = srvinfo.WhyLost{How: srvinfo.ByReturn, Code: 410, Place: "/old/*"}
		}, "unknown", Unknown, "", "закрыт в настройке"},
		"правило под условием": {404, bare, "/x", func(_ *srvinfo.Why, l *srvinfo.WhyLost) {
			*l = srvinfo.WhyLost{How: srvinfo.ByProxy, To: []string{"127.0.0.1:3000"}, If: []int{404}}
		}, "unknown", Unknown, "", "ответило оно"},
		"под условием, но видно, что ответило приложение": {404, through, "/x", func(_ *srvinfo.Why, l *srvinfo.WhyLost) {
			*l = srvinfo.WhyLost{How: srvinfo.ByProxy, To: []string{"127.0.0.1:3000"}, If: []int{404}}
		}, "app-404", Seen, "404 ответило оно", ""},
		"приложению отрезали начало адреса": {404, through, "/api/users", func(_ *srvinfo.Why, l *srvinfo.WhyLost) {
			*l = srvinfo.WhyLost{How: srvinfo.ByProxy, To: []string{"127.0.0.1:3000"}, Sent: "/users"}
		}, "app-404", Seen, "/users вместо /api/users", ""},
		"за Caddy другой веб-сервер": {404, stock, "/x", func(_ *srvinfo.Why, l *srvinfo.WhyLost) {
			*l = srvinfo.WhyLost{How: srvinfo.ByProxy, To: []string{"127.0.0.1:8080"}}
		}, "app-404", Seen, "стоит еще один веб-сервер", "подставил"},
		"служба входа или приложение": {403, through, "/x", func(_ *srvinfo.Why, l *srvinfo.WhyLost) {
			*l = srvinfo.WhyLost{How: srvinfo.ByProxy, To: []string{"127.0.0.1:3001", "unix:/run/shop.sock"}, OneOf: true}
		}, "app-403", Seen, "127.0.0.1:3001 или /run/shop.sock", "Страницу закрывает сам сайт"},
		"общего входа нет": {404, bare, "/profile", func(_ *srvinfo.Why, l *srvinfo.WhyLost) {
			*l = lost(srvinfo.ByFile, at(srvinfo.PathNone, root+"/index.html"))
			l.Entry, l.Index = true, ""
		}, "noindex", Seen, "На сервере нет главного файла сайта: " + root + "/index.html", "Файла этой страницы"},
		"общий вход с другим именем": {404, bare, "/profile", func(_ *srvinfo.Why, l *srvinfo.WhyLost) {
			*l = lost(srvinfo.ByTry, at(srvinfo.PathNone, root+"/200.html"))
			l.Entry, l.Top = true, true
		}, "nofile", Seen, "отдает по таким адресам: " + root + "/200.html", "главного файла"},
		"правило для тех, кого нет": {404, own, "/price.html", func(_ *srvinfo.Why, l *srvinfo.WhyLost) {
			*l = lost(srvinfo.ByFile, gone)
			l.Ruled, l.Worded, l.App = true, true, "spa"
		}, "nofile", Seen, "отвечает сам: respond 404", "закрыт"},
		"то же с кодом 403": {403, bare, "/price.html", func(_ *srvinfo.Why, l *srvinfo.WhyLost) {
			*l = lost(srvinfo.ByFile, gone)
			l.Ruled, l.Erred = true, true
		}, "nofile", Seen, "отвечает сам: error 403", "закрыт"},
		"правило не считает папку файлом": {404, bare, "/", func(_ *srvinfo.Why, l *srvinfo.WhyLost) {
			*l = lost(srvinfo.ByFile, srvinfo.WhyPath{State: srvinfo.PathDir, Path: root, Part: "index.html"})
			l.Ruled = true
		}, "misset", Seen, "не хватает {path}/index.html", "нет главной страницы"},
		"правило, пока лежит файл": {404, bare, "/x", func(_ *srvinfo.Why, l *srvinfo.WhyLost) {
			*l = srvinfo.WhyLost{How: srvinfo.ByReturn, Code: 404, While: root + "/sale.flag"}
		}, "route", Seen, "пока на сервере есть файл " + root + "/sale.flag", "не достался"},
		"try_files не ищет папку": {404, bare, "/", func(_ *srvinfo.Why, l *srvinfo.WhyLost) {
			*l = lost(srvinfo.ByTry, srvinfo.WhyPath{State: srvinfo.PathDir, Path: root, Part: "index.html"})
		}, "misset", Seen, "не хватает {path}/index.html", "нет главной страницы"},
		"папка задана службе, а не в настройке": {404, bare, "/price.html", func(_ *srvinfo.Why, l *srvinfo.WhyLost) {
			*l = lost(srvinfo.ByFile, gone)
			l.Homeless = true
		}, "nofile", Seen, "в своей рабочей папке: " + root, "не знает, где папка сайта"},
		"код мог поставить Caddy": {404, through, "/x", func(_ *srvinfo.Why, l *srvinfo.WhyLost) {
			*l = srvinfo.WhyLost{To: []string{"127.0.0.1:3000"}, Swapped: true}
		}, "swap", Unknown, "404 мог поставить и сам Caddy", "ответило оно"},
		"код поставлен на все ответы": {404, through, "/x", func(_ *srvinfo.Why, l *srvinfo.WhyLost) {
			*l = srvinfo.WhyLost{How: srvinfo.ByKept}
		}, "kept", Seen, "так задано в replace_status", "ответило оно"},
		"отказала служба входа": {404, through, "/x", func(_ *srvinfo.Why, l *srvinfo.WhyLost) {
			*l = srvinfo.WhyLost{To: []string{"127.0.0.1:9091"}, Gate: true}
		}, "gate", Seen, "закрывает служба входа 127.0.0.1:9091", "Страницы с таким адресом на сайте нет"},
		"кто-то из программ, и одна не названа": {404, through, "/x", func(_ *srvinfo.Why, l *srvinfo.WhyLost) {
			*l = srvinfo.WhyLost{How: srvinfo.ByProxy, To: []string{"?", "127.0.0.1:9091"}, OneOf: true}
		}, "one-of", Seen, "127.0.0.1:9091 или приложение, адрес которого прямо не назван", "Страницы с таким адресом на сайте нет"},
		"где-то по дороге служба входа": {404, through, "/x", func(_ *srvinfo.Why, l *srvinfo.WhyLost) {
			*l = srvinfo.WhyLost{Gate: true}
		}, "one-of", Seen, "служба входа или приложение", "ответило оно"},
		"папка закрыта": {403, bare, "/price.html", func(_ *srvinfo.Why, l *srvinfo.WhyLost) {
			*l = lost(srvinfo.ByFile, there)
			l.Barred = root
		}, "perm", Seen, "нет прав на " + root, ""},
		"настройку поправили и не перечитали": {404, bare, "/price.html", func(_ *srvinfo.Why, l *srvinfo.WhyLost) {
			*l = lost(srvinfo.ByFile, gone)
			edited(l, root)
		}, "stale", Seen, "systemctl reload caddy", "Файла этой страницы"},
		"поправили, и Caddy ее не принял": {404, bare, "/price.html", func(w *srvinfo.Why, l *srvinfo.WhyLost) {
			*l = lost(srvinfo.ByFile, gone)
			edited(l, root)
			w.Reload = srvinfo.WhyNote{At: ago(time.Minute), Text: "Caddyfile:9: unrecognized directive: encod"}
		}, "stale", Seen, "он ее не принял", "Файла этой страницы"},
		"поправили другое место": {404, bare, "/price.html", func(_ *srvinfo.Why, l *srvinfo.WhyLost) {
			*l = lost(srvinfo.ByFile, gone)
			edited(l, "")
		}, "nofile", Seen, "нет " + root + "/price.html", "работает с прежней"},
	} {
		t.Run(name, func(t *testing.T) {
			w := caddied()
			w.Root = root
			c.set(w, &w.Lost)
			r := code5(c.status)
			r.Refusal = c.body
			a, inside := Outside(Views{Site: "shop.example.com", Path: strings.TrimSuffix(c.page, "/"), First: r}, asked)
			if !inside {
				t.Fatalf("на сервер не пошел: %+v", a)
			}
			a = Inside(a, r, *w, Visit{Alias: "prod", Took: 3 * time.Second, Page: c.page})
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
