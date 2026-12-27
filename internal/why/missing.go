package why

import (
	"cmp"
	"path"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/TimurTurdyev/tim/internal/reach"
	"github.com/TimurTurdyev/tim/internal/srvinfo"
	"github.com/TimurTurdyev/tim/internal/ui"
)

// shutDir: PHP не пускает к файлу его же настройка.
const shutDir = "basedir"

// same: чего нет на диске или в настройке, того нет ни для кого.
var same = []string{"noroot", "nofile", "case", "noindex", "route", "misset", "stale", "stranger", "php-old", "php-blind", "kept", "front", "covered"}

// missing: сайт говорит, что страницы нет.
func (j *judge) missing() bool {
	return j.kind == code && (j.r.Status == 404 || j.r.Status == 410)
}

// page: какую страницу открывали, без параметров. На сервере это могла быть уже следующая после перенаправления.
func (j *judge) page() string {
	p, _, _ := strings.Cut(j.Page, "?")
	return cmp.Or(p, "/")
}

// refused: в журнале ошибок об отказе ничего нет, и кто его дал, видно по настройке, диску и самой странице ошибки.
func (j *judge) refused() bool {
	l, body, status := &j.w.Lost, j.r.Refusal, j.r.Status
	if j.kind != code || status/100 != 4 {
		return false
	}
	if body != nil && body.Said != "" {
		return j.noScript(body.Said)
	}
	switch j.w.Web {
	case srvinfo.Apache:
		return j.apacheRefused()
	case srvinfo.Caddy:
		return j.refusedByCaddy()
	}
	own := body.Own()
	silent := l.Said.State == "" && !j.blindErrors() // веб-сервер ни о каком файле не писал, хотя написал бы
	app := l.How == srvinfo.ByPHP || l.How == srvinfo.ByProxy || l.How == srvinfo.ByPage
	switch {
	case status == 429:
		if own && !j.blindErrors() {
			return j.say("limited-app", "Частые запросы ограничивает сам сайт: "+j.web()+" отказов не записал")
		}
		return false
	case l.How == srvinfo.ByReturn && l.Code == status:
		j.setting("return " + strconv.Itoa(status))
		return j.say("route", "Адрес закрыт в настройке "+j.web()+": return "+strconv.Itoa(status))
	case l.How == srvinfo.ByInternal && status == 404:
		j.setting("internal")
		return j.say("route", "Адрес закрыт в настройке "+j.web()+": он только для внутренних переходов")
	case l.How == srvinfo.ByKept && status == 404:
		j.setting("error_page 404 " + l.Page)
		return j.say("kept", "Страницу собирает приложение, но "+j.web()+" отдает ее с кодом 404, какой бы она ни была: в error_page не хватает знака =")
	case j.stale() && (app && !own || (l.How == srvinfo.ByTry || l.How == srvinfo.ByFile) && l.File.State == srvinfo.PathOK):
		return j.unread()
	case l.How == srvinfo.ByFile && silent && !l.OwnErrors, l.Strict && own && l.Page == "" && l.File.Missing():
		return false // не найдя файла, nginx написал бы об этом, а страница ошибки была бы его
	case (l.How == srvinfo.ByTry || l.How == srvinfo.ByFile || l.Strict) && status == 404 && (l.File.Missing() || l.Root.Missing() || l.Root.State == srvinfo.PathEmpty):
		return j.noFile()
	case l.How == srvinfo.ByTry && status == 404 && l.File.State == srvinfo.PathDir && l.Folder:
		return j.say("nofile", "В папке этой страницы нет главного файла: "+l.File.Path)
	case l.How == srvinfo.ByTry && status == 404 && l.File.State == srvinfo.PathDir:
		j.setting("try_files ...")
		return j.say("route", "Адрес ведет в папку, а в настройке "+j.web()+" try_files ищет только файл: не хватает $uri/")
	case slices.Contains(l.If, status) && (!own || l.Page != ""):
		j.setting("if (...) { return " + strconv.Itoa(status) + "; }")
		j.say("route", "Сработало условие в настройке "+j.web()+": return "+strconv.Itoa(status))
		j.a.Sure = Near
		return true
	case app && (own || !j.blindErrors()):
		j.byApp(own)
		if l.How == srvinfo.ByPHP && !own || slices.Contains(l.If, status) { // PHP не отдает стандартную страницу nginx
			j.a.Sure = Near
		}
		return true
	case l.How == "" && own && l.Page == "" && len(j.w.Backends) > 0 && !j.blindErrors():
		j.byApp(own)
		j.a.Sure = Near
		return true
	}
	return false
}

