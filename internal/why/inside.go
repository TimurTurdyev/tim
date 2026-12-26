package why

import (
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/TimurTurdyev/tim/internal/oneoff"
	"github.com/TimurTurdyev/tim/internal/reach"
	"github.com/TimurTurdyev/tim/internal/shellq"
	"github.com/TimurTurdyev/tim/internal/srvinfo"
	"github.com/TimurTurdyev/tim/internal/ui"
)

const (
	// fresh: ошибка настолько свежая, что могла быть вызвана нашим запросом.
	fresh = 2 * time.Minute
	// around: за сколько до первой ошибки смотреть соседей.
	around = 15 * time.Minute
	// requests: так в Unread назван журнал запросов, который nginx не пишет в файл.
	requests = "журнал запросов"
)

var (
	happens = map[string]string{srvinfo.Started: "запущен", srvinfo.Stopped: "остановлен", srvinfo.StartFailed: "не запустился", srvinfo.Failed: "упал",
		srvinfo.OutOfMemory: "остановлен ядром: не хватило памяти"}
	unreadWhy = map[string]string{srvinfo.Denied: "нет прав", srvinfo.Absent: "нет такого файла", srvinfo.TimedOut: "не ответил за 4 с", srvinfo.Down: "не отвечает",
		srvinfo.TooLate: "не успел", srvinfo.Turned: "выключен", srvinfo.Syslog: "пишется в syslog", srvinfo.Special: "не обычный файл", srvinfo.HighOnly: "пишутся только тяжелые ошибки",
		"format": "свой формат строк"}
)

type judge struct {
	a     *Answer
	w     srvinfo.Why
	kind  string
	r     *reach.Result
	alias string
	took  time.Duration // сколько прошло от начала проверки до захода на сервер
}

// Inside дополняет взгляд снаружи тем, что рассказал сервер alias.
func Inside(a Answer, r *reach.Result, w srvinfo.Why, alias string) Answer {
	j := &judge{a: &a, w: w, kind: kind(r), r: r, alias: alias, took: a.Asked.Sub(r.Started)}
	a.Server, a.Unread = alias, nil
	for _, u := range w.Unread {
		a.Unread = append(a.Unread, u.What+": "+unreadWhy[u.Why])
	}
	if d := a.Asked.Sub(w.Now).Abs(); w.Now.IsZero() {
		j.w.Now = a.Asked
	} else {
		if d > time.Minute {
			a.Facts = append(a.Facts, "Часы сервера расходятся с твоими на "+ui.Short(d))
		}
		a.Asked = w.Now // дальше все время по часам сервера
	}
	a.Reached = j.reached()
	j.outage()
	if !j.cause() {
		j.guess()
	}
	j.facts()
	if words, ok := told[a.Key]; ok {
		a.Letter = letter(a, j.kind, func() (string, string) { return words[0], words[1] })
	}
	return a
}

func (j *judge) say(key, text string) bool {
	j.a.Key, j.a.Text, j.a.Sure = key, text, Seen
	return true
}

// unsure: то же, но улики нет.
func (j *judge) unsure(key, text string) bool {
	j.a.Key, j.a.Text, j.a.Sure, j.a.Who = key, text, Unknown, Nobody
	return true
}

func (j *judge) fact(text string) { j.a.Facts = append(j.a.Facts, text) }

func (j *judge) todo(text, command string) { j.a.Todo = append(j.a.Todo, Step{text, command}) }

// remote: команда для этого сервера, готовая к вставке. Имя юнита или контейнера пришло с сервера, поэтому проверено.
func (j *judge) remote(text, before, name string) {
	alias := j.alias
	if !srvinfo.UnitName(alias) {
		alias = shellq.Quote(alias)
	}
	if name == "" || srvinfo.UnitName(name) { // -t: sudo может спросить пароль
		j.todo(text, strings.TrimSpace("ssh -t "+alias+" sudo "+before+" "+name))
	}
}

func (j *judge) log() *srvinfo.WhyLog {
	var best *srvinfo.WhyLog
	for i := range j.w.Logs {
		if l := &j.w.Logs[i]; l.Readable() && (best == nil || l.Lines > best.Lines) {
			best = l
		}
	}
	return best
}

// lastGood: последний хороший ответ сайта; пусто - неизвестен.
func (j *judge) lastGood() time.Time {
	if j.a.Outage != nil {
		return j.a.Outage.Before
	}
	l := j.log()
	if l == nil || j.w.Shared {
		return time.Time{}
	}
	if t := l.Good[srvinfo.Main]; !t.IsZero() {
		return t
	}
	return l.Good[srvinfo.Any]
}

