package why

import (
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/TimurTurdyev/tim/internal/reach"
	"github.com/TimurTurdyev/tim/internal/srvinfo"
	"github.com/TimurTurdyev/tim/internal/ui"
	"github.com/TimurTurdyev/tim/report"
)

// Чем был прошлый сбой.
const (
	Down    = "down"    // сайт отвечал ошибкой вместо страниц
	Partly  = "partly"  // ошибку получала часть запросов
	OnePage = "page"    // не открывалась одна страница
	WebOff  = "web"     // веб-сервер стоял
	Reboot  = "reboot"  // сервер перезагружался
	Silence = "silence" // запросы до сервера не доходили
)

// pastShown: сколько последних сбоев показать.
const pastShown = 10

// Day: что было с сайтом за сутки.
type Day struct {
	Site   string       `json:"site"`
	Asked  time.Time    `json:"asked"`
	Level  report.Level `json:"level"`
	Text   string       `json:"text"`
	Now    string       `json:"now"` // что видно снаружи сейчас
	Open   bool         `json:"open"`
	Server string       `json:"server,omitempty"`
	Since  time.Time    `json:"since,omitzero"` // с какого времени помнит журнал запросов
	Falls  []Fall       `json:"falls"`
	More   int          `json:"more,omitempty"` // сбоев до первого показанного
	Slow   []PageTime   `json:"slow,omitempty"` // страницы, которые собирались дольше 2 с
	Facts  []string     `json:"facts,omitempty"`
	Todo   []Step       `json:"todo,omitempty"`
	Unread []string     `json:"unread,omitempty"`
	Letter string       `json:"letter,omitempty"`

	Key     string `json:"-"`
	Reached bool   `json:"-"`
}

// Fall: один прошлый сбой. To - первый хороший ответ после него; пусто - его еще не было.
type Fall struct {
	Kind   string     `json:"kind"`
	From   time.Time  `json:"from"`
	To     time.Time  `json:"to,omitzero"`
	Before time.Time  `json:"last_ok,omitzero"`
	Bad    int        `json:"bad,omitempty"`
	Good   int        `json:"good,omitempty"`
	Code   int        `json:"code,omitempty"`
	Page   string     `json:"page,omitempty"`
	Alone  bool       `json:"one_visitor,omitempty"`
	Key    string     `json:"key,omitempty"`
	Text   string     `json:"text,omitempty"`
	Sure   string     `json:"sure"`
	Proof  *Proof     `json:"proof,omitempty"`
	Times  int        `json:"times,omitempty"` // сколько раз улика записана за время сбоя
	Near   []Neighbor `json:"near,omitempty"`
	After  string     `json:"after,omitempty"` // после чего прошло
}

// whole: сайт не работал целиком, а не отдельная страница или часть запросов.
func (f Fall) whole() bool { return f.Kind != Partly && f.Kind != OnePage }

func (f Fall) long() time.Duration { return max(0, f.To.Sub(f.From)) }

// Glance: взгляд снаружи без разбора причин - открывается сайт сейчас или нет.
func Glance(v Views, now time.Time) Answer {
	a := Answer{Site: v.Site, Asked: now, Outside: v.First.Text, Level: report.Bad}
	if kind(v.First) == fine && !v.Loop {
		a.Level, a.Open = report.OK, true
	}
	return a
}

