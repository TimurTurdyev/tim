package why

import (
	"net/netip"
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
	// slack: на сколько расходятся записи об одном и том же в разных журналах.
	slack = 10 * time.Second
)

var (
	webNames = map[string]string{srvinfo.Nginx: "nginx", srvinfo.Apache: "Apache", srvinfo.Caddy: "Caddy"}
	happens  = map[string]string{srvinfo.Started: "запущен", srvinfo.Stopped: "остановлен", srvinfo.StartFailed: "не запустился", srvinfo.Failed: "упал",
		srvinfo.OutOfMemory: "остановлен ядром: не хватило памяти"}
	unreadWhy = map[string]string{srvinfo.Denied: "нет прав", srvinfo.Absent: "нет такого файла", srvinfo.TimedOut: "не ответил за 4 с", srvinfo.Down: "не отвечает",
		srvinfo.TooLate: "не успел", srvinfo.Turned: "выключен", srvinfo.Syslog: "пишется в syslog", srvinfo.Special: "не обычный файл", srvinfo.HighOnly: "пишутся только тяжелые ошибки",
		"format": "свой формат строк"}
)

type judge struct {
	a    *Answer
	w    srvinfo.Why
	kind string
	r    *reach.Result
	Visit
}

// Visit: заход на сервер. Login - куда ведет его вход, Took - сколько прошло от начала проверки снаружи до этого захода.
type Visit struct {
	Alias string
	Login []netip.Addr
	Took  time.Duration
	Page  string // какую страницу искать в журналах; пусто - главную
}

// Inside дополняет взгляд снаружи тем, что рассказал сервер.
func Inside(a Answer, r *reach.Result, w srvinfo.Why, to Visit) Answer {
	j := &judge{a: &a, w: w, kind: kind(r), r: r, Visit: to}
	a.Server, a.Unread = to.Alias, nil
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
	j.w.Errors = slices.Clone(w.Errors)
	for i, e := range w.Errors { // ошибка прошлого запуска или страницы, открытой в браузере, о нынешнем ответе не говорит
		j.w.Errors[i].Mine = e.Mine && j.recent(e.Last)
	}
	if s := w.Lost.Root.State; s == srvinfo.PathShut || s == srvinfo.PathDenied {
		a.Unread = append(a.Unread, "папка сайта: "+unreadWhy[srvinfo.Denied])
	}
	a.Reached = j.reached()
	j.outage()
	j.history()
	if !j.cause() {
		j.guess()
	}
	j.facts()
	if j.missing() && a.Who == Nobody && slices.Contains(same, a.Key) {
		a.Who = All
	}
	if a.Sure == Seen && j.kind != badCert && !j.tied() {
		a.Sure, a.Who = Near, Nobody
		j.fact("Нашего запроса в журналах сервера не видно, и адрес сайта с ним не сверен: дело может быть и не здесь")
	}
	key := a.Key
	if a.Sure == Near {
		if key != "near" && key != "clock" {
			a.Text = "Возможная причина: " + lower(a.Text)
		}
		key = "near"
	}
	if words, ok := told[key]; ok && a.Who != Me && (a.Sure != Near || j.answered()) {
		a.Letter = letter(a, j.how(), func() (string, string) { return words[0], words[1] })
	}
	served := j.served()
	if served {
		j.fact("Пока tim проверял, другие посетители эту страницу получали")
	}
	if (served || a.Open) && a.Who != Me { // клиент увидит, что сайт открыт, и письмо окажется неправдой
		a.Letter, a.Who = "", Part
	}
	return a
}

func (j *judge) how() string {
	if j.missing() {
		return gone
	}
	return j.kind
}

// tied: улика относится к этому сайту - сервер видел наш запрос, или адрес сайта принадлежит ему.
func (j *judge) tied() bool {
	addr, known := j.away()
	return j.reached() || known && addr == ""
}

// recent: это могло случиться от нынешней проверки.
func (j *judge) recent(at time.Time) bool { return j.w.Now.Sub(at) <= j.Took+slack }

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
	alias := j.Alias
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
	if t := l.Good[srvinfo.Main]; t.After(l.Good[srvinfo.Any]) {
		return t
	}
	return l.Good[srvinfo.Any]
}