// outage: с какого времени и у кого. По общему журналу этого не узнать, а без ответа сайта запросов в журнале и не будет.
func (j *judge) outage() {
	l := j.log()
	if l == nil || j.w.Shared || j.kind != code && j.kind != hang && j.kind != cut {
		return
	}
	for _, of := range []string{srvinfo.Main, srvinfo.Any} {
		i := -1
		for n, o := range l.Outages {
			if o.Of == of {
				i = n
			}
		}
		if i < 0 {
			continue
		}
		o, who := l.Outages[i], l.Who[of]
		// После давней ошибки были хорошие ответы - тот сбой кончился. А на других страницах бывает своя беда: она
		// говорит о сайте, только если хороших ответов там нет совсем.
		if o.After > 0 && j.w.Now.Sub(o.Last) > fresh || of == srvinfo.Any && who.Good > 0 {
			continue
		}
		j.a.Outage = &Outage{From: o.From, Before: o.Before, Bad: o.Bad, Good: o.Inside + o.After, Codes: o.Codes}
		switch {
		case who.Shared:
			j.fact("Посетители приходят с одних и тех же адресов: перед сайтом CDN или балансировщик")
			j.a.Who = Others
		case who.Bad > 0 && who.Good > 0:
			j.a.Who = Part
		case who.Bad > 0:
			j.a.Who = Others
		}
		return
	}
	if t := j.lastGood(); !t.IsZero() {
		j.fact("Последний хороший ответ посетителю был в " + stamp(t, j.a.Asked))
	}
}

// cause: причина, у которой есть улика.
func (j *judge) cause() bool {
	answered, silent := j.r.Status > 0, j.w.Port == "silent" && !j.published("443")
	if by := j.holder(); by != "" {
		j.fact("443 держит " + by + ", его журналы tim не читает")
	}
	switch {
	case j.kind == badCert:
		return j.renewed()
	case !answered && silent:
		return j.webDown()
	case j.r.Stop == reach.TCP || j.r.Stop == reach.TLS:
		return j.unreached()
	case j.w.Conf == "files" && (len(j.w.Names) == 0 || j.w.Block == "default" && j.absent()):
		return j.unsure("no-site", "На сервере "+j.alias+" в nginx нет такого сайта")
	case j.kind == code && j.absent():
		j.a.Outage = nil
		j.fact("Так бывает, когда сайт отдает другой сервер, CDN или кэш")
		return j.unsure("moved", "В журнале "+j.alias+" нашего запроса нет: похоже, ответил не он")
	}
	if silent {
		j.fact("Порт 443 здесь никто не слушает: https принимает кто-то перед этим сервером")
	}
	if j.w.Block == "default" {
		j.fact("Своего блока для этого имени в nginx нет, отвечает блок по умолчанию")
	}
	if j.r.Status == 503 && len(j.w.Closed) > 0 {
		j.a.Proof = &Proof{Line: "есть файл " + j.w.Closed[0].Text, Source: "папка сайта", At: j.w.Closed[0].At}
		return j.say("maintenance", "Сайт переведен в режим обслуживания")
	}
	return j.signed() || j.space() || j.quiet()
}

func (j *judge) published(port string) bool {
	return slices.ContainsFunc(j.w.Boxes, func(b srvinfo.WhyBox) bool { return b.State == "running" && slices.Contains(b.Ports, port) })
}

// holder: кто держит 443, если не nginx.
func (j *judge) holder() string {
	switch by := j.w.PortBy; {
	case j.published("443") || by == "docker-proxy":
		return "docker"
	case j.w.Port == "listen" && by != "" && by != "nginx":
		return by
	}
	return ""
}

// reached: наш запрос виден в журналах этого сервера.
func (j *judge) reached() bool {
	return len(j.mine()) > 0 || slices.ContainsFunc(j.w.Logs, func(l srvinfo.WhyLog) bool {
		return l.Readable() && l.Own > 0 && j.w.Now.Sub(l.OwnLast) < fresh+time.Minute
	})
}

// absent: журнал запросов такой, что наш запрос был бы в нем виден, но его там нет.
func (j *judge) absent() bool {
	if j.reached() || j.w.Conf != "files" || j.w.SoftLog || len(j.w.Logs) == 0 || j.logsFull() != "" {
		return false
	}
	return !slices.ContainsFunc(j.w.Logs, func(l srvinfo.WhyLog) bool { return !l.Readable() }) &&
		!slices.ContainsFunc(j.w.Unread, func(u srvinfo.WhyUnread) bool {
			return strings.Contains(u.What, "access") || strings.HasPrefix(u.What, requests)
		})
}

// mountOf: раздел, на котором лежит path.
func (j *judge) mountOf(path string) srvinfo.WhyDisk {
	var best srvinfo.WhyDisk
	for _, d := range j.w.Disks {
		if len(d.Mount) > len(best.Mount) && (path == d.Mount || strings.HasPrefix(path, strings.TrimSuffix(d.Mount, "/")+"/")) {
			best = d
		}
	}
	return best
}