// setting: доказательство - строка настройки.
func (j *judge) setting(what string) {
	if p := j.w.Lost.Place; p != "" {
		what = "location " + p + " { ... " + strings.TrimSuffix(what, ";") + "; }"
	}
	j.a.Proof = &Proof{Line: what, Source: "настройка " + j.web(), At: time.Time{}}
}

func (j *judge) onDisk(line string) {
	if j.a.Proof == nil {
		j.a.Proof = &Proof{Line: line, Source: "диск", At: j.w.Now}
	}
}

// byApp: запрос дошел до приложения, и отказало оно.
func (j *judge) byApp(own bool) bool {
	l := j.w.Lost
	if j.stale() {
		j.fact("Файл " + l.ConfFile + " менялся после того, как " + j.web() + " его прочитал")
	}
	if !own {
		j.fact("Страница ошибки стандартная: ее подставил " + j.web() + ", либо за ним стоит еще один")
	}
	if j.r.Status == 403 {
		return j.say("app-403", "Страницу закрывает сам сайт: "+j.web()+" передал запрос приложению, и отказало оно")
	}
	what := "Такой страницы нет в самом сайте"
	if j.page() == "/" {
		what = "Главной страницы нет в самом сайте"
	}
	switch {
	case l.StaleRoutes:
		j.fact("Кэш маршрутов Laravel старше самих маршрутов: новых адресов сайт не знает")
		j.todo("обновить кэш маршрутов в папке сайта: php artisan route:cache", "")
	case l.App == "wordpress" && j.page() != "/":
		j.fact("Если не открываются и другие записи, в WordPress помогает заново сохранить постоянные ссылки")
	}
	return j.say("app-404", what+": "+j.web()+" передал запрос приложению, и "+strconv.Itoa(j.r.Status)+" ответило оно")
}

// stale: настройка на диске новее той, с которой работает веб-сервер.
func (j *judge) stale() bool {
	l := j.w.Lost
	return !l.WebAt.IsZero() && l.ConfAt.After(l.WebAt.Add(2*time.Second))
}

func (j *judge) unread() bool {
	l := j.w.Lost
	j.a.Proof = &Proof{Line: l.ConfFile + " изменен в " + stamp(l.ConfAt, j.a.Asked) + ", а " + j.web() + " работает с настройкой от " + stamp(l.WebAt, j.a.Asked), Source: "диск", At: l.ConfAt}
	j.check()
	j.remote("перечитать настройку", "systemctl reload", j.w.WebUnit)
	j.say("stale", "Настройку "+j.web()+" поправили, но он работает с прежней")
	if l.ConfSoft {
		j.a.Sure = Near
	}
	return true
}

