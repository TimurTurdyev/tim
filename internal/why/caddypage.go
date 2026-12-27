package why

import (
	"path"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/TimurTurdyev/tim/internal/srvinfo"
)

// refusedByCaddy: страницу не отдали, а об отказах 4xx Caddy в журнал не пишет. Зато настройка у него прочитана вся, и кто
// отвечает на этот адрес, видно по ней и по заголовкам самого ответа. Одно другому противоречит - значит, не знаем.
func (j *judge) refusedByCaddy() bool {
	l, body, status := &j.w.Lost, j.r.Refusal, j.r.Status
	passed := body != nil && body.Passed && j.direct()
	bare := body == nil || body.Empty // свой отказ Caddy отдает пустым, если в настройке нет handle_errors
	if status != 403 && status != 404 && status != 410 {
		if status == 429 && passed {
			return j.say("limited-app", "Частые запросы ограничивает сам сайт: "+j.web()+" передал запрос приложению, и отказало оно")
		}
		return false
	}
	switch app := l.How == srvinfo.ByProxy || l.How == srvinfo.ByPHP || l.How == srvinfo.ByPage || l.How == srvinfo.ByKept; {
	case len(l.If) > 0 && !passed, passed && l.Page == "" && l.How != "" && !app:
		return false
	case j.dropped():
		return true
	case l.How == srvinfo.ByKept:
		j.caddyfile("replace_status " + strconv.Itoa(status))
		return j.say("kept", "Страницу собирает приложение, но "+j.web()+" отдает ее с кодом "+strconv.Itoa(status)+", какой бы она ни была: так задано в replace_status")
	case l.How == "" && passed && l.Page == "", app:
		return j.byBackend()
	case l.Page == "" && !bare && !l.Worded:
		return false
	case l.How == srvinfo.ByReturn && l.Code == status:
		return j.caddyRule()
	case l.How == srvinfo.ByHide && status == 404:
		j.a.Proof = &Proof{Line: "есть " + l.File.Path, Source: "диск", At: j.w.Now}
		return j.say("route", "Файл на месте, но "+j.web()+" его не показывает: так задано в hide")
	case l.How != srvinfo.ByFile && l.How != srvinfo.ByTry:
		return false
	case l.Barred != "" && status != 410:
		return j.barred()
	case status != 404 && l.How == srvinfo.ByFile && !l.Ruled:
		return false
	case l.Ruled && l.File.State == srvinfo.PathDir && l.File.Part != "":
		j.caddyfile("not file ... " + j.word())
		return j.say("misset", "Адрес ведет в папку, а правило в настройке "+j.web()+" считает найденным только файл: не хватает {path}/"+l.File.Part)
	case l.File.State == srvinfo.PathDir && l.File.Part == "":
		if l.Ruled || l.How == srvinfo.ByTry && !l.Folder {
			j.fact("Одного файла мало: папку " + j.web() + " по настройке найденной не считает, нужен и {path}/index.html")
		}
		return j.noPage()
	case l.Top && !l.Entry:
		j.caddyfile("try_files ... {path}/ ... =" + strconv.Itoa(status))
		j.fact("Без =" + strconv.Itoa(status) + " в конце file_server нашел бы ее сам, а на остальные адреса ответил бы тем же кодом. Помогает и {path}/" + l.File.Part + " вместо {path}/")
		return j.say("misset", "Главная страница на месте, но до нее не доходит: {path}/ в try_files саму папку сайта не находит")
	case l.Slash && l.File.State == srvinfo.PathOK:
		j.onDisk("есть файл " + l.File.Path)
		return j.say("nofile", "Такого адреса нет: в конце лишняя косая черта, а "+l.File.Path+" - файл, не папка")
	case l.How == srvinfo.ByTry && l.File.State == srvinfo.PathDir && !l.Folder:
		j.caddyfile("try_files ... =" + strconv.Itoa(status))
		return j.say("misset", "Адрес ведет в папку, а в настройке "+j.web()+" try_files ищет только файл: не хватает {path}/"+l.File.Part)
	case l.File.Missing() || l.Root.Missing() || l.Root.State == srvinfo.PathEmpty || l.Root.State == srvinfo.PathFile:
		return j.homeless() || j.noFile()
	case l.File.State == srvinfo.PathOK:
		j.fact("По настройке здесь должен открыться " + l.File.Path + ", и он на месте")
	}
	return false
}

