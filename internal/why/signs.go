package why

import (
	"regexp"
	"slices"
	"strings"

	"github.com/TimurTurdyev/tim/internal/srvinfo"
)

// signs по порядку: первое совпадение и есть ответ. Отказ в соединении сам по себе ничего не говорит о базе: так же
// выглядит недоступный чужой сервис, поэтому нужна и ее примета.
var signs = []sign{
	{re: regexp.MustCompile(`No space left on device|Disk quota exceeded`), key: "space", text: "Кончилось место на диске"},
	{re: regexp.MustCompile(`connect\(\) .*failed \((?:2|111):|no live upstreams`), key: "backend"},
	{re: regexp.MustCompile(`connect\(\) .*failed \(11:`), key: "busy", text: "Все процессы приложения заняты, очередь полна"},
	{re: regexp.MustCompile(`connect\(\) .*failed \(13:`), key: "socket", text: "nginx не пускают к приложению: нет прав на сокет"},
	{re: regexp.MustCompile(`connect\(\) .*failed|timed out.* while connecting`), key: "upstream", text: "nginx не достучался до приложения"},
	{re: regexp.MustCompile(`upstream timed out`), key: "slow", text: "Приложение не успевает ответить"},
	{re: regexp.MustCompile(`\[(?:1045|1044|1698)\]|\(HY000/(?:1045|1044|1698)\)|Access denied for user|password authentication failed|NOAUTH|WRONGPASS`), key: "db-access", text: "База не принимает подключение сайта"},
	{re: regexp.MustCompile(`SQLSTATE\[HY000\] \[(?:2002|2003|2005|2006|2013|1040)\]|\(HY000/(?:2002|2003|2005|2006|2013|1040)\)|mysqli_sql_exception: (?:Connection refused|No such file or directory|Connection timed out|Too many connections|Unknown MySQL server host|Lost connection|php_network_getaddresses)|MySQL server has gone away`), key: "db", base: "mysql"},
	{re: regexp.MustCompile(`SQLSTATE\[0800[16]\]`), key: "db", base: "postgresql"},
	{re: regexp.MustCompile(`RedisException.*(?:Connection refused|timed out|went away|getaddresses|No such file)|Predis.*Connection refused`), key: "db", base: "redis"},
	{re: regexp.MustCompile(`Allowed memory size of`), key: "php-memory", text: "Странице не хватило памяти, разрешенной PHP"},
	{re: regexp.MustCompile(`Maximum execution time of`), key: "php-time", text: "Страница не уложилась во время, разрешенное PHP"},
	{re: regexp.MustCompile(`PHP Fatal error.*(?:php_network_getaddresses|Connection refused|Connection timed out|cURL error (?:6|7|28)\b|Failed to connect to)`), key: "service", text: "Страница падает: не смогла обратиться к другому сервису"},
	{re: regexp.MustCompile(`PHP (?:Fatal|Parse) error`), key: "code", text: "Ошибка в коде сайта"},
	{re: regexp.MustCompile(`prematurely closed|recv\(\) failed|reset by peer`), key: "broke", text: "Приложение оборвало ответ"},
	{re: regexp.MustCompile(`worker_connections are not enough|Too many open files`), key: "limit", text: "nginx достиг предела соединений"},
	{re: regexp.MustCompile(`limiting (?:requests|connections)`), key: "limited", text: "nginx ограничивает частые запросы с твоего адреса"},
	{re: regexp.MustCompile(`forbidden by rule`), key: "rule", text: "Доступ закрыт правилом в настройках nginx"},
	{re: regexp.MustCompile(`directory index of .* is forbidden`), key: "noindex", text: "В папке сайта нет главной страницы"},
	{re: regexp.MustCompile(`\(13: Permission denied\)|Access to the script .* has been denied`), key: "perm", text: "nginx не может прочитать файлы сайта: нет прав"},
}

// bases: какими службами бывает каждая база.
var bases = map[string][]string{"mysql": {"mysql", "mariadb", "mysqld"}, "postgresql": {"postgresql"}, "redis": {"redis-server", "redis"}}

// sign: что значит строка журнала ошибок, вызванная нашим запросом. base - какая это база.
type sign struct {
	re              *regexp.Regexp
	key, text, base string
}

func (j *judge) mine() []srvinfo.WhyError {
	return slices.DeleteFunc(slices.Clone(j.w.Errors), func(e srvinfo.WhyError) bool { return !e.Mine })
}

// signed ищет причину среди ошибок от нашего запроса. Одна запись PHP бывает из нескольких сообщений, поэтому важнее
// порядок примет, а не строк.
func (j *judge) signed() bool {
	mine := j.mine()
	for _, s := range signs {
		if i := slices.IndexFunc(mine, func(e srvinfo.WhyError) bool { return s.re.MatchString(e.Text) }); i >= 0 {
			j.proof(mine[i])
			return j.sign(s, mine[i])
		}
	}
	return false
}

func (j *judge) sign(s sign, e srvinfo.WhyError) bool {
	switch s.key {
	case "space":
		return j.full(s.text)
	case "code":
		if d := j.mountOf(j.w.Root); d.Mount != "" && d.Full() {
			return j.full("Ошибка в коде сайта, и кончилось место на диске")
		}
	case "backend":
		return j.backend(e.Addr)
	case "upstream":
		if j.here(e.Addr) {
			return j.say("silent", s.text+": "+e.Addr)
		}
		return j.say(s.key, s.text+": "+e.Addr)
	case "limited":
		j.a.Who = Me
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

func (j *judge) proof(e srvinfo.WhyError) {
	j.a.Proof = &Proof{Line: e.Text, Source: "журнал ошибок nginx", At: e.Last}
}

// base: сайт не соединился с базой kind. Называем только службу этой базы, и только если другой такой же рядом нет.
func (j *judge) base(kind string) bool {
	const text = "Сайт не может подключиться к базе"
	down := ""
	for _, n := range bases[kind] {
		switch j.w.Units[n+".service"] {
		case "":
		case "active":
			return j.say("db", text)
		default:
			down = n
		}
	}
	if down == "" {
		return j.say("db", text)
	}
	j.remote("запустить", "systemctl start", down)
	e, _ := j.last(down + ".service")
	switch {
	case e.Kind == "" || e.Kind == srvinfo.Started:
		return j.say("db", text+": "+down+" не запущен")
	case e.Kind == srvinfo.OutOfMemory || e.Result == "oom-kill":
		e.Kind = srvinfo.OutOfMemory
	}
	return j.say("db", text+": "+down+" "+happens[e.Kind]+" в "+stamp(e.At, j.a.Asked))
}

// blindErrors: журнал ошибок не прочитан или пишет не все, и чего в нем нет, сказать нельзя.
func (j *judge) blindErrors() bool {
	return j.w.Conf == "none" || !j.w.CutAt.IsZero() && j.w.Now.Sub(j.w.CutAt) < fresh || slices.ContainsFunc(j.w.Unread, func(u srvinfo.WhyUnread) bool {
		return strings.Contains(u.What, "error") || u.What == srvinfo.WhyErrors
	})
}
