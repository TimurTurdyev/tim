package main

import (
	"context"
	"net/http"
	"sync"

	"github.com/TimurTurdyev/tim/internal/oneoff"
	"github.com/TimurTurdyev/tim/internal/sites"
)

// onceView: разовая проверка одного имени. Done - последний законченный итог, Live - то, что уже ответили в идущей.
type onceView struct {
	Host   string       `json:"host"`
	Show   string       `json:"show"`
	Busy   bool         `json:"busy"`
	Halted bool         `json:"halted,omitempty"` // последнюю проверку остановили
	Live   *oneoff.Look `json:"live,omitempty"`
	Done   *oneoff.Look `json:"done,omitempty"`
	Diff   *oneoff.Diff `json:"diff,omitempty"`
	Letter string       `json:"letter,omitempty"`
}

// liveOnce: разовая проверка живет только в памяти окна. Команды страницы упорядочены так же, как у наблюдения.
type liveOnce struct {
	mu   sync.Mutex
	gate pulseGate
	now  *onceView
	base *oneoff.Look // с чем сравнивать: первый итог по этому имени или выбранный человеком
	stop context.CancelFunc
	run  int
	news chan struct{}
}

type onceName struct {
	Host    string `json:"host,omitempty"`
	Show    string `json:"show,omitempty"`
	Trimmed bool   `json:"trimmed,omitempty"`
	Error   string `json:"error,omitempty"`
}

func newLiveOnce() *liveOnce { return &liveOnce{news: make(chan struct{}, 1), stop: func() {}} }

func (o *liveOnce) tell() {
	select {
	case o.news <- struct{}{}:
	default:
	}
}

func (o *liveOnce) see() (pulseGate, *onceView) {
	o.mu.Lock()
	defer o.mu.Unlock()
	if o.now == nil {
		return o.gate, nil
	}
	v := *o.now
	return o.gate, &v
}

// take зовется под замком.
func (o *liveOnce) take(at pulseGate) bool {
	if at.Era != o.gate.Era || at.Turn <= o.gate.Turn {
		return false
	}
	o.gate = at
	return true
}

// start: другое имя начинает с чистого листа, то же самое держит прежний итог на экране до нового.
func (o *liveOnce) start(at pulseGate, host string) {
	o.mu.Lock()
	defer o.mu.Unlock()
	if !o.take(at) {
		return
	}
	o.halt()
	if o.now == nil || o.now.Host != host {
		o.now, o.base = &onceView{Host: host, Show: oneoff.Show(host)}, nil
	}
	o.now.Busy, o.now.Halted = true, false
	ctx, stop := context.WithCancel(context.Background())
	o.stop = stop
	mine := o.run
	go func() {
		defer stop()
		look, whole := oneoff.Run(ctx, host, func(l oneoff.Look) {
			o.mu.Lock()
			defer o.mu.Unlock()
			if o.run == mine {
				o.now.Live = &l
				o.tell()
			}
		})
		o.mu.Lock()
		defer o.mu.Unlock()
		if o.run == mine && whole {
			o.finish(look)
		}
	}()
	o.tell()
}

// finish зовется под замком.
func (o *liveOnce) finish(look oneoff.Look) {
	o.now.Busy, o.now.Live, o.now.Done, o.now.Diff = false, nil, &look, nil
	if o.base == nil {
		o.base = &look
	} else {
		o.now.Diff = oneoff.Compare(*o.base, look)
	}
	o.now.Letter = oneoff.Letter(look, o.now.Diff)
	o.tell()
}

// halt зовется под замком. После него поздние ответы прежней проверки уже ничьи.
func (o *liveOnce) halt() {
	o.stop()
	o.run++
	if o.now != nil && o.now.Busy {
		o.now.Busy, o.now.Live, o.now.Halted = false, nil, true
	}
	o.tell()
}

func (o *liveOnce) end(at pulseGate) {
	o.mu.Lock()
	defer o.mu.Unlock()
	if o.take(at) {
		o.halt()
	}
}

// rebase: дальше сравнивать с тем итогом, что на экране.
func (o *liveOnce) rebase(at pulseGate) {
	o.mu.Lock()
	defer o.mu.Unlock()
	if !o.take(at) || o.now == nil || o.now.Done == nil || o.now.Busy {
		return
	}
	o.base, o.now.Diff = o.now.Done, nil
	o.now.Letter = oneoff.Letter(*o.now.Done, nil)
	o.tell()
}

// clear: окно закрыли, в памяти ничего не остается.
func (o *liveOnce) clear() {
	o.mu.Lock()
	defer o.mu.Unlock()
	o.gate = pulseGate{Era: o.gate.Era + 1}
	o.halt()
	o.now, o.base = nil, nil
}

// onceAPI: имя идет в теле запроса, как и остальное вписанное руками. Само по себе оно в сеть не выходит.
func (a *desk) onceAPI(mux *http.ServeMux) {
	mux.HandleFunc("POST /api/once", func(w http.ResponseWriter, r *http.Request) {
		q := form(w, r)
		at := gateOf(q.Get("era"), q.Get("turn"))
		var out onceName
		switch q.Get("do") {
		case "name", "start":
			host, trimmed, err := sites.OneName(q.Get("name"))
			if err != nil {
				out.Error = err.Error()
				break
			}
			out = onceName{Host: host, Show: oneoff.Show(host), Trimmed: trimmed}
			if q.Get("do") == "start" {
				a.once.start(at, host)
			}
		case "stop":
			a.once.end(at)
		case "base":
			a.once.rebase(at)
		default:
			out.Error = "такого действия нет"
		}
		answer(w, out)
	})
}

func (a *desk) showOnce() {
	for range a.once.news {
		gate, now := a.once.see()
		a.change(func(v *view) { v.OnceGate, v.Once = gate, now })
	}
}