// noFile: веб-сервер искал файл и не нашел.
func (j *judge) noFile() bool {
	l := j.w.Lost
	f := l.Said
	if f.State == "" {
		f = l.File
	}
	if j.stale() && (l.File.State == srvinfo.PathOK || l.Said.State != "" && (l.How == srvinfo.ByPHP || l.How == srvinfo.ByProxy)) {
		return j.unread()
	}
	// Папка сайта ни при чем, если файл искали в другом месте.
	if (f.Path == "" || l.Root.Path == "" || strings.HasPrefix(f.Path+"/", l.Root.Path+"/")) && j.noRoot() {
		return true
	}
	switch {
	case f.State == srvinfo.PathOK, f.State == srvinfo.PathDir && f.Part != "":
		if j.w.Web == srvinfo.Apache {
			j.fact("Так бывает, когда файл появился только что")
		} else {
			j.fact("Так бывает, когда " + j.web() + " запомнил прежний ответ (open_file_cache) или файл появился только что")
		}
		return j.unsure("unseen", j.web()+" не нашел "+f.Path+", хотя сейчас файл на месте")
	case !f.Missing():
		if j.a.Proof != nil {
			return j.say("nofile", j.web()+" не нашел файл этой страницы")
		}
		return false
	}
	if j.noEntry(f) || j.noMain(f) || j.covered(f) || j.front() {
		return true
	}
	j.onDisk("нет " + f.Part)
	text := "Файла этой страницы на сервере нет: " + f.Path
	switch {
	case f.State == srvinfo.PathLink:
		text = "Вместо файла страницы ссылка в никуда: " + f.Part + " указывает на " + f.To
	case l.Alias != "" && !strings.HasSuffix(l.Alias, "/") && strings.HasSuffix(l.Place, "/") && strings.HasPrefix(f.Path, l.Alias):
		if j.w.Web == srvinfo.Apache {
			j.fact("Путь слипся: в Alias " + l.Place + " " + l.Alias + " у папки нет косой черты в конце")
		} else {
			j.fact("Путь слипся: у alias " + l.Alias + " в location " + l.Place + " нет косой черты в конце")
		}
	case l.Alike != "":
		j.fact("На диске есть " + l.Alike + ": для сервера большие и маленькие буквы - разные имена")
		return j.say("case", text)
	case strings.HasSuffix(j.page(), "%20"):
		j.fact("В конце адреса лишний пробел")
	case strings.HasSuffix(j.page(), "/") && l.Slash:
		j.fact("Есть файл " + path.Dir(f.Part) + ": в конце адреса лишняя косая черта")
	case f.Part != f.Path:
		j.fact("Нет уже " + f.Part)
	}
	if len(l.Near) > 0 {
		j.fact("Рядом лежит " + strings.Join(l.Near, ", ") + ", но расширение к адресу " + j.web() + " сам не добавляет")
	}
	if l.NoPage != "" {
		j.fact("Нет и страницы ошибки, которую " + j.web() + " хотел показать: " + l.NoPage)
	}
	j.fallback()
	return j.say("nofile", text)
}

// noMain: нет не самой страницы, а общего входа, через который сайт отдает все свои адреса.
func (j *judge) noMain(f srvinfo.WhyPath) bool {
	base := path.Base(f.Path)
	if base != "index.php" && (base != "index.html" || path.Dir(f.Path) != j.w.Lost.Root.Path) || base == path.Base(j.page()) {
		return false
	}
	j.onDisk("нет " + f.Part)
	j.deeper()
	return j.say("noindex", "На сервере нет главного файла сайта: "+f.Path)
}

// fallback: запрос искал только файл, а у сайта есть общий вход, который знает и остальные адреса.
func (j *judge) fallback() {
	l, p := j.w.Lost, j.page()
	if j.w.Web == srvinfo.Caddy {
		j.caddyFallback()
		return
	}
	if l.How == srvinfo.ByFile && l.Index == "" && l.Alias == "" && j.w.Web == srvinfo.Apache {
		j.deeper()
	}
	if l.How != srvinfo.ByFile || p == "/" || l.Index == "" {
		return
	}
	switch {
	case j.w.Web == srvinfo.Apache:
		if path.Ext(p) == "" && len(l.Front) == 0 && l.App == "spa" {
			j.fact("Это одностраничное приложение: такие адреса должен получать index.html, а в настройке не хватает FallbackResource /index.html")
		}
	case strings.HasPrefix(l.Place, "~") && l.Index == "index.php":
		j.fact("За этот адрес отвечает location " + l.Place + ", поэтому до самого сайта запрос не дошел")
	case path.Ext(p) != "":
	case l.Index == "index.php":
		j.fact("Такие адреса в настройке не передаются в index.php. Если страницы собирает сам сайт, не хватает try_files $uri $uri/ /index.php?$args")
	case l.App == "spa":
		j.fact("Это одностраничное приложение: такие адреса должен получать index.html, а в настройке не хватает try_files $uri /index.html")
	}
}

