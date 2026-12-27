package why

import (
	"path"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/TimurTurdyev/tim/internal/srvinfo"
)

// frontSays: почему адрес страницы не дошел до index.php.
var frontSays = map[string]string{
	srvinfo.FrontOverride: "Apache не читает .htaccess: его не разрешает AllowOverride",
	srvinfo.FrontModule:   "в Apache не включен mod_rewrite, и правила из .htaccess не действуют",
	srvinfo.FrontEngine:   "правила в .htaccess выключены: нет строки RewriteEngine On",
	srvinfo.FrontNone:     "в папке сайта нет файла .htaccess",
}

// apacheRefused: то же, что refused, для Apache. О файле, которого нет, он в журнал не пишет, поэтому улика - настройка,
// .htaccess и диск, а проверяет их страница ошибки: стандартную, кроме самого Apache, подставить некому.
func (j *judge) apacheRefused() bool {
	l, status := &j.w.Lost, j.r.Status
	own, stock := j.r.Refusal.Own(), j.r.Refusal != nil && j.r.Refusal.Stock == "apache" && !j.w.Lost.Swapped
	app := l.How == srvinfo.ByPHP || l.How == srvinfo.ByProxy
	old := j.stale()
	ok := false
	switch {
	case status == 429:
		return own && !j.blindErrors() && j.say("limited-app", "Частые запросы ограничивает сам сайт: Apache отказов не записал")
	case own && l.Page == "" && (l.How == srvinfo.ByFile || l.How == srvinfo.ByReturn):
		return false // страница ошибки не от Apache, значит, путь запроса мы поняли неверно
	case l.How == srvinfo.ByReturn && l.Code == status:
		ok = j.apacheRule()
	case l.How == srvinfo.ByKept && status == 404:
		ok = j.kept()
	case old && (l.How == srvinfo.ByPHP && stock || l.How == srvinfo.ByFile && l.File.State == srvinfo.PathOK):
		return j.unread()
	case l.How == srvinfo.ByFile && status == 404 && l.Said.State == "" && !l.OwnErrors && !j.blindErrors():
		return false // при LogLevel info Apache написал бы об этом файле
	case (l.How == srvinfo.ByFile || l.Strict) && status == 404 && (l.File.Missing() || l.Root.Missing() || l.Root.State == srvinfo.PathEmpty):
		ok = j.noFile()
	case slices.Contains(l.If, status) && (!own || l.Page != ""):
		j.a.Proof = &Proof{Line: "RewriteRule ... с кодом " + strconv.Itoa(status) + ", перед ним RewriteCond", Source: "настройка Apache", At: time.Time{}}
		ok = j.say("route", "Сработало условие в настройке Apache или в .htaccess: оно отвечает кодом "+strconv.Itoa(status))
		j.a.Sure = Near
	case app && (own || !j.blindErrors()):
		if l.Swapped && !own {
			j.fact("Страницу ошибки подставил Apache: так задано в ProxyErrorOverride")
		}
		ok = j.byApp(!stock)
		if stock && (l.How == srvinfo.ByPHP || old) || slices.Contains(l.If, status) {
			j.a.Sure = Near
		}
	case l.How == "" && own && l.Page == "" && len(j.w.Backends) > 0 && !j.blindErrors():
		ok = j.byApp(own)
		j.a.Sure = Near
	}
	// Какая настройка в памяти Apache, не известно, а то, что сказано выше, - по настройке с диска.
	if ok && j.a.Sure == Seen && (old && l.RuleIn == "" || !l.ConfAt.IsZero() && l.WebAt.IsZero()) {
		j.a.Sure = Near
		if j.a.Key != "app-404" && j.a.Key != "app-403" {
			j.fact("Файл " + l.ConfFile + " менялся, а перечитал ли его Apache, не видно")
		}
	}
	return ok
}

// apacheRule: отказ прямо записан в настройке или в .htaccess.
func (j *judge) apacheRule() bool {
	l := j.w.Lost
	where, source := "в настройке Apache", "настройка Apache"
	if l.RuleIn != "" {
		where, source = "в .htaccess", l.RuleIn
	}
	name, _, _ := strings.Cut(l.Rule, " ")
	j.a.Proof = &Proof{Line: l.Rule, Source: source, At: time.Time{}}
	return j.say("route", "Адрес закрыт "+where+": "+name+" отвечает кодом "+strconv.Itoa(l.Code))
}

// past: открывалась ли страница раньше и что с тех пор стало: loaded - Apache за это время перечитал настройку, same - настройка
// прежняя, files - менялась папка, где лежала страница, root - сама папка сайта, still - она прежняя.
type past struct{ opened, loaded, same, files, root, still bool }

func (j *judge) past() (p past) {
	l := j.log()
	if l == nil || j.w.Shared || j.w.Block == "default" {
		return p
	}
	var o srvinfo.WhyOutage
	for _, x := range l.Outages {
		if x.Of == srvinfo.Main {
			o = x
		}
	}
	if o.Before.IsZero() || o.From.IsZero() {
		return p
	}
	from, to := o.Before.Add(-2*time.Second), o.From.Add(2*time.Second)
	within := func(at time.Time) bool { return !at.Before(from) && !at.After(to) }
	at := j.w.Lost.WebAt
	p.opened, p.loaded, p.same = true, within(at), !at.IsZero() && at.Before(from)
	for _, m := range j.w.Lost.Moves {
		switch {
		case m.What == "dir" && m.At.Before(from):
			p.still = true
		case !within(m.At):
		case m.What == "in":
			p.files = true
		case m.What == "dir":
			p.root = true
		default: // новая версия сайта: сменились и страницы, и .htaccess
			p.files, p.root = true, true
		}
	}
	return p
}