// space: место кончилось, и своей ошибки nginx уже не записал. Полный раздел одних только журналов сайту не мешает.
func (j *judge) space() bool {
	i := slices.IndexFunc(j.w.Errors, func(e srvinfo.WhyError) bool {
		return signs[0].re.MatchString(e.Text) && !strings.Contains(e.Text, "while logging request") && j.w.Now.Sub(e.Last) < fresh
	})
	logs, root := j.logsFull(), j.mountOf(j.w.Root)
	switch {
	case i >= 0:
		j.proof(j.w.Errors[i])
	case logs != "" && root.Mount != "" && root.Full():
		j.a.Proof = &Proof{Line: "на разделе " + root.Mount + " не осталось места, nginx не может дописать даже свой журнал", Source: "df", At: j.w.Now}
	case logs != "":
		j.todo("что занимает место", "tim server "+j.alias+" --run disk")
		j.say("blind", "Раздел с журналами "+logs+" полон, поэтому что с сайтом, по ним не видно")
		j.a.Sure = Unknown
		return true
	default:
		return false
	}
	return j.full(signs[0].text)
}

func (j *judge) full(text string) bool {
	j.todo("что занимает место", "tim server "+j.alias+" --run disk")
	for _, d := range append([]srvinfo.WhyDisk{j.mountOf(j.w.Root)}, j.w.Disks...) {
		if d.Mount != "" && d.Full() {
			return j.say("space", text+": "+d.Mount)
		}
	}
	return j.say("space", text)
}

// logsFull: раздел с журналами полон, и новых строк в них быть не может.
func (j *judge) logsFull() string {
	for _, d := range j.w.Disks {
		if d.Full() && slices.Contains(j.w.LogsOn, d.Mount) {
			return d.Mount
		}
	}
	return ""
}

// quiet: своей ошибки в журнале нет.
func (j *judge) quiet() bool {
	if j.blindErrors() && (j.r.Status == 502 || j.r.Status == 503) {
		dead := slices.DeleteFunc(slices.Clone(j.w.Backends), func(b srvinfo.WhyBackend) bool { return b.State != "silent" })
		if len(dead) > 0 && len(dead) == len(j.w.Backends) {
			j.a.Proof = &Proof{Line: "nginx отдает запросы на " + dead[0].Addr + ", там никто не слушает", Source: "ss", At: j.w.Now}
			return j.backend(dead[0].Addr)
		}
	}
	if j.kind == hang && j.reached() {
		return j.say("slow", "Приложение приняло запрос и не ответило за "+ui.Short(reach.Usual.HTTP))
	}
	return false
}

// guess: улики нет. Называем только то, что случилось незадолго до первой ошибки, и не говорим, что это причина.
func (j *judge) guess() {
	j.a.Key, j.a.Sure, j.a.Text = "unknown", Unknown, "Причину не нашел: "+lower(j.r.Text)
	if j.neighbors(); len(j.a.Near) > 0 {
		n := j.a.Near[0]
		j.a.Key, j.a.Sure, j.a.Text = "near", Near, "Причину не нашел, но "+before(n.Seconds)+" до первой ошибки: "+n.Text
		if n.Seconds <= 1 {
			j.a.Text = "Причину не нашел, но в одну секунду с первой ошибкой: " + n.Text
		}
	}
	switch mine := j.mine(); {
	case len(mine) > 0:
		j.proof(mine[0])
		j.a.Text = "Причину не знаю, но nginx записал ошибку на наш же запрос"
	case j.kind != code:
	case !j.reached():
		j.fact("Свой запрос в журналах сервера tim не узнал")
	case !j.blindErrors():
		j.fact("nginx своей ошибки на наш запрос не записал: код " + strconv.Itoa(j.r.Status) + " отдало приложение или правило в настройке nginx")
	}
	if len(j.w.AppLogs) > 0 {
		j.fact("Журнал самого приложения tim не читает: " + j.w.AppLogs[0])
	}
}

// NoServer: снаружи видно, а внутрь не попасть. reason - почему.
func NoServer(a Answer, r *reach.Result, reason string, dead bool) Answer {
	if a.Key != "" { // сертификат виден и снаружи
		a.Unread = append(a.Unread, "сервер: "+reason)
		return a
	}
	a.Key, a.Text, a.Sure = "no-server", r.Text+". Дальше не вижу: "+reason, Unknown
	if dead { // письма нет: так же выглядит и сервер, который закрыт только для этого компьютера
		a.Key, a.Text, a.Sure = "dead", "Сервер не отвечает ни сайту, ни ssh: выключен, завис или закрыт сетью", Seen
		a.Todo = append(a.Todo, Step{"посмотреть на него в панели хостинга", ""})
	} else if kind(r) == code && r.Status >= 500 {
		a.Letter = letter(a, code, oneoff.Verdict{Key: "error"}.Plain)
	}
	return a
}
