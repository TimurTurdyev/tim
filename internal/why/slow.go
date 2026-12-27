package why

import (
	"cmp"
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/TimurTurdyev/tim/internal/reach"
	"github.com/TimurTurdyev/tim/internal/srvinfo"
	"github.com/TimurTurdyev/tim/internal/ui"
	"github.com/TimurTurdyev/tim/report"
)

// SlowPage: ключ ответа о странице, которая открывается, но долго. Причина, если она нашлась, его уточняет.
const SlowPage = "slow-page"

// SlowFrom: страница, которая заставила ждать первый байт дольше, медленная.
const SlowFrom = 1500 * time.Millisecond

// plainPath: такой путь можно вставить в команду.
var plainPath = regexp.MustCompile(`^/[\w./-]+$`)

// Slow: насколько страница медленная и что ее держит.
type Slow struct {
	First  int64          `json:"first_ms"`
	Again  int64          `json:"again_ms,omitempty"`  // второй раз, пока tim смотрел на сервер
	Around int64          `json:"around_ms,omitempty"` // мимо кэша, если второй раз страница пришла из него
	Shares map[string]int `json:"shares,omitempty"`    // чем был занят запрос: сколько снимков
	Pages  []PageTime     `json:"pages,omitempty"`     // страницы, которые за сутки чаще всего собирались долго
}

type PageTime struct {
	Page   string `json:"page"`
	Asked  int    `json:"asked"`
	Slow   int    `json:"slow"`
	Middle int64  `json:"slow_ms"` // сколько в среднем собиралась, когда медленно
	Worst  int64  `json:"worst_ms"`
}

// Tries: страница, открытая еще раз, пока tim смотрел, чем занят сервер. Around - третий раз, мимо кэша.
type Tries struct{ Again, Around *reach.Result }

// Opened: страница открылась, а не ответила ошибкой.
func Opened(r *reach.Result) bool { return r != nil && r.Stop == "" && r.Status < 400 }

// SlowOver: какой ответ этой страницы считать медленным, если с первого раза ее пришлось ждать first.
func SlowOver(first time.Duration) time.Duration { return max(time.Second, first/2) }

// Slowly дополняет взгляд снаружи тем, что рассказал сервер о медленной странице.
func Slowly(a Answer, r *reach.Result, w srvinfo.Why, to Visit) Answer {
	j, t := newJudge(&a, r, w, to), to.Tries
	a.Slow = &Slow{First: r.First.Milliseconds()}
	for _, x := range []struct {
		r  *reach.Result
		ms *int64
	}{{t.Again, &a.Slow.Again}, {t.Around, &a.Slow.Around}} {
		if Opened(x.r) {
			*x.ms = x.r.First.Milliseconds()
		}
	}
	watch := j.w.Watch
	a.Reached = j.hit() || watch.End == srvinfo.WatchOurs && j.direct()
	switch {
	case j.holder() == "" && j.w.Conf == "files" && len(j.w.Names) == 0 && !a.Reached:
		j.unsure("no-site", "На сервере "+j.Alias+" в "+j.web()+" нет такого сайта")
		return a
	case !a.Reached && j.absent():
		j.fact("Так бывает, когда сайт отдает другой сервер, CDN или кэш")
		j.unsure("moved", "В журнале "+j.Alias+" нашего запроса нет: похоже, ответил не он")
		return a
	}
	j.slowSince()
	h, ok := j.held()
	switch {
	case ok:
		j.tell(h)
	case j.onTheWay(), j.failing(t), j.quick(t):
	default:
		j.unsure(SlowPage, a.Text+". Что ее держит, не видно: "+j.blind())
	}
	j.pace()
	j.stuck()
	j.facts()
	if a.Sure == Seen && a.Who != Me {
		if words := h.words; words[0] != "" {
			a.Letter = letter(a, slowly, func() (string, string) { return words[0], words[1] })
		}
	}
	return a
}

// newJudge: то, с чего начинается любой разбор.
func newJudge(a *Answer, r *reach.Result, w srvinfo.Why, to Visit) *judge {
	j := &judge{a: a, w: w, kind: kind(r), r: r, Visit: to}
	a.Server, a.Unread = to.Alias, nil
	for _, u := range w.Unread {
		a.Unread = append(a.Unread, unread(u))
	}
	if d := a.Asked.Sub(w.Now).Abs(); w.Now.IsZero() {
		j.w.Now = a.Asked
	} else {
		if d > time.Minute {
			a.Facts = append(a.Facts, "Часы сервера расходятся с твоими на "+ui.Short(d))
		}
		a.Asked = w.Now // дальше все время по часам сервера
	}
	return j
}