// kept: файла нет, и страницу ошибки собирает index.php. Так устроен вход сайта - или файл просто удалили.
func (j *judge) kept() bool {
	p, l := j.past(), j.w.Lost
	if p.opened && !p.loaded && p.files {
		return j.noFile()
	}
	if p.same {
		j.byApp(true)
		j.a.Sure = Near
		return true
	}
	j.a.Proof = &Proof{Line: "ErrorDocument 404 " + l.Page, Source: "настройка Apache", At: time.Time{}}
	j.say("kept", "Страницу собирает приложение, но через ErrorDocument: код 404 остается, если оно само не назовет другой")
	if !p.loaded || p.files {
		j.fact("Если другие такие страницы открываются, дело не в настройке: этой страницы нет в самом сайте")
		j.a.Sure = Near
	}
	return true
}

// covered: адрес страницы отдан другой папке через Alias, часто общий для всего сервера.
func (j *judge) covered(f srvinfo.WhyPath) bool {
	l := j.w.Lost
	if l.Hidden == "" {
		return false
	}
	if p := j.past(); p.opened && !p.loaded {
		j.fact("В папке сайта есть " + l.Hidden + ", но адрес " + l.Place + " в настройке Apache отдан другой папке: " + l.Alias)
		return false
	}
	j.a.Proof = &Proof{Line: "Alias " + l.Place + " " + l.Alias, Source: "настройка Apache", At: time.Time{}}
	j.fact("Файл " + l.Hidden + " на месте, а " + f.Path + " на сервере нет")
	return j.say("covered", "Файл страницы лежит в папке сайта, но адрес "+l.Place+" в настройке Apache отдан другой папке: "+l.Alias)
}

// apacheStranger: своего блока у сайта нет, и отвечает блок другого. Что у того нет такой страницы, о нашем сайте не говорит.
func (j *judge) apacheStranger() bool {
	if !j.missing() || j.w.Block != "default" || j.w.Unnamed || !j.reached() || len(j.w.Names) == 0 || !strings.Contains(j.w.Names[0], ".") {
		return false
	}
	name := j.w.Names[0]
	if strings.TrimPrefix(name, "www.") == strings.TrimPrefix(j.a.Site, "www.") {
		return false
	}
	if j.r.Refusal.Own() && j.w.Lost.How != srvinfo.ByFile {
		j.fact("Если так и задумано, и сайт у них один, то этой страницы нет в нем самом")
	}
	return j.say("stranger", "Для этого имени в Apache нет своего блока, и отвечает блок другого сайта, "+name)
}

// front: файла и не должно быть, страницу собирает index.php, но адрес до него не дошел.
func (j *judge) front() bool {
	l := j.w.Lost
	if j.w.Web != srvinfo.Apache || len(l.Front) == 0 || j.page() == "/" || !slices.Contains([]string{"", ".html", ".htm"}, path.Ext(j.page())) {
		return false
	}
	known := l.App != "" && l.App != "spa" // собирает ли сайт такие страницы сам
	switch l.Front[0] {
	case srvinfo.FrontRules:
		if known || path.Ext(j.page()) == "" {
			j.fact("Правил, которые передают такие адреса в index.php, в " + l.FrontIn + " нет")
		}
		return false
	case srvinfo.FrontNone:
		if !known {
			if path.Ext(j.page()) == "" {
				j.fact("Файла .htaccess в папке сайта нет, и такие адреса в index.php не передаются")
			}
			return false
		}
	}
	var why []string
	for _, x := range l.Front {
		why = append(why, frontSays[x])
	}
	reason := strings.Join(why, ", и ")
	sure := j.frontSure()
	if sure == Unknown {
		j.fact("Адреса, для которых нет файла, до самого сайта не доходят: " + reason)
		return false
	}
	if l.Spare != "" && l.Front[0] == srvinfo.FrontNone {
		j.fact("Рядом лежит " + l.Spare + ", но Apache читает только .htaccess")
	}
	if slices.Contains(l.Front, srvinfo.FrontModule) && j.w.WebUnit == "apache2" {
		j.remote("включить модуль", "a2enmod rewrite", "")
		j.remote("перезапустить Apache", "systemctl restart", j.w.WebUnit)
	}
	line := "нет " + l.FrontIn
	if l.Front[0] != srvinfo.FrontNone {
		line = "не действует " + l.FrontIn
	}
	j.a.Proof = &Proof{Line: line, Source: "диск", At: j.w.Now}
	j.fact("Файла " + l.File.Path + " на сервере нет, а без этих правил Apache отдает только файлы")
	j.say("front", "Адрес страницы не дошел до сайта: "+reason)
	j.a.Sure = sure
	return true
}

// frontSure: в правилах ли дело. Страница открывалась при тех же правилах - значит, она была файлом, и правила ни при чем.
func (j *judge) frontSure() string {
	l, p := j.w.Lost, j.past()
	bare := path.Ext(j.page()) == ""
	config := slices.Contains(l.Front, srvinfo.FrontOverride) || slices.Contains(l.Front, srvinfo.FrontModule)
	none := l.Front[0] == srvinfo.FrontNone
	changed := config && p.loaded || !config && p.root
	switch {
	case !p.opened && (!bare || none && l.App == "wordpress" && l.Spare == ""): // WordPress живет и без правил, с адресами вида /?p=5
		return Near
	case p.opened && !changed && (config && p.same || none && p.still || p.files && !bare):
		return Unknown
	case bare, changed && !p.files:
		return Seen
	}
	return Near
}
