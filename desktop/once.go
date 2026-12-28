package main

import (
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/TimurTurdyev/tim/internal/guard"
	"github.com/TimurTurdyev/tim/internal/history"
	"github.com/TimurTurdyev/tim/internal/inspect"
	"github.com/TimurTurdyev/tim/internal/oneoff"
	"github.com/TimurTurdyev/tim/internal/sites"
)

// onceView: открытая карточка имени. Domain - чей это поддомен, его и разбирают целиком; Scans - tim сам проверит
// порты его серверов. Audit - какой командой спросить безопасность: чужой сайт осторожно. Saved - разовая проверка, Known и
// Differs - что говорит мониторинг о своем сайте.
type onceView struct {
	oneoff.Saved
	Known   []oneoff.Tab `json:"known,omitempty"`
	Differs string       `json:"differs,omitempty"`
	File    string       `json:"file,omitempty"` // как назвать сохраненный отчет
	Domain  string       `json:"domain"`
	Scans   bool         `json:"scans,omitempty"`
	Audit   string       `json:"audit"`
	Tiles   []sites.Tile `json:"tiles,omitempty"`
	Visit   *visit       `json:"visit,omitempty"`
}

// liveOnce: разовые проверки живут только в памяти окна. Команды страницы упорядочены так же, как у наблюдения.
type liveOnce struct {
	shelf oneoff.Shelf
	news  chan struct{}

	mu   sync.Mutex
	gate pulseGate
	open string // чья карточка на экране
}

// onceForm: в запрос проверки помещается скопированная из браузера команда со всеми cookie.
const onceForm = 128 << 10

type onceName struct {
	Host    string `json:"host,omitempty"`
	Show    string `json:"show,omitempty"`
	Trimmed bool   `json:"trimmed,omitempty"`
	Error   string `json:"error,omitempty"`
}

func newLiveOnce() *liveOnce {
	o := &liveOnce{news: make(chan struct{}, 1)}
	o.shelf.Tell = o.tell
	return o
}

func (o *liveOnce) tell() {
	select {
	case o.news <- struct{}{}:
	default:
	}
}

// see: что показать в карточке; nil - карточка закрыта.
func (o *liveOnce) see() (pulseGate, *oneoff.Saved) {
	o.mu.Lock()
	defer o.mu.Unlock()
	if o.open == "" {
		return o.gate, nil
	}
	if s := o.shelf.Get(o.open); s != nil {
		return o.gate, s
	}
	return o.gate, &oneoff.Saved{Host: o.open, Show: oneoff.Show(o.open)}
}

// obey выполняет команду страницы, если ее не обогнала более поздняя. Нет - значит не выполнена.
func (o *liveOnce) obey(at pulseGate, do func()) bool {
	o.mu.Lock()
	defer o.mu.Unlock()
	if at.Era != o.gate.Era || at.Turn <= o.gate.Turn {
		return false
	}
	o.gate = at
	do()
	o.tell()
	return true
}

// show открывает карточку. Проверка другого имени останавливается: ее уже не видно.
func (o *liveOnce) show(at pulseGate, host string) bool {
	return o.obey(at, func() {
		if o.open != host {
			o.shelf.Stop("")
		}
		o.open = host
	})
}

func (o *liveOnce) start(at pulseGate, host string, how oneoff.Ask) bool {
	return o.obey(at, func() {
		o.open = host
		o.shelf.Start(host, how)
	})
}

func (o *liveOnce) end(at pulseGate) bool {
	return o.obey(at, func() { o.shelf.Stop("") })
}

// leave: с карточки ушли. Законченные итоги остаются в недавних.
func (o *liveOnce) leave(at pulseGate) bool {
	return o.obey(at, func() {
		o.shelf.Stop("")
		o.open = ""
	})
}

// clear: окно закрыли, в памяти ничего не остается.
func (o *liveOnce) clear() {
	o.mu.Lock()
	defer o.mu.Unlock()
	o.gate = pulseGate{Era: o.gate.Era + 1}
	o.open = ""
	o.shelf.Reset()
}