// Past рассказывает о сбоях за сутки. a - взгляд снаружи прямо сейчас.
func Past(a Answer, r *reach.Result, w srvinfo.Why, to Visit) Day {
	j := &judge{a: &a, w: w, kind: kind(r), r: r, Visit: to}
	if w.Now.IsZero() {
		j.w.Now = a.Asked
	} else {
		a.Asked = w.Now
	}
	d := Day{Site: a.Site, Asked: a.Asked, Now: r.Text, Open: a.Open, Server: to.Alias, Reached: j.reached(), Falls: []Fall{}}
	for _, u := range w.Unread {
		d.Unread = append(d.Unread, unread(u))
	}
	if !d.Reached && w.Conf == "files" && j.holder() == "" && (len(w.Names) == 0 || w.Block == "default") {
		d.Key, d.Level, d.Text = "no-site", report.Warn, "На сервере "+to.Alias+" в "+webName(w)+" нет такого сайта"
		return d
	}
	if !j.tied() {
		d.Facts = append(d.Facts, "Нашего запроса в журналах сервера не видно, и адрес сайта с ним не сверен: сбои могли быть и не этого сайта")
	}
	d.Falls = append(d.Falls, j.stops()...)
	l := j.log()
	var past *srvinfo.WhyPast
	if l != nil {
		past = l.Past
	}
	if past != nil {
		d.Since, d.More = past.Since, past.More
		for _, q := range past.Quiet {
			if !slices.ContainsFunc(d.Falls, func(f Fall) bool { return f.From.Before(q.To) && f.To.After(q.From) }) {
				d.Falls = append(d.Falls, Fall{Kind: Silence, From: q.From, To: q.To, Before: q.From, Sure: Near, Key: "silence"})
			}
		}
		for _, e := range past.Episodes {
			if f := j.fallOf(e); f.Key != "visitor" || f.Sure != Seen { // ошибки вызвал робот битыми запросами
				d.Falls = append(d.Falls, f)
			}
		}
		if past.Stray > 0 {
			d.Facts = append(d.Facts, "Кроме этого, отдельных ответов с ошибкой: "+strconv.Itoa(past.Stray)+", последний в "+stamp(past.StrayLast, a.Asked))
		}
		if d.Slow = slowPages(l.Slow); len(d.Slow) > 0 && !w.Shared {
			d.Facts = append(d.Facts, paceWords(d.Slow))
		}
		if w.Shared && !l.Sorted {
			d.Facts = append(d.Facts, "Журнал запросов общий с другими сайтами, имени сайта в нем нет: какие ошибки его, не видно")
		}
	}
	slices.SortStableFunc(d.Falls, func(a, b Fall) int { // сначала то, что касалось всего сайта
		if a.whole() != b.whole() {
			if a.whole() {
				return -1
			}
			return 1
		}
		return a.From.Compare(b.From)
	})
	if n := len(d.Falls) - pastShown; n > 0 {
		d.More, d.Falls = d.More+n, d.Falls[n:]
	}
	blind := ""
	if past == nil || w.Shared && !l.Sorted {
		blind = "журнал запросов сайта не разобрать"
		if slices.Contains(w.Unread, srvinfo.WhyUnread{What: srvinfo.WhyRequests, Why: srvinfo.Turned}) {
			blind = "журнал запросов сайта выключен"
		} else if slices.ContainsFunc(w.Unread, func(u srvinfo.WhyUnread) bool {
			return strings.HasPrefix(u.What, srvinfo.WhyRequests) && u.Why == srvinfo.TimedOut
		}) {
			blind = "журнал запросов сайта прочитан не до конца"
		}
	}
	d.sum(blind)
	d.caddyDay(j)
	return d
}

// stops: когда веб-сервер стоял, а сервер перезагружали.
func (j *judge) stops() (out []Fall) {
	from := j.w.Now.Add(-day)
	boot := j.w.Boot
	for _, n := range webs {
		var off srvinfo.WhyEvent
		for _, e := range j.w.Events {
			if e.Unit != n+".service" {
				continue
			}
			switch {
			case e.Kind != srvinfo.Started:
				if off.At.IsZero() || off.Kind == srvinfo.Stopped && e.Kind == srvinfo.Failed {
					off = e
				}
			case off.At.IsZero() || e.At.Sub(off.At) < 5*time.Second || off.At.Before(from):
				off = srvinfo.WhyEvent{}
			default:
				f := Fall{Kind: WebOff, From: off.At, To: e.At, Before: off.At, Sure: Seen, Key: "web-down", Text: "Веб-сервер " + n + " " + happens[off.Kind] + " и снова запущен только в " + stamp(e.At, j.a.Asked)}
				if !boot.IsZero() && off.At.Before(boot) && e.At.After(boot) {
					f.Kind, f.Key, f.Text = Reboot, "reboot", "Сервер перезагружался"
				}
				f.Proof = &Proof{Line: off.Unit + " " + happens[off.Kind], Source: "журнал системы", At: off.At}
				if j.w.Units[off.Unit] == "active" { // остальные тут не держат сайт
					out = append(out, f)
				}
				off = srvinfo.WhyEvent{}
			}
		}
	}
	if boot.After(from) && !slices.ContainsFunc(out, func(f Fall) bool { return f.Kind == Reboot }) {
		f := Fall{Kind: Reboot, From: boot, To: boot, Sure: Seen, Key: "reboot", Text: "Сервер перезагружался"}
		i := slices.IndexFunc(j.w.Events, func(e srvinfo.WhyEvent) bool {
			return e.Kind == srvinfo.Started && !e.At.Before(boot) && slices.Contains(webs, strings.TrimSuffix(e.Unit, ".service")) && j.w.Units[e.Unit] == "active"
		})
		if i >= 0 {
			f.To = j.w.Events[i].At
		}
		f.Proof = &Proof{Line: "сервер включился", Source: "/proc/stat", At: boot}
		out = append(out, f)
	}
	return out
}