// caddyfile: доказательство - строка настройки. Адреса стоят в ней не рядом с самим правилом, поэтому пишем их впереди.
func (j *judge) caddyfile(what string) {
	if p := j.w.Lost.Place; p != "" {
		what = p + " - " + what
	}
	j.a.Proof = &Proof{Line: what, Source: "настройка " + j.web(), At: time.Time{}}
}

// word: чем Caddy отвечает сам.
func (j *judge) word() string {
	word := "respond "
	if j.w.Lost.Erred {
		word = "error "
	}
	return word + strconv.Itoa(j.r.Status)
}

// caddyRule: код стоит в самой настройке.
func (j *judge) caddyRule() bool {
	l, word := j.w.Lost, j.word()
	j.caddyfile(word)
	switch {
	case l.While != "" && l.Absent:
		j.fact("Правило действует, пока на сервере нет файла " + l.While)
	case l.While != "":
		j.fact("Правило действует, пока на сервере есть файл " + l.While)
	case l.Place == "":
		return j.say("route", "Адрес не достался ни сайту, ни файлам: "+j.web()+" ответил сам, в его настройке стоит "+word)
	}
	return j.say("route", "Адрес закрыт в настройке "+j.web()+": "+word)
}

// byBackend: запрос дошел до приложения, и отказало оно. Если это могла быть служба входа, а не сам сайт, так и говорим.
func (j *judge) byBackend() bool {
	l, code := j.w.Lost, strconv.Itoa(j.r.Status)
	list, either := strings.Join(unixless(l.To), " и "), strings.Join(unixless(l.To), " или ")
	if list != "" && (l.Swapped || l.OneOf || l.Gate || l.How == "") {
		j.a.Proof = &Proof{Line: "запрос проходит через " + list, Source: "настройка " + j.web(), At: time.Time{}}
	}
	switch {
	case l.Swapped:
		return j.unsure("swap", "Запрос дошел до приложения, но "+code+" мог поставить и сам "+j.web()+": часть ответов приложения он по настройке подменяет (replace_status или handle_response)")
	case l.Gate && !l.OneOf && list != "":
		return j.say("gate", "Страницу закрывает служба входа "+either+": "+j.web()+" сначала спрашивает ее, и она ответила "+code)
	case l.Gate, l.OneOf, l.How == "" && len(l.To) > 1:
		if either == "" {
			either = "служба входа или приложение"
		}
		key := "one-of" // письма о нем нет: адреса на сайте может и не быть, а может, он закрыт
		if j.r.Status == 403 {
			key = "app-403"
		}
		return j.say(key, "Страницу не отдал не "+j.web()+", а одна из программ за ним: "+either)
	}
	if l.Sent != "" {
		j.fact(j.web() + " передает приложению адрес без начала: " + l.Sent + " вместо " + j.page() + ". Если оно ждет адрес целиком, вместо handle_path нужен handle")
	}
	if len(l.To) > 0 && len(j.w.Backends) > len(l.To) {
		j.fact("За этот адрес отвечает " + strings.Join(unixless(l.To), " или "))
	}
	if body := j.r.Refusal; body != nil && body.Stock != "" {
		j.fact("Страница ошибки стандартная, от " + webNames[body.Stock] + ": за " + j.web() + " стоит еще один веб-сервер")
	}
	return j.byApp(true)
}

// unixless: адреса для человека. "?" - адрес, который в настройке прямо не назван.
func unixless(list []string) (out []string) {
	for _, to := range list {
		if to != "?" {
			out = append(out, strings.TrimPrefix(to, "unix:"))
		}
	}
	if slices.Contains(list, "?") {
		out = append(out, "приложение, адрес которого прямо не назван")
	}
	return out
}

// barred: файл или папка есть, но служба Caddy работает под своим пользователем, и его туда не пускают.
func (j *judge) barred() bool {
	at := j.w.Lost.Barred
	j.a.Proof = &Proof{Line: "у пользователя, под которым работает " + j.web() + ", нет доступа к " + at, Source: "диск", At: j.w.Now}
	return j.say("perm", j.web()+" не может прочитать файлы сайта: нет прав на "+at)
}

