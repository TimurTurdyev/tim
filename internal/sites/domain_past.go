package sites

import (
	"slices"
	"strings"
	"time"

	"github.com/TimurTurdyev/tim/internal/cache"
	"github.com/TimurTurdyev/tim/internal/domaudit"
	"github.com/TimurTurdyev/tim/internal/inspect"
	"github.com/TimurTurdyev/tim/internal/paths"
	"github.com/TimurTurdyev/tim/internal/ui"
)

const pastKept = 40

// За чем следит история домена, по порядку показа.
const (
	pastSite  = "адрес сайта"
	pastMX    = "MX"
	pastNS    = "NS"
	pastTXT   = "TXT"
	pastOwner = "регистратор"
	pastPaid  = "оплачен до"
	pastCAA   = "CAA"
)

var pastOrder = []string{pastSite, pastMX, pastNS, pastTXT, pastCAA, pastOwner, pastPaid}

// domainState: что домен отвечал в один из разборов. В Facts только то, о чем ответ был: пустой список - записи нет.
type domainState struct {
	At    time.Time           `json:"at"`
	Last  time.Time           `json:"last"` // когда то же самое видели в последний раз
	Facts map[string][]string `json:"facts"`
}

type domainPast struct {
	States []domainState `json:"states"`
}

// Event: что изменилось между двумя разборами. After - когда видели прежнее, At - когда новое.
type Event struct {
	After time.Time `json:"after"`
	At    time.Time `json:"at"`
	What  string    `json:"what"`
	Was   []string  `json:"was,omitempty"`
	Now   []string  `json:"now,omitempty"`
}

func pastPath(domain string) string { return cache.Path(paths.State("names", "past"), domain) }

// recordPast дополняет историю домена этим разбором. Возвращает перемены, свежие первыми, и с какого дня идет история.
func recordPast(rep *domaudit.Report, about domainAbout, now time.Time) (events []Event, since time.Time) {
	path := pastPath(rep.Domain)
	e, _ := cache.Load[domainPast](path)
	past := e.Value
	if len(rep.Hosts) > 0 { // DNS молчал - судить не о чем
		past = past.add(domainFactsNow(rep, about), now)
		_ = cache.Store(path, past, 0o600)
	}
	if len(past.States) == 0 {
		return nil, time.Time{}
	}
	return past.events(), past.States[0].At
}

// add: то же, что в прошлый раз, новой строкой не становится; о чем сегодня не узнали, то берется прежним.
func (p domainPast) add(facts map[string][]string, now time.Time) domainPast {
	if len(p.States) == 0 {
		return domainPast{[]domainState{{now, now, facts}}}
	}
	last := &p.States[len(p.States)-1]
	same := true
	for k, was := range last.Facts {
		if got, ok := facts[k]; !ok {
			facts[k] = was
		} else if !slices.Equal(was, got) {
			same = false
		}
	}
	if same { // узнали впервые - не перемена
		last.Last, last.Facts = now, facts
		return p
	}
	p.States = append(p.States, domainState{now, now, facts})
	if extra := len(p.States) - pastKept; extra > 0 {
		p.States = p.States[extra:]
	}
	return p
}

func (p domainPast) events() []Event {
	var out []Event
	for i := len(p.States) - 1; i > 0; i-- {
		was, now := p.States[i-1], p.States[i]
		for _, what := range pastOrder {
			before, known := was.Facts[what]
			if after := now.Facts[what]; known && !slices.Equal(before, after) {
				out = append(out, Event{After: was.Last, At: now.At, What: what, Was: before, Now: after})
			}
		}
	}
	return out
}

// domainFactsNow: ответы этого разбора. Узлы CDN меняются от вопроса к вопросу, поэтому вместо них - чья это сеть.
func domainFactsNow(rep *domaudit.Report, about domainAbout) map[string][]string {
	out := map[string][]string{}
	set := func(what string, values []string) {
		slices.Sort(values)
		out[what] = slices.Compact(append([]string{}, values...))
	}
	addrs := addrIndex(rep)
	for _, h := range rep.Hosts {
		if h.Name != rep.Domain {
			continue
		}
		var at []string
		for _, ip := range h.IPs {
			if a := addrs[ip]; a.CDN {
				at = append(at, strings.TrimSpace(ownerText(a)+" (CDN)"))
			} else {
				at = append(at, ip)
			}
		}
		set(pastSite, at)
	}
	servers := func(list []domaudit.Server) []string {
		var names []string
		for _, s := range list {
			names = append(names, strings.ToLower(s.Name))
		}
		return names
	}
	for what, values := range map[string][]string{pastMX: servers(rep.MX), pastNS: servers(rep.NS), pastTXT: slices.Clone(rep.TXT)} {
		if !slices.Contains(rep.Unanswered, what) {
			set(what, values)
		}
	}
	if z := rep.Zone; z != nil && z.CAA.State != domaudit.Unsure {
		set(pastCAA, slices.Clone(z.CAA.Values))
	}
	if d := about.reg; d != nil {
		if d.Registrar != "" {
			set(pastOwner, []string{d.Registrar})
		}
		if !d.Expires.IsZero() {
			set(pastPaid, []string{d.Expires.Format("02.01.2006")})
		}
	}
	return out
}

// eventText: перемена одной строкой.
func eventText(e Event) string {
	side := func(list []string) string {
		if len(list) == 0 {
			return "нет"
		}
		return ui.Clip(strings.Join(cut(list, 4), ", "), whatWidth)
	}
	return e.What + ": было " + side(e.Was) + " -> стало " + side(e.Now)
}

// movedText: где имена стояли раньше по чужой базе.
func movedText(m domaudit.Moved) string {
	parts := []string{strings.Join(cut(m.Names, 4), ", ")}
	for _, s := range []string{m.AS.Owner(), m.Country, m.PTR} {
		if s != "" {
			parts = append(parts, s)
		}
	}
	return strings.Join(parts, " · ")
}

// registered: "2016" - с какого года домен зарегистрирован; пусто - реестр не говорит.
func registered(d *inspect.Domain) string {
	if d == nil || d.Created.IsZero() {
		return ""
	}
	return d.Created.Format("2006")
}
