package why

import (
	"cmp"
	"regexp"
	"slices"
	"strings"

	"github.com/TimurTurdyev/tim/internal/reach"
	"github.com/TimurTurdyev/tim/internal/srvinfo"
)

// signs по порядку: первое совпадение и есть ответ. Отказ в соединении сам по себе ничего не говорит о базе: так же
// выглядит недоступный чужой сервис, поэтому нужна и ее примета. Ошибки PHP у веб-серверов общие.
var signs = slices.Concat(nginxSigns, apacheSigns, caddySigns)

var nginxSigns = []sign{
	{re: regexp.MustCompile(`No space left on device|Disk quota exceeded`), key: "space", text: "Кончилось место на диске"},
	{re: regexp.MustCompile(`connect\(\) .*failed \((?:2|111):`), key: "backend"},
	{re: regexp.MustCompile(`connect\(\) .*failed \(11:`), key: "busy", text: "Все процессы приложения заняты, очередь полна"},
	{re: regexp.MustCompile(`connect\(\) .*failed \(13:`), key: "socket", text: "{web} не пускают к приложению: нет прав на сокет"},
	{re: regexp.MustCompile(`connect\(\) .*failed|timed out.* while connecting`), key: "upstream", text: "{web} не достучался до приложения"},
	{re: regexp.MustCompile(`upstream timed out`), key: "slow", text: "Приложение не успевает ответить"},
	{re: regexp.MustCompile(`\[(?:1045|1044|1698)\]|\(HY000/(?:1045|1044|1698)\)|Access denied for user|password authentication failed|NOAUTH|WRONGPASS`), key: "db-access", text: "База не принимает подключение сайта"},
	{re: regexp.MustCompile(`SQLSTATE\[HY000\] \[(?:2002|2003|2005|2006|2013|1040)\]|\(HY000/(?:2002|2003|2005|2006|2013|1040)\)|mysqli_sql_exception: (?:Connection refused|No such file or directory|Connection timed out|Too many connections|Unknown MySQL server host|Lost connection|php_network_getaddresses)|MySQL server has gone away|General error: 2013`), key: "db", base: "mysql"},
	{re: regexp.MustCompile(`SQLSTATE\[0800[16]\]`), key: "db", base: "postgresql"},
	{re: regexp.MustCompile(`RedisException.*(?:Connection refused|timed out|went away|getaddresses|No such file)|Predis.*Connection refused`), key: "db", base: "redis"},
	{re: regexp.MustCompile(`Allowed memory size of`), key: "php-memory", text: "Странице не хватило памяти, разрешенной PHP"},
	{re: regexp.MustCompile(`Maximum execution time of`), key: "php-time", text: "Страница не уложилась во время, разрешенное PHP"},
	{re: regexp.MustCompile(`PHP Fatal error.*(?:(?i:connection refused|connection timed out|operation timed out|could not connect|could not resolve host|no suitable servers|php_network_getaddresses)|cURL error (?:6|7|28|35|52|56)\b|Failed to connect to|MongoDB\\Driver\\Exception\\(?:Connection\w*|Authentication|Server)Exception|AMQP\w*(?:Connection|IO|Timeout)\w*Exception|RedisException: (?:read error|MISCONF|LOADING|OOM|max number of clients)|marked as crashed)`), key: "service", text: "Страница падает: не смогла обратиться к базе или другому сервису"},
	{re: regexp.MustCompile(`PHP Fatal error.*[Ff]ailed to open stream: Permission denied`), key: "files", text: "Сайт не может открыть свои же файлы: нет прав"},
	{re: regexp.MustCompile(`PHP Fatal error:\s+Failed opening required .* in Unknown on line 0`), key: "php-old", text: "PHP не открыл главный файл сайта: так бывает после выкладки, когда PHP помнит прежнюю папку"},
	{re: regexp.MustCompile(`PHP Fatal error:\s+Uncaught [\w\\]*[Ee]xception\b`), key: "exception", text: "Страница падает с ошибкой"},
	{re: regexp.MustCompile(`PHP (?:Fatal|Parse) error`), key: "code", text: "Ошибка в коде сайта"},
	{re: regexp.MustCompile(`prematurely closed|recv\(\) failed|reset by peer`), key: "broke", text: "Приложение оборвало ответ"},
	{re: regexp.MustCompile(`no live upstreams`), key: "pool", text: "{web} считает все адреса приложения сбойными и временно ничего им не передает"},
	{re: regexp.MustCompile(`worker_connections are not enough|Too many open files`), key: "limit", text: "{web} достиг предела соединений"},
	{re: regexp.MustCompile(`limiting (?:requests|connections)`), key: "limited", text: "{web} ограничивает частые запросы"},
	{re: regexp.MustCompile(`forbidden by rule`), key: "rule", text: "Доступ закрыт правилом в настройках {web}"},
	{re: regexp.MustCompile(`directory index of .* is forbidden`), key: "noindex", text: "В папке сайта нет главной страницы"},
	{re: regexp.MustCompile(`Access to the script .* has been denied`), key: "ext", text: "PHP не выполняет файлы с таким расширением"},
	{re: regexp.MustCompile(`Primary script unknown|Unable to open primary script`), key: "script"},
	{re: regexp.MustCompile(`(?:open|stat|realpath)\(\) "[^"]*" failed \((?:2|20):|" is not found \((?:2|20):`), key: "nofile"},
	{re: regexp.MustCompile(`\(13: Permission denied\)`), key: "perm", text: "{web} не может прочитать файлы сайта: нет прав"},
}