// began: первая ошибка нынешнего сбоя; пусто - неизвестна.
func (j *judge) began() (first time.Time) {
	if j.a.Outage != nil {
		return j.a.Outage.From
	}
	mine := j.mine()
	for _, e := range j.w.Errors {
		same := slices.ContainsFunc(mine, func(m srvinfo.WhyError) bool { return m.Text == e.Text && m.Addr == e.Addr })
		if same && (first.IsZero() || e.First.Before(first)) {
			first = e.First
		}
	}
	return first
}

// then: событие похоже на начало сбоя - оно между последним хорошим ответом и первой ошибкой. Остальное могли
// остановить давно и нарочно.
func (j *judge) then(at time.Time) bool {
	good, first := j.lastGood(), j.began()
	if good.IsZero() {
		good = j.w.Now.Add(-day)
	}
	return !at.IsZero() && !at.Before(good.Add(-slack)) && (first.IsZero() || !at.After(first.Add(slack)))
}

// served: пока tim проверял, другие получали эту же страницу, и ошибки у них редкость.
func (j *judge) served() bool {
	l, o := j.log(), j.a.Outage
	return l != nil && !j.w.Shared && (o == nil || o.Good > 3*o.Bad) && j.a.Who != Me && j.answered() && l.Good[srvinfo.Main].After(j.w.Now.Add(-j.Took))
}

// answered: сайт принял запрос. Остальное в журналах веб-сервера не видно.
func (j *judge) answered() bool {
	return j.r.Stop != reach.TLS && (j.kind == code || j.kind == hang || j.kind == cut)
}