// direct: адрес сайта принадлежит этому серверу, и соединение с адреса tim на нем - наше, а не чужое через CDN.
func (j *judge) direct() bool { addr, known := j.away(); return known && addr == "" }

// tell: ответ, у которого есть улика.
func (j *judge) tell(h holding) {
	a := j.a
	h.soften()
	took := "за " + long(time.Duration(cmp.Or(a.Slow.Around, a.Slow.Again, a.Slow.First))*time.Millisecond)
	a.Slow.Shares = h.shares
	j.say(h.key, "Открывается, но медленно, "+took+". "+h.text)
	if a.Slow.Around > 0 {
		j.fact("Второй раз страница пришла за " + long(time.Duration(a.Slow.Again)*time.Millisecond) + ": похоже, из кэша. Медленно, когда ее в нем нет")
	}
	a.Proof = &Proof{Line: h.seen(), Source: "процессы", At: j.w.Now}
	switch h.key {
	case "slow-mysql", "slow-many":
		if strings.HasPrefix(h.tick.Program, "m") && h.tick.Doing == "mysql" {
			j.remote("посмотреть, какие запросы идут", "mysqladmin -v processlist", "")
		}
	case "slow-memory", "slow-cpu", "slow-starved", "slow-queue":
		j.todo("что занимает сервер", "tim server "+j.Alias+" --run top")
	}
}

// soften: на это ушло меньше половины времени.
func (h *holding) soften() {
	if h.share*2 < h.ticks {
		h.text = "Дольше всего так: " + lower(h.text)
	}
}

// onTheWay: сервер отдал страницу быстро, а ждать пришлось долго.
func (j *judge) onTheWay() bool {
	for _, l := range j.w.Logs {
		if l.Readable() && j.recent(l.OwnHit) && l.OwnTook > 0 && l.OwnTook < j.r.First/3 && j.r.First-l.OwnTook > time.Second {
			j.a.Proof = &Proof{Line: j.web() + " отдал эту страницу за " + long(l.OwnTook), Source: "журнал запросов", At: l.OwnHit}
			return j.say("slow-way", "Открывается, но медленно, за "+long(j.r.First)+". Сервер отдал страницу за "+long(l.OwnTook)+", остальное ушло на дорогу до него")
		}
	}
	return false
}

// failing: открылась медленно, а следом ответила ошибкой.
func (j *judge) failing(t Tries) bool {
	for _, r := range []*reach.Result{t.Again, t.Around} {
		if r != nil && r.Stop == "" && r.Status >= 400 {
			return j.say("slow-error", "Открывается через раз: сначала за "+long(j.r.First)+", а следом ответила ошибкой "+strconv.Itoa(r.Status))
		}
	}
	return false
}

// quick: второй раз страница открылась быстро, и ловить было нечего.
func (j *judge) quick(t Tries) bool {
	if limit := SlowOver(j.r.First); !Opened(t.Again) || t.Again.First >= limit || t.Around != nil && (!Opened(t.Around) || t.Around.First >= limit) {
		return false
	}
	j.fact("Что держало ее в первый раз, уже не видно. Так бывает после обновления сайта или когда устарел кэш")
	return j.say("slow-once", "Открывается то медленно, то быстро: сначала за "+long(j.r.First)+", потом за "+long(t.Again.First))
}

// blind: почему не видно, что держит страницу.
func (j *judge) blind() string {
	x := j.w.Watch
	switch {
	case x.End == "" && j.w.NoSudo:
		return "чтобы смотреть на процессы, нужен sudo без пароля"
	case x.End == "", x.End == srvinfo.WatchArch:
		return "посмотреть на процессы сервера не вышло"
	case x.End == srvinfo.WatchUnseen, !j.direct():
		return "запрос приходит на сервер через кого-то еще, и среди других его не узнать"
	case x.End == srvinfo.WatchCrowd:
		return "с твоего адреса пришли сразу несколько запросов"
	case x.End == srvinfo.WatchMany:
		return "одновременно шло несколько похожих запросов, и какой из них наш, не понять"
	case x.End == srvinfo.WatchNone:
		return "среди запросов, которые " + j.web() + " передал приложению, нашего не видно"
	case x.End == srvinfo.WatchLost, x.End == srvinfo.WatchKept:
		return "по дороге к приложению наш запрос потерялся из виду"
	}
	return "ответ пришел раньше, чем это стало видно"
}