// bases: какими службами бывает каждая база и на каком порту ее держат контейнеры.
var bases = map[string]struct {
	port  string
	units []string
}{"mysql": {"3306", []string{"mysql", "mariadb", "mysqld"}}, "postgresql": {"5432", []string{"postgresql"}}, "redis": {"6379", []string{"redis-server", "redis"}}}

var (
	fatal = regexp.MustCompile(`PHP (?:Fatal|Parse) error`)
	// voided: страница упала на пустом месте вместо соединения, и причину говорит предупреждение перед этим.
	voided = regexp.MustCompile(`on (?:null|bool|false)\b|(?:null|bool|false) given|of type mysqli`)
	noBase = regexp.MustCompile(`PHP Warning:.*\(HY000/`)
)

// sign: что значит строка журнала ошибок, вызванная нашим запросом. base - какая это база, {web} в тексте - имя веб-сервера.
type sign struct {
	re              *regexp.Regexp
	key, text, base string
}

// about ставит в текст имя веб-сервера.
func about(text, web string) string { return strings.ReplaceAll(text, "{web}", web) }

// mine: ошибки от нашего запроса.
func (j *judge) mine() []srvinfo.WhyError {
	return slices.DeleteFunc(slices.Clone(j.w.Errors), func(e srvinfo.WhyError) bool { return !e.Mine })
}

// signed ищет причину среди ошибок от нашего запроса. Одна запись PHP бывает из нескольких сообщений, поэтому важнее
// порядок примет, а не строк. Но когда страница упала, остальное сайт пережил, и причина - в самом падении.
func (j *judge) signed() bool {
	mine, late := j.outcome(j.mine())
	mine, aside := survivors(mine)
	for _, e := range append(late, aside...) {
		j.fact("На тот же запрос PHP записал еще: " + kindOf(e))
	}
	best, rest := -1, []string{}
	var by srvinfo.WhyError
	for _, e := range mine {
		switch i := signOf(e); {
		case i < 0: // такую показывает guess, если другой причины нет
		case !j.fits(signs[i].key, e):
			rest = append(rest, "На наш запрос "+j.web()+" записал и это, но ошибку оно не объясняет: "+named(e))
		case best >= 0 && i >= best:
			rest = append(rest, "На наш запрос "+j.web()+" записал еще: "+named(e))
		default:
			if best >= 0 {
				rest = append(rest, "На наш запрос "+j.web()+" записал еще: "+named(by))
			}
			best, by = i, e
		}
	}
	rest = slices.Compact(rest)
	for _, f := range rest[:min(2, len(rest))] {
		j.fact(f)
	}
	if best < 0 {
		return false
	}
	j.proof(by)
	return j.sign(signs[best], by)
}

