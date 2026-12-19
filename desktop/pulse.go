package main

import (
	"strconv"
	"sync"
	"time"

	"github.com/TimurTurdyev/tim/internal/servers"
	"github.com/TimurTurdyev/tim/internal/srvinfo"
	"github.com/TimurTurdyev/tim/report"
)

const (
	pulseLeft   = "открыли другой экран"
	pulseFilter = "сервер скрыли фильтром"
	pulseClosed = "окно закрыли"
	pulseHidden = "окно свернули или спрятали"
)

// pulseView: наблюдение за сервером для его карточки. Списки идут от новых к старым.
type pulseView struct {
	Alias   string       `json:"alias"`
	Entry   string       `json:"entry"` // как вход был записан при запуске
	Login   string       `json:"login,omitempty"`
	Every   int          `json:"every"` // секунды
	Run     int          `json:"run"`
	On      bool         `json:"on"`
	Started int64        `json:"started"`
	Ended   int64        `json:"ended,omitempty"`
	Cut     string       `json:"cut,omitempty"` // почему остановилось само
	Asking  int64        `json:"asking,omitempty"`
	Limit   int          `json:"limit"` // секунды на один ответ
	Next    int64        `json:"next,omitempty"`
	Count   int          `json:"count"`
	Fails   int          `json:"fails"`
	Head    string       `json:"head"`
	Fresh   bool         `json:"fresh"`
	Verdict pulseVerdict `json:"verdict"`
	Beats   []pulseBeat  `json:"beats"`
	Gauges  []pulseGauge `json:"gauges"`
}

type pulseVerdict struct {
	Level report.Level `json:"level"`
	Said  string       `json:"said"`
	Why   string       `json:"why,omitempty"`
	More  string       `json:"more,omitempty"`
	Since int64        `json:"since,omitempty"`
}

type pulseBeat struct {
	At     int64  `json:"at"`
	Took   int64  `json:"took"` // миллисекунды
	Text   string `json:"text,omitempty"`
	Linked bool   `json:"linked"`
}

type pulseGauge struct {
	Name   string       `json:"name"`
	Num    string       `json:"num,omitempty"`
	Note   string       `json:"note,omitempty"`
	Unit   string       `json:"unit,omitempty"`
	High   string       `json:"high,omitempty"`
	Level  report.Level `json:"level"`
	At     int64        `json:"at,omitempty"`
	Least  float64      `json:"least"`
	Values []*float64   `json:"values"`
}

func pulseOf(alias string, w servers.Watched) *pulseView {
	v := w.Verdict()
	out := &pulseView{Alias: alias, Entry: w.Entry, Login: w.Login, Every: int(w.Every.Seconds()), Run: w.Run, On: w.On, Started: millis(w.Started), Ended: millis(w.Ended),
		Cut: w.Cut(), Asking: millis(w.Asking), Limit: int(srvinfo.PulseLimit.Seconds()), Next: millis(w.Next), Count: w.Count, Fails: w.Fails,
		Verdict: pulseVerdict{v.Level, v.Said, v.Why, v.More, millis(v.Since)}}
	out.Head, out.Fresh = w.Head()
	for _, b := range w.Beats {
		one := pulseBeat{At: millis(b.At), Took: b.Took.Milliseconds(), Linked: b.Linked()}
		if b.Trouble != nil {
			one.Text = b.Trouble.Text
		}
		out.Beats = append(out.Beats, one)
	}
	for _, g := range w.Gauges() {
		out.Gauges = append(out.Gauges, pulseGauge{g.Name, g.Num, g.Note, g.Unit, g.High, g.Level, millis(g.At), g.Least, g.Values})
	}
	return out
}

// pulseGate: по нему Go узнает опоздавшую команду страницы. Era меняется при каждом закрытии или скрытии окна: все, что
// нажато раньше, уже не действует. Turn - номер последней выполненной команды.
type pulseGate struct {
	Era  int64 `json:"era"`
	Turn int64 `json:"turn"`
}

// livePulse: одно наблюдение на все окно. Запросы страницы могут обогнать друг друга, поэтому выполняется самый новый.
type livePulse struct {
	mu   sync.Mutex
	gate pulseGate
	now  *servers.Follow
	news chan struct{} // есть что показать
}

func newLivePulse() *livePulse { return &livePulse{news: make(chan struct{}, 1)} }

// tell зовется и под замком, поэтому только будит showPulse.
func (p *livePulse) tell() {
	select {
	case p.news <- struct{}{}:
	default:
	}
}

func (p *livePulse) see() (gate pulseGate, v *pulseView) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.now != nil {
		v = pulseOf(p.now.Alias, p.now.See())
	}
	return p.gate, v
}

// take зовется под замком.
func (p *livePulse) take(at pulseGate) bool {
	if at.Era != p.gate.Era || at.Turn <= p.gate.Turn {
		return false
	}
	p.gate = at
	return true
}

// start: entry и login - запись и цель, которые были на экране. false - нажали до закрытия окна.
func (p *livePulse) start(at pulseGate, alias string, every time.Duration, entry, login string) bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	if entry == "" || !p.take(at) {
		return at.Era == p.gate.Era
	}
	if p.now == nil {
		p.now = servers.NewFollow(alias, p.tell)
	} else if p.now.Alias != alias {
		p.now = p.now.Next(alias, pulseLeft)
	}
	p.now.Pick(every)
	p.now.Start(entry, login)
	return true
}

// stop: why пусто - остановил человек. Возвращает, за кем следили.
func (p *livePulse) stop(at pulseGate, why string) string {
	p.mu.Lock()
	defer p.mu.Unlock()
	if !p.take(at) || p.now == nil || !p.now.See().On {
		return ""
	}
	p.now.Halt(why)
	return p.now.Alias
}

// cut: окно закрыли или спрятали. Останавливает всегда, конца начатого захода не ждет.
func (p *livePulse) cut(why string) *servers.Follow {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.gate = pulseGate{Era: p.gate.Era + 1}
	if p.now != nil {
		p.now.Halt(why)
	}
	p.tell()
	return p.now
}

// end: программа закрывается, ssh после нее остаться не должен.
func (p *livePulse) end() {
	if f := p.cut(pulseClosed); f != nil {
		f.Leave(pulseClosed)
	}
}

func (a *desk) showPulse() {
	for range a.pulse.news {
		gate, now := a.pulse.see()
		a.change(func(v *view) { v.PulseGate, v.Pulse = gate, now })
	}
}

func gateOf(era, turn string) pulseGate {
	e, err := strconv.ParseInt(era, 10, 64)
	if err != nil {
		e = -1
	}
	t, _ := strconv.ParseInt(turn, 10, 64)
	return pulseGate{e, t}
}

func (a *desk) startPulse(at pulseGate, alias, seconds, entry, login string) {
	n, _ := strconv.Atoi(seconds)
	if !a.pulse.start(at, alias, time.Duration(n)*time.Second, entry, login) {
		a.say("Наблюдение не начато: окно закрывали. Нажми еще раз")
	}
}

func (a *desk) leavePulse(at pulseGate, filtered bool) {
	why := pulseLeft
	if filtered {
		why = pulseFilter
	}
	if name := a.pulse.stop(at, why); name != "" {
		a.say("Наблюдение за " + name + " остановлено")
	}
}