// slowSince: с какого времени страница медленная. Без времени ответа в журнале этого не узнать.
func (j *judge) slowSince() {
	l := j.log()
	if l == nil || j.w.Shared {
		return
	}
	if !l.Timed {
		field := "$request_time"
		switch j.w.Web {
		case srvinfo.Apache:
			field = "%D"
		case srvinfo.Caddy:
			field = "duration в секундах"
		}
		j.fact("С какого времени так, не знаю: в журнале запросов нет времени ответа (" + field + ")")
		return
	}
	for _, o := range l.Outages {
		if o.Of == srvinfo.Main && o.Bad >= enoughTicks && (o.After < 5 || j.w.Now.Sub(o.Last) < around) {
			j.a.Outage = &Outage{From: o.From, Before: o.Before, Bad: o.Bad, Good: o.Inside + o.After, slow: true}
		}
	}
	if who := l.Who[srvinfo.Main]; j.a.Outage != nil && who.Bad > 0 {
		j.a.Who = Others
		if o := j.a.Outage; o.Good > o.Bad {
			j.a.Who = Part
		}
	}
}

// pace: какие страницы сайта медленнее всего.
func (j *judge) pace() {
	l := j.log()
	if l == nil || j.w.Shared {
		return
	}
	if j.a.Slow.Pages = slowPages(l.Slow); len(j.a.Slow.Pages) > 0 {
		j.fact(paceWords(j.a.Slow.Pages))
	}
}

func slowPages(list []srvinfo.WhyPace) []PageTime {
	out := make([]PageTime, 0, len(list))
	for _, p := range list {
		if p.Slow > 0 {
			out = append(out, PageTime{Page: p.Page, Asked: p.Asked, Slow: p.Slow, Middle: (p.Took / time.Duration(p.Slow)).Milliseconds(), Worst: p.Worst.Milliseconds()})
		}
	}
	return out
}

func paceWords(list []PageTime) string {
	var out []string
	for _, p := range list[:min(3, len(list))] {
		out = append(out, fmt.Sprintf("%s - %s из %d, в среднем %s", p.Page, ui.Count(p.Slow, "раз", "раза", "раз"), p.Asked, long(time.Duration(p.Middle)*time.Millisecond)))
	}
	return "Дольше всего за сутки открывались: " + strings.Join(out, "; ")
}

// stuck: что говорит журнал медленных запросов PHP.
func (j *judge) stuck() {
	x := j.w.Watch
	if x.Pool.Name == "" {
		return
	}
	if x.Stuck.Here != "" {
		j.fact("В это время PHP был здесь: " + x.Stuck.Here)
	}
	if n := x.Stuck.Count; n > 0 && len(x.Stuck.Places) > 0 {
		p := x.Stuck.Places[0]
		j.fact(fmt.Sprintf("За сутки PHP записал %s дольше %s, чаще всего он стоял здесь: %s", ui.Count(n, "запрос", "запроса", "запросов"), x.Pool.SlowFrom, p.Where))
		if plainPath.MatchString(x.Pool.SlowLog) {
			j.remote("прочитать, где именно", "tail -n 60 "+x.Pool.SlowLog, "")
		}
	}
	if x.Pool.SlowFrom == "" && j.a.Sure == Seen {
		j.fact("Журнал медленных запросов PHP выключен (request_slowlog_timeout): с ним было бы видно и место в коде")
	}
}

// hold: страница так и не открылась, но видно, что ее держало.
func (j *judge) hold() (words [2]string) {
	if j.w.Watch.End == "" || !slices.Contains([]string{"slow", "hang", "unknown", "near"}, j.a.Key) {
		return words
	}
	if t := j.Tries.Again; Opened(t) {
		j.a.Open = true
		j.fact("Второй раз страница открылась, за " + long(t.First))
		return words
	}
	h, ok := j.held()
	if !ok {
		return words
	}
	h.soften()
	if j.a.Key == "unknown" || j.a.Key == "near" {
		j.say("slow", "Приложение не ответило")
		j.a.Near = nil
	}
	j.a.Text += ". " + h.text
	if j.a.Proof == nil {
		j.a.Proof = &Proof{Line: h.seen(), Source: "процессы", At: j.w.Now}
	} else {
		j.fact("Пока tim открывал страницу еще раз, было видно: " + h.seen())
	}
	j.stuck()
	return h.words
}

// long: "4.2 с" или "300 мс".
func long(d time.Duration) string {
	if d < time.Second {
		return strconv.FormatInt(max(d.Milliseconds(), 1), 10) + " мс"
	}
	return fmt.Sprintf("%.1f с", d.Seconds())
}

// slowPage: снаружи видно, что страница открывается, но долго.
func slowPage(a Answer, r *reach.Result) Answer {
	a.Level, a.Key, a.Sure, a.Who = report.Warn, SlowPage, Seen, Nobody
	a.Text = "Открывается, но медленно, за " + long(r.First)
	a.Outside = fmt.Sprintf("Ответ %d, первого байта ждали %s", r.Status, long(r.First))
	return a
}