// outage: с какого времени и у кого. По общему журналу этого не узнать, а без ответа сайта запросов в журнале и не будет.
func (j *judge) outage() {
	l := j.log()
	if l == nil || j.w.Shared || !j.answered() || (j.w.Block == "default" || j.w.Block == "plain" || j.holder() != "") && !j.reached() {
		return
	}
	last := func(of string) (o srvinfo.WhyOutage) {
		for _, x := range l.Outages {
			if x.Of == of {
				o = x
			}
		}
		return o
	}
	all, good := last(srvinfo.Any), l.Good[srvinfo.Any]
	for _, of := range []string{srvinfo.Main, srvinfo.Any} {
		o, who := last(of), l.Who[of]
		old := j.w.Now.Sub(o.Last) > fresh
		switch {
		case o.From.IsZero():
			continue
		// После давней ошибки были хорошие ответы - тот сбой кончился. А на других страницах бывает своя беда: она
		// говорит о сайте, только если хороших ответов там нет совсем.
		case o.After > 0 && old, of == srvinfo.Any && who.Good > 0:
			continue
		// Главную открывают редко: что ее давняя ошибка прошла, видно по другим страницам.
		case of == srvinfo.Main && good.After(o.From) && (old && good.After(o.Last) || all.From.After(o.From) && all.After == 0 && l.Who[srvinfo.Any].Good == 0):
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
	by, silent := j.holder(), j.w.Port == "silent" && !j.published("443")
	if by != "" {
		j.fact("443 держит " + by + ", его журналы tim не читает")
	}
	switch {
	case j.kind == badCert:
		return j.renewed()
	case j.r.Stop == reach.TCP || j.r.Stop == reach.TLS:
		return j.closed(silent)
	case by == "" && j.w.Conf == "files" && (len(j.w.Names) == 0 || j.w.Block == "default" && j.absent()):
		return j.unsure("no-site", "На сервере "+j.Alias+" в "+j.web()+" нет такого сайта")
	case j.asleep(by):
		return true
	case by == "" && j.kind == code && j.absent():
		j.a.Outage = nil
		j.fact("Так бывает, когда сайт отдает другой сервер, CDN или кэш")
		return j.unsure("moved", "В журнале "+j.Alias+" нашего запроса нет: похоже, ответил не он")
	}
	if silent {
		j.fact("Порт 443 здесь никто не слушает: https принимает кто-то перед этим сервером")
	}
	switch j.w.Block {
	case "default":
		if j.stranger() {
			return true
		}
		j.fact("Своего блока для этого имени в " + j.web() + " нет, отвечает блок по умолчанию")
	case "plain":
		j.fact("В " + j.web() + " этот сайт есть только без https: https за него принимает кто-то другой")
	}
	if by != "" && !j.hit() { // чужая для сайта ошибка: его блок мог остаться от прежних времен
		return false
	}
	if j.signed() || j.refused() {
		return true
	}
	if j.r.Status == 503 && len(j.w.Closed) > 0 {
		j.a.Proof = &Proof{Line: "есть файл " + j.w.Closed[0].Text, Source: "папка сайта", At: j.w.Closed[0].At}
		return j.say("maintenance", "Сайт переведен в режим обслуживания")
	}
	return j.space() || j.quiet()
}

func (j *judge) published(port string) bool {
	return slices.ContainsFunc(j.w.Boxes, func(b srvinfo.WhyBox) bool { return b.State == "running" && slices.Contains(b.Ports, port) })
}

// web: имя веб-сервера, о котором речь.
func (j *judge) web() string { return webName(j.w) }

func webName(w srvinfo.Why) string {
	if name := webNames[w.Web]; name != "" {
		return name
	}
	return "веб-сервер"
}

// holder: кто держит 443, если не веб-сервер, который tim читает.
func (j *judge) holder() string {
	switch by := j.w.PortBy; {
	case j.published("443") || by == "docker-proxy":
		return "docker"
	case j.w.Port == "listen" && by != "" && by != j.w.WebUnit:
		return by
	}
	return ""
}

// reached: наш запрос дошел до этого сервера и кончился так же, как видно снаружи. Другой наш запрос, к соседнему сайту
// или страницей раньше, этого не доказывает.
func (j *judge) reached() bool { return len(j.mine()) > 0 && j.holder() == "" || j.hit() }

// hit: наш запрос с тем же исходом есть в журнале запросов.
func (j *judge) hit() bool {
	return slices.ContainsFunc(j.w.Logs, func(l srvinfo.WhyLog) bool {
		return l.Readable() && j.recent(l.OwnHit) && (j.w.Block != "default" || !j.w.Shared)
	})
}

// fine: этот сервер на наш запрос ответил хорошо, хотя снаружи видна ошибка.
func (j *judge) fine() bool {
	return !j.w.Shared && !j.reached() && slices.ContainsFunc(j.w.Logs, func(l srvinfo.WhyLog) bool {
		return l.Readable() && j.recent(l.OwnLast) && l.OwnCode >= 200 && l.OwnCode < 400
	})
}

// absent: журнал запросов такой, что наш запрос был бы в нем виден, но его там нет.
func (j *judge) absent() bool {
	if j.reached() || j.w.Conf != "files" || j.w.Block == "plain" || j.w.SoftLog || j.w.Lost.OwnLog || len(j.w.Logs) == 0 || j.logsFull() != "" {
		return false
	}
	return !slices.ContainsFunc(j.w.Logs, func(l srvinfo.WhyLog) bool {
		return !l.Readable() || l.Nameless || l.Own > 0 && j.w.Now.Sub(l.OwnLast) < fresh+time.Minute
	}) && !slices.ContainsFunc(j.w.Unread, func(u srvinfo.WhyUnread) bool { return strings.HasPrefix(u.What, srvinfo.WhyRequests) })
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

// space: место кончилось, и своей ошибки веб-сервер уже не записал. Полный раздел одних только журналов сайту не мешает.
func (j *judge) space() bool {
	if j.kind == code && j.r.Status < 500 || j.deaf() {
		return false
	}
	i := slices.IndexFunc(j.w.Errors, func(e srvinfo.WhyError) bool {
		return signs[0].re.MatchString(whole(e)) && !strings.Contains(e.Text, "while logging request") && j.w.Now.Sub(e.Last) < fresh
	})
	logs, root := j.logsFull(), j.mountOf(j.w.Root)
	switch full := root.Mount != "" && root.Full(); {
	case i >= 0 && full: // чужая ошибка сама по себе о нашем запросе не говорит
		j.proof(j.w.Errors[i])
	case logs != "" && full:
		j.a.Proof = &Proof{Line: "на разделе " + root.Mount + " не осталось места, " + j.web() + " не может дописать даже свой журнал", Source: "df", At: j.w.Now}
	case logs != "":
		j.todo("что занимает место", "tim server "+j.Alias+" --run disk")
		j.say("blind", "Раздел с журналами "+logs+" полон, поэтому что с сайтом, по ним не видно")
		j.a.Sure = Unknown
		return true
	default:
		return false
	}
	return j.full(signs[0].text)
}

func (j *judge) full(text string) bool {
	j.todo("что занимает место", "tim server "+j.Alias+" --run disk")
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

// deaf: веб-сервер ответил, что приложения нет, и там, куда он отдает запросы, действительно никто не слушает.
func (j *judge) deaf() bool { return j.dead() != "" && (j.r.Status == 502 || j.r.Status == 503) }

// quiet: своей ошибки в журнале нет.
func (j *judge) quiet() bool {
	if dead := j.dead(); j.deaf() && (j.blindErrors() || j.logsFull() != "") {
		j.a.Proof = &Proof{Line: j.web() + " отдает запросы на " + dead + ", там никто не слушает", Source: "ss", At: j.w.Now}
		return j.backend(dead)
	}
	if j.kind != hang || !j.reached() {
		return false
	}
	// В журнале видно только то, что запрос дошел до веб-сервера. До приложения он дошел, если оно здесь и слушает: там, где
	// никто не слушает, отказ пришел бы сразу.
	states := map[string]bool{}
	for _, b := range j.w.Backends {
		states[b.State] = true
	}
	if delete(states, "silent"); len(states) == 1 && states["listen"] {
		return j.say("slow", "Приложение приняло запрос и не ответило за "+ui.Short(reach.Usual.HTTP))
	}
	for _, b := range j.w.Backends {
		if !j.here(b.Addr) {
			j.fact("Приложение на другом сервере, " + b.Addr + ": отвечает ли оно, отсюда не видно")
			break
		}
	}
	return j.say("hang", "Сервер принял запрос и не ответил за "+ui.Short(reach.Usual.HTTP))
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
	mine := j.mine()
	own := slices.IndexFunc(mine, func(e srvinfo.WhyError) bool { return !e.App && signOf(e) < 0 })
	app := slices.IndexFunc(mine, func(e srvinfo.WhyError) bool { return e.App })
	switch {
	case own >= 0 && j.reached():
		j.proof(mine[own])
		j.a.Text = "Причину не знаю, но " + j.web() + " записал ошибку на наш же запрос"
	case app >= 0: // само сообщение не показываем: в него пишут что угодно, вплоть до паролей
		j.fact("На наш запрос приложение записало в журнал ошибок " + j.web() + ": " + kindOf(mine[app]))
		j.todo("прочитать его", "tim server "+j.Alias+" --run errors")
	case len(mine) > 0:
	case j.fine():
		j.fact("Этот сервер ответил tim без ошибки: ее отдал другой сервер, или она уже прошла")
	case j.kind != code:
	case !j.reached():
		j.fact("Свой запрос в журналах сервера tim не узнал")
	case !j.blindErrors():
		j.fact(j.web() + " своей ошибки на наш запрос не записал: код " + strconv.Itoa(j.r.Status) + " отдало приложение или правило в его настройке")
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
	if a.Open {
		a.Text, a.Who = "Сайт открывается не всегда: "+lower(a.Text), Part
		return a
	}
	if dead { // письма нет: так же выглядит и сервер, который закрыт только для этого компьютера
		a.Key, a.Text, a.Sure = "dead", "Сервер не отвечает ни сайту, ни ssh: выключен, завис или закрыт сетью", Seen
		a.Todo = append(a.Todo, Step{"посмотреть на него в панели хостинга", ""})
	} else if kind(r) == code && r.Status >= 500 {
		a.Letter = letter(a, code, oneoff.Verdict{Key: "error"}.Plain)
	}
	return a
}