// survivors отделяет ошибки, которые страница пережила: раз она упала, причина в самом падении.
func survivors(list []srvinfo.WhyError) (kept, aside []srvinfo.WhyError) {
	i := slices.IndexFunc(list, func(e srvinfo.WhyError) bool { return fatal.MatchString(whole(e)) })
	if i < 0 {
		return list, nil
	}
	empty := voided.MatchString(whole(list[i]))
	for _, e := range list {
		if e.App && !fatal.MatchString(whole(e)) && (!empty || !noBase.MatchString(whole(e))) {
			aside = append(aside, e)
		} else {
			kept = append(kept, e)
		}
	}
	return kept, aside
}

func signOf(e srvinfo.WhyError) int {
	return slices.IndexFunc(signs, func(s sign) bool { return s.re.MatchString(whole(e)) })
}

// whole: строка до чистки. Причину ищем по ней, потому что маска съедает и нужные слова, а показываем только e.Text.
func whole(e srvinfo.WhyError) string { return cmp.Or(e.Whole, e.Text) }

// fits: после такой ошибки бывает такой ответ. Веб-сервер перебирает адреса приложения и пишет строку о каждом, а отвечает
// последний, поэтому отказ одного адреса сам по себе ничего не объясняет.
func (j *judge) fits(key string, e srvinfo.WhyError) bool {
	if strings.Contains(e.Text, "while logging request") {
		return false // ответ к этому времени уже ушел
	}
	if ok, known := j.apacheFits(key, e); known {
		return ok
	}
	status := j.r.Status
	auth := status == 500 && (j.dead() != "" || slices.ContainsFunc(j.mine(), func(e srvinfo.WhyError) bool { return strings.Contains(e.Text, "auth request unexpected status") }))
	switch key {
	case "backend", "busy", "socket", "pool":
		return (status == 502 || status == 503 || auth) && !j.spared(e.Addr)
	case "upstream":
		return (status >= 502 && status <= 504 || auth) && !j.spared(e.Addr)
	case "slow":
		return status == 503 || status == 504 || auth || j.kind == hang
	case "broke":
		return status == 502 || status == 503 || auth || j.kind == cut
	case "limited":
		return status == 503 || status == 429
	case "visitor":
		return false // у запроса tim нет тела
	case "rule": // error_page 403 =404 прячет запрет
		return status == 403 || status == 404
	case "noindex", "ext":
		return status == 403
	case "script":
		return status == 403 || status == 404
	case "nofile":
		if p := j.w.Lost.NoPage; p != "" && (strings.Contains(whole(e), `"`+p+`"`) || strings.HasSuffix(whole(e), " "+p)) {
			return false
		}
		return j.missing() && (!slices.Contains([]string{srvinfo.ByPage, srvinfo.ByKept}, j.w.Lost.How) || !j.r.Refusal.Own())
	case "perm":
		return status == 403 || status == 404 || status == 500 || j.kind == cut
	}
	return status >= 500 || j.kind != code
}