// fallOf: сбой, который виден по ответам сайта, и его причина.
func (j *judge) fallOf(e srvinfo.WhyEpisode) Fall {
	f := Fall{Kind: Down, From: e.From, To: e.End, Before: e.Before, Bad: e.Bad, Good: e.Good, Code: e.Code(), Alone: e.Clients == 1, Sure: Unknown}
	switch {
	case e.Sole:
		f.Kind, f.Page = OnePage, e.Page
	case e.Bad < e.Good:
		f.Kind = Partly
	}
	a := Answer{Site: j.a.Site, Asked: j.a.Asked, Outage: &Outage{From: e.From, Before: e.Before}}
	p := &judge{a: &a, w: j.w, kind: code, r: &reach.Result{Status: f.Code}, Visit: j.Visit}
	p.w.Errors = e.Errors
	kept, _ := survivors(e.Errors)
	fit := slices.DeleteFunc(kept, func(x srvinfo.WhyError) bool { i := signOf(x); return i < 0 || !p.fitted(signs[i].key, x) })
	times, all := map[int]int{}, map[int]int{} // во втором и те строки, про которые не видно, чьи они
	for _, x := range fit {
		if all[signOf(x)] += x.Count; !x.Near {
			times[signOf(x)] += x.Count
		}
	}
	best := frequent(times, e.Bad)
	if best < 0 || times[best]*2 < e.Bad {
		best = frequent(all, e.Bad)
	}
	if best >= 0 {
		x := fit[slices.IndexFunc(fit, func(x srvinfo.WhyError) bool { return signOf(x) == best })]
		f.Key, f.Times = signs[best].key, times[best]
		f.Proof = &Proof{Line: x.Text, Source: "журнал ошибок " + j.web(), At: x.First}
		if f.Sure = Near; f.Times*2 >= e.Bad {
			f.Sure = Seen
		}
		f.Text = p.was(signs[best], x, e)
	}
	a.Text = f.Text // о чем уже сказано, в соседях не повторяем
	p.neighbors()
	f.Near = a.Near
	f.After = p.healed(e)
	return f
}

// frequent: примета, которая объясняет хотя бы половину плохих ответов. Таких несколько - первая по порядку, таких нет - самая частая.
func frequent(times map[int]int, bad int) int {
	best := -1
	for i, n := range times {
		switch enough := n*2 >= bad; {
		case best < 0, enough && (times[best]*2 < bad || i < best), !enough && times[best]*2 < bad && (n > times[best] || n == times[best] && i < best):
			best = i
		}
	}
	return best
}

// fitted: такая ошибка объясняет такой ответ. Состояние служб сейчас о прошлом не говорит, поэтому отказ одного адреса
// из нескольких объяснением не считается, пока не отказали и остальные.
func (j *judge) fitted(key string, e srvinfo.WhyError) bool {
	if j.w.Web != srvinfo.Caddy && (key == "backend" || key == "upstream" || key == "pool") {
		for _, a := range j.peers(e.Addr) {
			if a != e.Addr && !slices.ContainsFunc(j.w.Errors, func(x srvinfo.WhyError) bool { return x.Addr == a && signOf(x) == signOf(e) }) {
				return false
			}
		}
	}
	status := j.r.Status
	if codes, ok := apacheCodes[key]; ok && j.w.Web == srvinfo.Apache {
		return status >= 500 && slices.Contains(codes, status)
	}
	switch key {
	case "limited", "backend", "busy", "socket", "pool":
		return status == 502 || status == 503
	case "upstream":
		return status >= 502 && status <= 504
	case "slow":
		return status == 503 || status == 504
	case "broke":
		return status == 502 || status == 503
	case "rule", "noindex", "waf", "crash":
		return false // это ответ 403, а он сбоем не считается
	}
	return !strings.Contains(e.Text, "while logging request")
}