// onceAPI: имя идет в теле запроса, как и остальное вписанное руками. Само по себе оно в сеть не выходит.
func (a *desk) onceAPI(mux *http.ServeMux) {
	mux.HandleFunc("POST /api/once", func(w http.ResponseWriter, r *http.Request) {
		q := formUpTo(w, r, onceForm)
		at := gateOf(q.Get("era"), q.Get("turn"))
		var out onceName
		done := true
		switch q.Get("do") {
		case "stop":
			done = a.once.end(at)
		case "leave":
			if done = a.once.leave(at); done {
				a.visits.end()
			}
		case "clear":
			if done = a.once.obey(at, a.once.shelf.Clear); done {
				a.visits.drop("")
			}
		case "unvisit":
			if done = a.once.obey(at, func() {}); done {
				a.visits.end()
			}
		case "name", "open", "start", "all", "base", "forget", "star", "visit":
			host, trimmed, err := sites.OneName(q.Get("name"))
			if err != nil {
				out.Error = err.Error()
				break
			}
			out = onceName{Host: host, Show: oneoff.Show(host), Trimmed: trimmed}
			how, err := oneoff.NewAsk(host, q.Get("as"), q.Get("own"))
			if err != nil {
				out.Error = err.Error()
				break
			}
			switch q.Get("do") {
			case "open":
				if done = a.once.show(at, host); done {
					a.visits.others(host)
				}
			case "start":
				if done = a.once.start(at, host, how); done {
					a.visits.others(host)
				}
			case "visit":
				if done = canVisit && a.once.obey(at, func() { a.once.open = host }); done {
					a.visits.start(host)
				}
			case "all":
				if done = a.once.start(at, host, how); done {
					a.visits.others(host)
					a.gather(host, q.Get("mode"))
				}
			case "base":
				// seen - какой итог был на экране: пришедший после него человек еще не видел.
				if seen, err := time.Parse(time.RFC3339Nano, q.Get("seen")); err == nil {
					done = a.once.obey(at, func() { a.once.shelf.Rebase(host, seen) })
				}
			case "forget":
				if done = a.once.obey(at, func() { a.once.shelf.Forget(host) }); done {
					a.visits.drop(host)
				}
			case "star":
				if a.isSite(host) {
					done = a.once.obey(at, func() { a.once.shelf.Star(host) })
				}
			}
		default:
			out.Error = "такого действия нет"
		}
		if !done {
			out.Error = "действие не выполнено: окно успело измениться, повтори"
		}
		answer(w, out)
	})
	mux.HandleFunc("GET /api/sites/changes", func(w http.ResponseWriter, _ *http.Request) {
		var out struct {
			List  []sites.SiteChange `json:"list"`
			Error string             `json:"error,omitempty"`
		}
		var err error
		names, _ := a.shownSites()
		if out.List, err = sites.LastChanges(names); err != nil {
			out.Error = err.Error()
		}
		answer(w, out)
	})
}

// auditLine: чужой сайт не спрашивают о секретах и портах баз.
func auditLine(host string, own bool) string {
	if own {
		return "audit " + host
	}
	return "audit " + host + " --gentle"
}

// gather: к разовой проверке - домен целиком и безопасность. Итоги страница найдет среди разборов.
func (a *desk) gather(host, mode string) {
	domain := inspect.Registrable(host)
	hosts, _ := a.shownSites()
	for _, line := range []string{strings.TrimSpace("domain " + domain + " " + mode), auditLine(host, sites.OwnDomain(hosts, domain))} {
		go a.runHere(line)
	}
}

// shownSites: свои сайты на экране; known - список уже прочитан, пусть и пустой.
func (a *desk) shownSites() (names []string, known bool) {
	a.mu.Lock()
	defer a.mu.Unlock()
	names = make([]string, 0, len(a.view.Sites))
	for _, s := range a.view.Sites {
		names = append(names, s.Name)
	}
	return names, a.view.SitesKnown
}

// seenBy: последний ответ наблюдения, если оно знает о сайте больше других.
func (a *desk) seenBy(host string) (last *sites.Seen, own bool) {
	a.mu.Lock()
	defer a.mu.Unlock()
	i := siteAt(&a.view, host)
	if i < 0 {
		return nil, false
	}
	if o := a.view.Sites[i].Open; o != nil && o.From == history.Watch {
		last = &sites.Seen{Level: o.Level, Text: o.Text, At: time.UnixMilli(o.At)}
	}
	return last, true
}

func (a *desk) showOnce() {
	for range a.once.news {
		gate, saved := a.once.see()
		var card *onceView
		if saved != nil {
			card = &onceView{Saved: *saved, Domain: inspect.Registrable(saved.Host)}
			hosts, _ := a.shownSites()
			card.Scans = sites.OwnDomain(hosts, card.Domain)
			card.Audit, card.Tiles = auditLine(saved.Host, card.Scans), sites.LookTiles(saved.Done)
			if last, own := a.seenBy(saved.Host); own {
				card.Known, card.Differs = sites.KnownTabs(saved.Host, last), sites.Differs(saved.Host, last, saved.Done)
			}
			var g *guard.Seen
			if saved.Done != nil {
				g = saved.Done.Guard()
			}
			card.Visit = a.visits.see(saved.Host, g)
			if saved.Done != nil {
				card.File = oneoff.FileName(saved.Host, saved.Done.Ended)
			}
		}
		recent := a.once.shelf.Recent()
		var stars []string
		if names, known := a.shownSites(); known {
			stars = a.once.shelf.Stars(names)
		}
		a.change(func(v *view) { v.OnceGate, v.Once, v.Recent, v.Stars = gate, card, recent, stars })
	}
}