func (j *judge) sign(s sign, e srvinfo.WhyError) bool {
	s.text = about(s.text, j.web())
	if j.apacheSign(&s, e) {
		return true
	}
	switch s.key {
	case "space":
		return j.full(s.text)
	case "rule":
		if j.a.Outage == nil { // правило могло закрыть сайт только от нас, и клиент увидит его открытым
			return j.say("rule-here", s.text+", а получают ли такой отказ другие, не видно")
		}
	case "php-old":
		j.again()
	case "noindex":
		return j.noIndex(s.text)
	case "link":
		if j.w.Lost.Root.State == srvinfo.PathLink && j.noRoot() {
			return true
		}
	case "nofile":
		return j.noFile()
	case "script":
		return j.noScript(phpSaid(whole(e)))
	case "code", "exception":
		if d := j.mountOf(j.w.Root); d.Mount != "" && d.Full() {
			return j.full(s.text + ", и кончилось место на диске")
		}
	case "backend":
		return j.backend(e.Addr)
	case "pool":
		if near := j.peers(e.Addr); len(near) > 0 && !slices.ContainsFunc(near, func(a string) bool { return !j.silent(a) }) {
			return j.backend(near[0])
		}
	case "socket":
		if !strings.HasPrefix(e.Addr, "unix:") {
			j.remote("проверить, разрешено ли ему", "getsebool httpd_can_network_connect", "")
			return j.say(s.key, "Система не пускает "+j.web()+" к порту приложения "+e.Addr+": обычно это SELinux")
		}
	case "upstream":
		if j.here(e.Addr) {
			return j.say("silent", s.text+": "+e.Addr)
		}
		return j.say(s.key, s.text+": "+e.Addr)
	case "limited":
		if j.a.Who != Others && j.a.Who != Part && !slices.ContainsFunc(j.w.Errors, func(x srvinfo.WhyError) bool {
			return !x.Mine && s.re.MatchString(whole(x)) && j.w.Now.Sub(x.Last) < fresh
		}) {
			j.a.Who = Me
			return j.say(s.key, s.text+" с твоего адреса")
		}
	case "db":
		return j.base(s.base)
	case "broke":
		if k, ok := j.killed(j.unitOf(e.Addr)); ok && j.w.Now.Sub(k.At) < fresh {
			j.fact(k.Text)
			return j.say("workers", "Приложение обрывает ответ: ядро останавливает его процессы, не хватает памяти")
		}
	}
	return j.say(s.key, s.text)
}

// phpSaid: почему PHP не открыл файл сайта, словами reach.
func phpSaid(line string) string {
	switch {
	case strings.Contains(line, "Operation not permitted"):
		return shutDir
	case strings.Contains(line, "Permission denied"):
		return reach.NoAccess
	case strings.Contains(line, "Unable to open"):
		return reach.NoOpen
	}
	return reach.NoScript
}

func (j *judge) proof(e srvinfo.WhyError) {
	j.a.Proof = &Proof{Line: e.Text, Source: "журнал ошибок " + j.web(), At: e.Last}
}

// base: сайт не соединился с базой kind. Называем только службу или контейнер этой базы, которые остановились к началу
// сбоя: рядом бывает и своя выключенная, пока сайт ходит на чужой сервер.
func (j *judge) base(kind string) bool {
	const text = "Сайт не может подключиться к базе"
	down, off := "", ""
	var e srvinfo.WhyEvent
	for _, n := range bases[kind].units {
		switch j.w.Units[n+".service"] {
		case "":
		case "active":
			return j.say("db", text)
		default:
			if x, ok := j.fall(n + ".service"); ok {
				down, e = n, x
			} else {
				off = n
			}
		}
	}
	if b, ok := j.holdsPort(bases[kind].port); ok && (b.State == "running" || j.fell(b)) {
		if b.State == "running" {
			return j.say("db", text)
		}
		j.remote("запустить", "docker start", b.Name)
		return j.say("db", text+": контейнер "+b.Name+" остановился в "+stamp(b.Finished, j.a.Asked))
	}
	if down == "" {
		if off != "" {
			j.fact(off + " на этом сервере не запущен")
		}
		return j.say("db", text)
	}
	j.remote("запустить", "systemctl start", down)
	if e.Result == "oom-kill" {
		e.Kind = srvinfo.OutOfMemory
	}
	return j.say("db", text+": "+down+" "+happens[e.Kind]+" в "+stamp(e.At, j.a.Asked))
}

// blindErrors: журнал ошибок не прочитан или пишет не все, и чего в нем нет, сказать нельзя.
func (j *judge) blindErrors() bool {
	return j.w.Conf == "none" || !j.w.CutAt.IsZero() && j.w.Now.Sub(j.w.CutAt) < fresh || slices.ContainsFunc(j.w.Unread, func(u srvinfo.WhyUnread) bool {
		return strings.HasPrefix(u.What, srvinfo.WhyErrors)
	})
}
