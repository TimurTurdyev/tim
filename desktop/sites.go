package main

import (
	"cmp"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/TimurTurdyev/tim/internal/config"
	"github.com/TimurTurdyev/tim/internal/health"
	"github.com/TimurTurdyev/tim/internal/history"
	"github.com/TimurTurdyev/tim/internal/sites"
	"github.com/TimurTurdyev/tim/report"
)

// Группы списка сайтов по порядку на экране.
const (
	siteBad = iota
	siteWarn
	siteOK
	siteUnknown // еще ни разу не проверяли или ответили не на все
)

const (
	checkOpen = "сайт"
	checkMail = "почта"
)

// site: строка списка сайтов и ее карточка.
type site struct {
	Name    string      `json:"name"`
	Mail    string      `json:"mail"` // домен, чью почту показывает проверка
	Group   int         `json:"group"`
	Busy    bool        `json:"busy"`
	At      int64       `json:"at"` // когда проверен, 0 - никогда
	Checks  []check     `json:"checks"`
	Open    *opened     `json:"open,omitempty"`
	Steps   *stepsView  `json:"steps,omitempty"`
	Follow  *followView `json:"follow,omitempty"`
	watched *opened

	turn int // какая проверка сейчас идет
}

// opened: открывается ли сайт с этой машины - по самому новому из ответов. From - обычная проверка, шаги или наблюдение.
type opened struct {
	Level report.Level `json:"level"`
	Text  string       `json:"text"`
	Brief string       `json:"brief,omitempty"` // причина в паре слов, если Text длинный
	At    int64        `json:"at"`
	From  string       `json:"from"`

	TLS bool `json:"tls,omitempty"` // до ответа не дошло: оборвалось на сертификате или шифровании

	asked int64 // когда спросили: по нему и видно, чей ответ новее
}

// part: одна запись почты домена.
type part struct {
	Name  string       `json:"name"`
	Level report.Level `json:"level"`
	Why   string       `json:"why,omitempty"`
	At    int64        `json:"at,omitempty"`
	Old   bool         `json:"old,omitempty"` // последний раз не прочитана, это прежний ответ
}

type check struct {
	Name  string       `json:"name"`
	Level report.Level `json:"level"`
	Text  string       `json:"text"`
	Why   string       `json:"why,omitempty"`
	Fix   string       `json:"fix,omitempty"`
	By    string       `json:"by,omitempty"` // кто ответил после перенаправления
	At    int64        `json:"at,omitempty"` // когда получен ответ, если не вместе с остальными
	Retry *retry       `json:"retry,omitempty"`
	Part  bool         `json:"part,omitempty"` // прочитано не все
	// Unread: на что не ответили и прежнего ответа тоже нет.
	Unread string `json:"unread,omitempty"`
	Parts  []part `json:"parts,omitempty"`
}

// unsure: по этой проверке нельзя сказать, что все хорошо. Срок домена многие зоны не отдают вовсе.
func (c check) unsure() bool { return c.Part || c.Level == report.Skip && c.Name != "домен" }

// retry: последний раз ответили не на все, недостающее - из прежнего ответа.
type retry struct {
	Unread string `json:"unread"`
	Since  int64  `json:"since"`
}

// siteOf: пустое at - сам сайт еще не проверяли, известно только то, что есть в r.
func siteOf(r health.Row, at time.Time) site {
	s := site{Name: r.Name, Mail: sites.MailDomain(r.Name), Group: siteUnknown}
	if !at.IsZero() {
		s.At, s.Group = at.UnixMilli(), siteOK
	}
	for _, c := range r.Checks {
		one := check{Name: c.Name, Level: c.Level, Text: c.Text, Why: strings.TrimPrefix(c.Detail, c.Name+": "), Fix: c.Fix, By: c.By, Unread: c.Unread}
		one.At = millis(c.At)
		one.Part = c.Name == checkMail && c.Incomplete()
		if one.Part && !at.IsZero() {
			s.Group = siteUnknown
		}
		for _, p := range c.Parts {
			one.Parts = append(one.Parts, part{p.Name, p.Level, strings.Join(p.Why, "; "), millis(p.At), p.Old()})
		}
		if c.Retry != nil {
			one.Retry = &retry{c.Retry.Unread, c.Retry.Since.UnixMilli()}
		}
		s.Checks = append(s.Checks, one)
	}
	// После одного разбора известна только часть проверок: о непроверенном молчать нельзя.
	if !at.IsZero() {
		for _, name := range []string{checkOpen, "сертификат", checkMail} {
			if !slices.ContainsFunc(s.Checks, func(c check) bool { return c.Name == name }) {
				s.Checks = append(s.Checks, check{Name: name, Text: "-"})
				s.Group = siteUnknown
			}
		}
	}
	return s
}

// judgeSite: где строке стоять. Почта к тому, открывается ли сайт, отношения не имеет: ее беда - замечание.
func judgeSite(s *site) {
	list := []*opened{ofCheck(s), s.watched}
	if s.Steps != nil {
		list = append(list, s.Steps.open)
	}
	if s.Follow != nil {
		list = append(list, s.Follow.open)
	}
	for _, o := range list {
		if o != nil && (s.Open == nil || o.asked > s.Open.asked) {
			s.Open = o
		}
	}
	worst := report.Skip
	if s.Open != nil {
		worst = s.Open.Level
	}
	for _, c := range s.Checks {
		switch c.Name {
		case checkOpen:
		case checkMail:
			worst = max(worst, min(c.Level, report.Warn))
		default:
			worst = max(worst, c.Level)
		}
	}
	switch worst {
	case report.Bad:
		s.Group = siteBad
	case report.Warn:
		s.Group = siteWarn
	}
}