// was: причина прошлого сбоя словами.
func (j *judge) was(s sign, x srvinfo.WhyError, e srvinfo.WhyEpisode) string {
	till := e.End
	if till.IsZero() {
		till = j.w.Now
	}
	stood := func(unit string) string {
		for i, ev := range j.w.Events {
			if ev.Unit != unit || ev.Kind == srvinfo.Started || ev.At.After(till) || ev.At.Before(e.From.Add(-around)) || !e.Before.IsZero() && ev.At.Before(e.Before.Add(-slack)) {
				continue
			}
			text := strings.TrimSuffix(unit, ".service") + " " + happens[ev.Kind] + " в " + stamp(ev.At, j.a.Asked)
			if n := slices.IndexFunc(j.w.Events[i:], func(n srvinfo.WhyEvent) bool { return n.Unit == unit && n.Kind == srvinfo.Started }); n >= 0 {
				text += ", снова запущен в " + stamp(j.w.Events[i+n].At, j.a.Asked)
			}
			return text
		}
		return ""
	}
	switch s.key {
	case "backend":
		if unit := j.unitOf(x.Addr); unit != "" {
			if text := stood(unit); text != "" {
				return text
			}
			return strings.TrimSuffix(unit, ".service") + " не принимал соединения"
		}
		if b, ok := j.boxAt(x.Addr); ok && b.State == "running" && !b.Started.Before(e.From.Add(-slack)) && !b.Started.After(till.Add(slack)) {
			return "Контейнер " + b.Name + " стоял и снова запущен в " + stamp(b.Started, j.a.Asked)
		}
		return "По адресу " + strings.TrimPrefix(x.Addr, "unix:") + " никто не отвечал"
	case "db":
		for _, n := range bases[s.base].units {
			if text := stood(n + ".service"); text != "" {
				return "Сайт не мог подключиться к базе: " + text
			}
		}
	case "upstream":
		return about(was[s.key][0], j.web()) + ": " + x.Addr
	}
	return about(was[s.key][0], j.web())
}

// healed: служба, которая запустилась прямо перед первым хорошим ответом.
func (j *judge) healed(e srvinfo.WhyEpisode) string {
	if e.End.IsZero() {
		return ""
	}
	for _, ev := range slices.Backward(j.w.Events) {
		if ev.Kind == srvinfo.Started && !ev.At.Before(e.Last.Add(-slack)) && !ev.At.After(e.End.Add(time.Second)) {
			return "запустился " + strings.TrimSuffix(ev.Unit, ".service") + " в " + stamp(ev.At, j.a.Asked)
		}
	}
	return ""
}

// sum: итог суток. blind - почему ответов сайта мы не видели: тогда и "не падал" сказать нельзя.
func (d *Day) sum(blind string) {
	n, total := 0, time.Duration(0)
	for _, f := range d.Falls {
		if f.whole() {
			n++
			total += f.long()
		}
	}
	d.Level = report.Warn
	since := "За сутки "
	if from := d.Asked.Add(-day); d.Since.After(from.Add(time.Hour)) {
		since = "С " + stamp(d.Since, d.Asked) + ", откуда помнит журнал, "
	}
	switch {
	case n > 0:
		d.Text = since + "сайт не работал " + ui.Count(n+d.More, "раз", "раза", "раз")
		if total >= time.Second && d.More == 0 {
			d.Text += ", всего " + ui.Short(total)
		}
	case len(d.Falls) > 0:
		d.Text = since + "сайт целиком не падал, но ошибки были"
	case blind != "":
		d.Level, d.Text = report.Skip, "Были ли сбои, не видно: "+blind
	default:
		d.Level, d.Text = report.OK, since+"сбоев не было"
	}
	if d.Open {
		d.Text = "Сейчас открывается. " + d.Text
		d.Letter = d.letter()
		return
	}
	d.Level, d.Text = report.Bad, "Сейчас не открывается. "+d.Text
	d.Todo = append(d.Todo, Step{"почему не открывается сейчас", "tim why " + d.Site})
}