// noRoot: самой папки сайта нет, или она пуста.
func (j *judge) noRoot() bool {
	r := j.w.Lost.Root
	if j.w.Root != "" && r.Path != path.Clean(j.w.Root) { // у location бывает и своя папка
		return false
	}
	switch r.State {
	case srvinfo.PathNone:
		j.onDisk("нет " + r.Part)
		if r.Part != r.Path {
			j.fact("Нет уже " + r.Part)
		}
		return j.say("noroot", "Папки сайта на сервере нет: "+r.Path)
	case srvinfo.PathLink:
		j.onDisk(r.Part + " -> " + r.To)
		return j.say("noroot", "Папка сайта ведет в никуда: "+r.Part+" указывает на "+r.To+", а этого на сервере нет")
	case srvinfo.PathFile:
		return j.say("noroot", "Вместо папки сайта на сервере файл: "+r.Path)
	case srvinfo.PathEmpty:
		j.onDisk("папка пуста: " + r.Path)
		return j.say("noroot", "Папка сайта на сервере пуста: "+r.Path)
	}
	return false
}

// noIndex: в папке нет страницы, которую отдают по адресу самой папки.
func (j *judge) noIndex(text string) bool {
	if j.page() != "/" {
		return j.say("nofile", "В папке этой страницы нет главного файла, а показывать список файлов "+j.web()+" не разрешено")
	}
	if j.noRoot() {
		return true
	}
	j.deeper()
	return j.say("noindex", text)
}

// deeper: главная страница есть, но не там, где ее ищут, или под другим именем.
func (j *judge) deeper() {
	switch l := j.w.Lost; {
	case l.Below != "":
		dir, name := path.Split(l.Below)
		root := "root"
		if j.w.Web == srvinfo.Apache {
			root = "DocumentRoot"
		}
		j.fact(name + " лежит глубже, в " + path.Join(l.Root.Path, dir) + ": похоже, " + root + " в настройке должен указывать туда")
	case l.Other == "index.php" && j.w.Web == srvinfo.Caddy:
		j.fact("В папке сайта есть index.php, но этот адрес достался file_server, а не php_fastcgi")
	case l.Other != "":
		index := "index"
		if j.w.Web == srvinfo.Apache {
			index = "DirectoryIndex"
		}
		j.fact("В папке сайта есть " + l.Other + ", но в настройке " + index + " его не называет")
	}
}

// noScript: до PHP запрос дошел, но файл сайта он не открыл. said - чем ответил PHP.
func (j *judge) noScript(said string) bool {
	l := j.w.Lost
	f := l.Said
	if f.State == "" && l.How == srvinfo.ByPHP {
		f = l.File
	}
	away := j.phpAway()
	if !away && j.stale() && l.How == srvinfo.ByPHP && l.File.State == srvinfo.PathOK && (l.Said.State == "" || l.Said.Path != l.File.Path) {
		return j.unread()
	}
	name := "файл сайта"
	if f.Path != "" {
		name += " " + f.Path
	}
	switch {
	case said == shutDir:
		j.fact("Папки, с которыми PHP разрешено работать, задает open_basedir")
		return j.say("php-blind", "PHP запрещено открывать "+name)
	case said == reach.NoAccess && (away || f.State == ""):
		return j.say("perm", "PHP отказался открыть "+name+": нет прав, или файлы с таким расширением ему не разрешены (security.limit_extensions)")
	case said == reach.NoAccess:
		return j.say("perm", "PHP не может прочитать "+name+": нет прав")
	case away:
		j.fact("PHP работает в контейнере или на другом сервере, и его диска отсюда не видно")
		return j.say("php-blind", "PHP не находит файл сайта у себя на диске")
	case j.noRoot():
		return true
	case f.Missing():
		return j.noMain(f) || j.say("nofile", "Файла этой страницы на сервере нет: "+f.Path)
	case said == reach.NoOpen && (f.State == srvinfo.PathOK || f.State == srvinfo.PathShut):
		j.again()
		return j.say("php-old", "PHP не находит "+name+", хотя файл на месте: похоже, PHP помнит прежнюю папку сайта")
	case f.State == srvinfo.PathOK || f.State == srvinfo.PathShut:
		other := "в настройке назван другой SCRIPT_FILENAME"
		switch j.w.Web {
		case srvinfo.Apache:
			other = "в настройке назван другой путь к файлам сайта"
		case srvinfo.Caddy:
			other = "папка сайта для него названа другая: root внутри php_fastcgi"
		}
		j.fact("Так бывает, когда PHP работает в контейнере или под пользователем, которому папка закрыта, либо " + other)
		return j.say("php-blind", "PHP не находит "+name+", хотя файл на месте")
	}
	return j.say("php-blind", "PHP не находит "+name)
}