// noPage: по адресу папка, а главной страницы в ней нет.
func (j *judge) noPage() bool {
	if j.homeless() || j.noRoot() {
		return true
	}
	f := j.w.Lost.File
	j.onDisk("в " + f.Path + " нет главной страницы")
	if f.Path != j.w.Lost.Root.Path {
		return j.say("nofile", "В папке этой страницы нет главного файла: "+f.Path)
	}
	j.deeper()
	return j.say("noindex", "В папке сайта нет главной страницы: "+f.Path)
}

// noEntry: нет общего входа, через который открываются все адреса без своего файла. Самой страницы на диске никогда и не было.
func (j *judge) noEntry(f srvinfo.WhyPath) bool {
	l := j.w.Lost
	if !l.Entry {
		return false
	}
	j.onDisk("нет " + f.Part)
	j.fact("Через него по настройке открываются все адреса, у которых нет своего файла")
	if path.Ext(j.page()) != "" && path.Base(j.page()) != path.Base(f.Path) {
		j.fact("Файла самой страницы на сервере тоже нет")
	}
	if l.Alike != "" {
		j.fact("На диске есть " + l.Alike + ": для сервера большие и маленькие буквы - разные имена")
	}
	j.deeper()
	if !strings.HasPrefix(path.Base(f.Path), "index.") {
		return j.say("nofile", "На сервере нет файла, который "+j.web()+" отдает по таким адресам: "+f.Path)
	}
	return j.say("noindex", "На сервере нет главного файла сайта: "+f.Path)
}

// homeless: папку сайта Caddy не сказали, и файлы он ищет там, где его запустили. Рабочую папку службы могли и задать нарочно.
func (j *judge) homeless() bool {
	l := j.w.Lost
	if !l.Homeless {
		return false
	}
	if !slices.Contains([]string{"/", "/etc/caddy", "/var/lib/caddy"}, l.Root.Path) {
		j.fact("root в настройке " + j.web() + " не задан, и файлы он ищет в своей рабочей папке: " + l.Root.Path)
		return false
	}
	j.a.Proof = &Proof{Line: "root не задан, файлы ищутся в " + l.Root.Path, Source: "настройка " + j.web(), At: time.Time{}}
	return j.say("misset", j.web()+" не знает, где папка сайта: root в его настройке не задан")
}

// dropped: из файла настройки уже убрано то, с чем Caddy работает. Перечитать настройку его не просили, или он ее не принял.
func (j *judge) dropped() bool {
	l := j.w.Lost
	if l.Dropped == "" || !j.stale() {
		return false
	}
	j.fact("С чем " + j.web() + " работает сейчас, а в файле этого уже нет: " + l.Dropped)
	if j.w.Reload.At.IsZero() {
		return j.unread()
	}
	j.a.Proof = &Proof{Line: j.w.Reload.Text, Source: "журнал " + j.web(), At: j.w.Reload.At}
	j.check()
	return j.say("stale", "Настройку "+j.web()+" поправили, но он ее не принял и работает с прежней")
}

// caddyFallback: файла нет, а у сайта есть общий вход, который знает и остальные адреса.
func (j *judge) caddyFallback() {
	l, p := j.w.Lost, j.page()
	if l.Ruled {
		j.fact("Когда файла нет, " + j.web() + " по настройке отвечает сам: " + j.word())
	}
	if slices.ContainsFunc(l.Near, func(name string) bool { return path.Ext(name) == ".html" }) {
		j.fact("Чтобы такие адреса открывались, в настройке нужен try_files {path} {path}.html")
	}
	switch {
	case l.Index == "" && l.Below != "" && l.Root.State == srvinfo.PathOK:
		j.deeper()
	case l.How != srvinfo.ByFile && l.How != srvinfo.ByTry || l.Ruled || p == "/" || path.Ext(p) != "":
	case l.Index == "index.php" || l.Other == "index.php":
		j.fact("Этот адрес достался file_server. Если страницы собирает сам сайт, его должен получать php_fastcgi")
	case l.App == "spa":
		j.fact("Это одностраничное приложение: такие адреса должен получать index.html, а в настройке не хватает try_files {path} /index.html")
	}
}