func ofCheck(s *site) *opened {
	i := slices.IndexFunc(s.Checks, func(c check) bool { return c.Name == checkOpen })
	if i < 0 || s.At == 0 || s.Checks[i].Level == report.Skip {
		return nil
	}
	c := s.Checks[i]
	at := cmp.Or(c.At, s.At)
	if c.By != "" {
		return &opened{Level: c.Level, Text: "П" + strings.TrimPrefix(c.Why, "п"), Brief: c.Text, At: at, From: history.Check, asked: at}
	}
	return &opened{Level: c.Level, Text: c.Text, At: at, From: history.Check, asked: at}
}

// readConfig: конфиг заново - список могли поправить. Не прочитался - прежний список остается на экране, но проверять
// по нему нельзя.
func (a *desk) readConfig() (*config.Config, error) {
	cfg, err := config.Load()
	why := ""
	if err != nil {
		why = "Список сайтов не прочитан: " + err.Error()
	}
	a.mu.Lock()
	known := a.view.SitesError == why
	a.mu.Unlock()
	if !known {
		a.change(func(v *view) { v.SitesError = why })
	}
	return cfg, err
}

// listSites: сайты из конфига с последней проверкой, в сеть не ходит.
func (a *desk) listSites() ([]string, error) {
	a.sitesMu.Lock()
	defer a.sitesMu.Unlock()
	cfg, err := a.readConfig()
	if err != nil {
		return nil, err
	}
	hosts := sites.Hosts(cfg)
	list := make([]site, 0, len(hosts))
	for _, h := range hosts {
		list = append(list, a.savedSite(h))
	}
	slices.SortFunc(list, func(x, y site) int { return strings.Compare(x.Name, y.Name) })
	news, odd := sites.DomainAttention(cfg), sites.OddOnes(cfg)
	logs := history.Stamp().UnixMilli()
	a.change(func(v *view) {
		for i := range list {
			if j := siteAt(v, list[i].Name); j >= 0 {
				list[i].Busy, list[i].turn = v.Sites[j].Busy, v.Sites[j].turn
			}
		}
		a.dropGone(hosts)
		v.Sites, v.SitesKnown, v.SitesLog, v.SitesOdd, v.domainNews = list, true, logs, odd, news
	})
	a.once.tell()
	return hosts, nil
}

// savedSite: все, что о сайте уже известно.
func (a *desk) savedSite(host string) site {
	r, at, _ := sites.Last(host)
	r.Name = host
	s := siteOf(r, at)
	s.Steps = a.stepsOf(host)
	a.mu.Lock()
	s.Follow, s.watched = a.followOf(host), a.watched[host]
	a.mu.Unlock()
	judgeSite(&s)
	return s
}

// showSite обновляет одну строку. turn - чья это проверка: ответ прежней не снимает отметку с новой.
func (a *desk) showSite(host string, turn int) {
	a.sitesMu.Lock()
	defer a.sitesMu.Unlock()
	fresh, logs := a.savedSite(host), history.Stamp().UnixMilli()
	a.change(func(v *view) {
		i := siteAt(v, host)
		if i < 0 {
			return
		}
		fresh.Busy, fresh.turn = v.Sites[i].Busy && v.Sites[i].turn != turn, v.Sites[i].turn
		v.Sites[i], v.SitesLog = fresh, logs
	})
	if _, card := a.once.see(); card != nil && card.Host == host {
		a.once.tell()
	}
}

// watchSites: список, проверки и журнал меняет и tim в терминале. Перечитываются, только когда файлы другие.
func (a *desk) watchSites() {
	stamp := sites.Stamp()
	if stamp == a.sitesStamp {
		return
	}
	a.sitesStamp = stamp
	_, _ = a.listSites()
}

func siteAt(v *view, host string) int {
	return slices.IndexFunc(v.Sites, func(s site) bool { return s.Name == host })
}

func (a *desk) isSite(name string) bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	return siteAt(&a.view, name) >= 0
}

// loadSites проверяет все сайты или один названный. Без прочитанного списка не проверяет ничего.
func (a *desk) loadSites(only string) {
	since := time.Now()
	hosts, err := a.listSites()
	if err != nil {
		a.say("Проверка не начата. Список сайтов не прочитан: " + err.Error())
		return
	}
	if only != "" {
		hosts = slices.DeleteFunc(hosts, func(h string) bool { return h != only })
	}
	turns := map[string]int{}
	a.change(func(v *view) {
		// Сайт, который уже проверяется, второй раз не спрашивается.
		hosts = slices.DeleteFunc(hosts, func(h string) bool {
			i := siteAt(v, h)
			if i < 0 || v.Sites[i].Busy {
				return true
			}
			a.turns++
			v.Sites[i].Busy, v.Sites[i].turn, turns[h] = true, a.turns, a.turns
			return false
		})
	})
	sites.Each(hosts, since, history.App, func(host string, err error) {
		a.showSite(host, turns[host])
		a.unsaved(err)
	})
}

// siteAPI: журнал одного сайта. Большой, поэтому берется, только когда карточка открыта.
func (a *desk) siteAPI(mux *http.ServeMux) {
	mux.HandleFunc("POST /api/sites", a.siteEdit)
	mux.HandleFunc("POST /api/daily", a.dailyEdit)
	mux.HandleFunc("GET /api/site/log", func(w http.ResponseWriter, r *http.Request) {
		var out struct {
			List  []history.Event `json:"list"`
			Error string          `json:"error,omitempty"`
		}
		name := r.URL.Query().Get("name")
		if a.isSite(name) {
			var err error
			if out.List, err = history.List(name); err != nil {
				out.Error = err.Error()
			}
		}
		answer(w, out)
	})
}

func (a *desk) unsaved(err error) {
	if err != nil {
		a.say("Ответ получен, но в историю не записан: " + err.Error())
	}
}