// phpAway: PHP не на этом сервере или в контейнере. Для порта это видно по программе, а сокет в файле - почти всегда свой.
func (j *judge) phpAway() bool {
	return len(j.w.Backends) > 0 && !slices.ContainsFunc(j.w.Backends, func(b srvinfo.WhyBackend) bool {
		return strings.HasPrefix(b.Program, "php") || strings.HasPrefix(b.Addr, "unix:") && b.Program == ""
	})
}

// again: перезапустить службу PHP, если она известна.
func (j *judge) again() {
	for _, b := range j.w.Backends {
		if strings.Contains(b.Unit, "php") {
			j.remote("перезапустить PHP", "systemctl restart", strings.TrimSuffix(b.Unit, ".service"))
			return
		}
	}
}

// stranger: своего блока у сайта нет, и на главной отвечает блок другого сайта.
func (j *judge) stranger() bool {
	if j.w.Web == srvinfo.Apache {
		return j.apacheStranger()
	}
	if !j.missing() || j.r.Refusal.Own() && j.w.Lost.How != "" && j.w.Lost.How != srvinfo.ByFile || j.w.Block != "default" || j.page() != "/" || !j.reached() || len(j.w.Names) == 0 || !strings.Contains(j.w.Names[0], ".") {
		return false
	}
	return j.say("stranger", "Для этого имени в "+j.web()+" нет своего блока, и отвечает блок другого сайта, "+j.w.Names[0])
}

// history: что журнал помнит о странице, которой нет, и что менялось на сервере, когда она пропала.
func (j *judge) history() {
	l := j.log()
	if !j.missing() || l == nil || j.w.Shared || j.w.Lost.OwnLog || j.w.Block == "default" || l.PageSince.IsZero() {
		return
	}
	if o := j.a.Outage; o != nil {
		o.Since, o.page = l.PageSince, true
		if !o.Before.IsZero() {
			if m, ok := j.change(o.Before, o.From); ok {
				j.fact("Между последним хорошим ответом и первым отказом на сервере " + moved(m) + " в " + stamp(m.At, j.a.Asked))
			}
		}
	} else if l.PageAsked == 0 && !j.w.SoftLog && j.w.Now.Sub(l.PageSince) > history {
		j.fact("Кроме tim, эту страницу никто не открывал, по крайней мере с " + stamp(l.PageSince, j.a.Asked))
	}
	for _, x := range l.Links {
		switch {
		case x.Page != "" && reach.SimplePage(x.Page):
			j.fact("Сюда ведет ссылка со страницы " + x.Page + ": по ней пришли " + ui.Count(x.People, "посетитель", "посетителя", "посетителей"))
		case x.Site != "":
			j.fact("Сюда приходят с сайта " + x.Site + ": " + ui.Count(x.People, "посетитель", "посетителя", "посетителей"))
		}
	}
}

// change: что менялось в файлах сайта между from и to. Одно и то же видно по-разному, берем самое понятное.
func (j *judge) change(from, to time.Time) (best srvinfo.WhyMove, ok bool) {
	rank := func(m srvinfo.WhyMove) int { return slices.Index([]string{"dir", "in", "link"}, m.What) }
	for _, m := range j.w.Lost.Moves {
		if m.At.Before(from) || m.At.After(to.Add(time.Second)) {
			continue
		}
		if git := rank(m) < 0; git {
			return m, true
		}
		if !ok || rank(m) > rank(best) {
			best, ok = m, true
		}
	}
	return best, ok
}
