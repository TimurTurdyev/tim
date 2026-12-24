package sites

import (
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/TimurTurdyev/tim/internal/app"
	"github.com/TimurTurdyev/tim/internal/domaudit"
	"github.com/TimurTurdyev/tim/internal/health"
	"github.com/TimurTurdyev/tim/internal/level"
	"github.com/TimurTurdyev/tim/internal/par"
	"github.com/TimurTurdyev/tim/internal/runner"
	"github.com/TimurTurdyev/tim/internal/tui"
	"github.com/TimurTurdyev/tim/internal/ui"
)

// domainLoad: один сбор на все вкладки домена; этапы - для заметки, пока он идёт.
type domainLoad struct {
	domain  string
	opt     domaudit.Options
	keep    bool       // итог проверок сайта - в кэш главной
	mu      sync.Mutex // сам сбор: вкладки ждут один и тот же
	rep     *domaudit.Report
	checks  []health.Check
	about   domainAbout
	past    []Event
	since   time.Time
	smu     sync.Mutex // этапы и свои адреса - их читает отрисовка, пока сбор держит mu
	mine    map[string]bool
	stages  []string
	started time.Time
}

// get: отчёт, а по fresh - собрать заново; вкладки ждут один и тот же сбор.
func (l *domainLoad) get(fresh bool) (*domaudit.Report, []health.Check) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.rep != nil && !fresh {
		return l.rep, l.checks
	}
	l.smu.Lock()
	l.started, l.stages = time.Now(), nil
	l.smu.Unlock()
	note := func(s string) {
		l.smu.Lock()
		defer l.smu.Unlock()
		l.stages = append(l.stages, s)
	}
	note("сайт, сертификат, домен и почта")
	opt := l.opt
	opt.FreshCRT, opt.Notify = fresh, note
	par.All(func() {
		var row health.Row
		if l.checks, row = domainChecks(l.domain, opt.Quiet); l.keep {
			health.SaveRows([]health.Row{row})
		}
	}, func() { l.rep = collectDomain(l.domain, opt) }, func() { l.about = aboutDomain(l.domain, opt.Quiet) })
	l.past, l.since = recordPast(l.rep, l.about, time.Now())
	l.smu.Lock()
	l.mine = map[string]bool{}
	for _, a := range l.rep.Addrs {
		l.mine[a.IP] = a.Own
	}
	l.smu.Unlock()
	return l.rep, l.checks
}

// data: весь сбор вместе с историей - для сводки и страницы в браузере.
func (l *domainLoad) data(fresh bool) domainData {
	l.get(fresh)
	l.mu.Lock()
	defer l.mu.Unlock()
	return domainData{Report: l.rep, History: l.past, about: l.about, since: l.since}
}

// own: адрес - сервер домена; зовётся при каждой отрисовке, поэтому мимо замка сбора.
func (l *domainLoad) own(ip string) bool {
	l.smu.Lock()
	defer l.smu.Unlock()
	return l.mine[ip]
}

// check: порты адреса проверяются самими и остаются в отчёте.
func (l *domainLoad) check(ip string) (string, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	i := slices.IndexFunc(l.rep.Addrs, func(a domaudit.Addr) bool { return a.IP == ip })
	if i < 0 {
		return "", ui.Errorf("%s в отчёте нет", ip)
	}
	a := &l.rep.Addrs[i]
	r := domaudit.Check(a)
	switch {
	case r.Faked:
		return "", ui.Errorf("порты не проверить: за сервер отвечает кто-то на пути")
	case len(r.Services) == 0:
		return ip + ": ни один из проверенных портов не ответил", nil
	}
	return ip + ": " + strings.Join(a.Answers(), ", "), nil
}

// wait: заметка сбора - бегунок, секунды и последний этап.
func (l *domainLoad) wait(width int) []string {
	l.smu.Lock()
	stage, started := "сайт, сертификат, домен и почта", l.started
	if n := len(l.stages); n > 0 {
		stage = l.stages[n-1]
	}
	l.smu.Unlock()
	return tui.WaitNotice("Собираю всё по "+l.domain, -1, "обычно до минуты", started, stage+"; если уйти, сбор дойдёт до конца в фоне", width)
}

// DomainScreen: домен целиком вкладками - имена, сводка, адреса, записи, сертификат, почта, двойники; лампы сайта,
// сертификата, регистрации и почты над таблицей.
func DomainScreen(env *app.Env, domain string) tui.Screen {
	return domainScreen(env, domain, cardOptions(env, domain), false)
}

// SiteScreen: домен с главного; если он из списка сайтов, итог проверок виден на главном после возврата.
func SiteScreen(env *app.Env, host string) tui.Screen {
	return domainScreen(env, host, cardOptions(env, host), slices.Contains(siteHosts(env.Cfg, nil), host))
}

func cardOptions(env *app.Env, domain string) domaudit.Options {
	return domaudit.Options{Scan: ownSite(env.Cfg, domain), Direct: directIface(env.Cfg, false), Inside: insideOf(env, domain)}
}

func domainScreen(env *app.Env, domain string, opt domaudit.Options, keep bool) tui.Screen {
	load := &domainLoad{domain: domain, opt: opt, keep: keep, started: time.Now()}
	mapAction := tui.BoardAction{Key: "w", Label: "браузер", Doing: "рисую карту домена", Free: true, Run: func(*tui.BoardRow) (string, error) {
		d := load.data(false)
		path := filepath.Join(os.TempDir(), "tim-domain-"+d.Domain+".html")
		if err := domaudit.WriteMap(d.Report, path, pageExtra(d)...); err != nil {
			return "", err
		}
		return domain + ": карта открыта в браузере", runner.OpenBrowser(path)
	}}
	tableAction := tui.BoardAction{Key: "e", Label: "таблица", Doing: "сохраняю таблицу", Free: true, Run: func(*tui.BoardRow) (string, error) {
		rep, _ := load.get(false)
		path, err := filepath.Abs(tableName(domain, time.Now()))
		if err != nil {
			return "", err
		}
		return "сохранена " + filepath.Base(path) + " в " + filepath.Dir(path), domaudit.WriteXLSX(rep, path)
	}}
	command := func(*tui.BoardRow) string { return "tim domain " + domain }
	names := tui.NewBoard(tui.BoardOpts{
		Crumbs: []string{"Веб", domain}, Tab: "Имена", Search: true, Order: "проблемные сверху",
		Command: command, Wait: load.wait, Refresh: true,
		Load: load.names(),
		Actions: []tui.BoardAction{
			{Key: "enter", Label: "подробно", Do: func(row *tui.BoardRow) tui.Action { return env.Result(detailsOf(domain, row)) }},
			mapAction, tableAction, acceptAction(outsideObject(domain)),
		},
	}).(tui.Tab)
	addrs := addrsTab(domain, load, command, mapAction, tableAction, checkAction(load), acceptAction(outsideObject(domain)), tui.BoardAction{Key: "enter", Label: "подробно",
		Do: func(row *tui.BoardRow) tui.Action { return env.Result([]string{"ip", plainID(row)}) }})
	mail := mailTab(env, domain)
	return tui.NewTabs([]string{"Веб", domain}, []tui.Tab{names, shortTab(domain, load, command, mapAction, tableAction), addrs, recordsTab(domain, opt.Quiet), certTab(domain, opt.Quiet), mail, twinsTab(domain)}, 0)
}

func mailWord(l level.Level) string {
	switch l {
	case level.Bad:
		return "плохо"
	case level.Warn:
		return "неполно"
	case level.OK:
		return "в порядке"
	}
	return "-"
}

// domainView: отчёт с указателями по адресам для строк имён.
type domainView struct {
	rep   *domaudit.Report
	apex  map[string]bool // адреса апекса: по ним понятно, "тот же сервер" ли у поддомена
	addrs map[string]domaudit.Addr
}

func newDomainView(rep *domaudit.Report) domainView {
	v := domainView{rep: rep, apex: map[string]bool{}, addrs: map[string]domaudit.Addr{}}
	for _, h := range rep.Hosts {
		if h.Name == rep.Domain {
			for _, ip := range h.IPs {
				v.apex[ip] = true
			}
		}
	}
	for _, a := range rep.Addrs {
		v.addrs[a.IP] = a
	}
	return v
}

// row: имя, первый адрес, ответ сайта и заметка; в панели все адреса и что отвечает сервер.
func (v domainView) row(h domaudit.Host) tui.BoardRow {
	row := tui.BoardRow{ID: h.Name, Title: h.Name, Sub: h.Source}
	ip := "-"
	if len(h.IPs) > 0 {
		ip = h.IPs[0]
	}
	lvl, word, note := hostState(h)
	if hostGroup(h) == later {
		lvl = level.Warn // значок сходится с группой и итогом
	}
	if note == "" {
		note = v.note(h, ip)
		if h.Engine != "" {
			note = strings.TrimSuffix(h.Engine+" · "+note, " · ")
		}
	}
	row.Cells = ui.Fit(h.Name, nameCol-1) + " " + ui.Pad(level.Lamp(lvl, word), answerCol) + ui.Dim(note)
	switch {
	case h.Takeover != nil:
		row.Pane = append(row.Pane, ui.Bad("можно захватить через "+h.Takeover.Service+": CNAME "+h.Takeover.Target+", "+h.Takeover.Why),
			ui.Dim("\u2192 убрать CNAME в DNS или привязать имя в "+h.Takeover.Service))
	case h.Status == 0 && h.CNAME != "" && len(h.IPs) == 0:
		row.Pane = append(row.Pane, ui.Warn("CNAME на "+h.CNAME+", а такого имени нет: запись устарела"),
			ui.Dim("\u2192 удалить CNAME "+h.Name+" в DNS - висячую запись могут захватить"))
	case h.Internal:
		row.Pane = append(row.Pane, ui.Warn("имя ведет на внутренний адрес: снаружи за ним никого, зато видно устройство сети"),
			ui.Dim("\u2192 убрать "+h.Name+" из общего DNS и держать во внутреннем"))
	case h.Silent():
		row.Pane = append(row.Pane, ui.Warn("имя есть в DNS или логах сертификатов, а сайта нет: запись устарела?"),
			ui.Dim("\u2192 имя не нужно - удалить запись в DNS; нужно - поднять сайт или редирект"))
	case h.CertError != "":
		row.Pane = append(row.Pane, ui.Warn("браузер не пустит: сертификат "+h.CertError),
			ui.Dim("\u2192 выпустить сертификат на "+h.Name+" на сервере или в панели хостинга; имя не нужно - удалить запись в DNS"))
	}
	for _, ip := range h.IPs {
		line := ui.Pad(ip, 17) + " "
		if a, ok := v.addrs[ip]; ok && a.Internal {
			line += ui.Dim("внутренний адрес")
		} else if ok {
			about := strings.TrimSpace(ownerText(a) + " " + placeText(a))
			if a.AS.ASN != "" {
				about += " AS" + a.AS.ASN
			}
			line += ui.Dim(strings.TrimSpace(about))
			if a.PTR != "" {
				line += ui.Dim("  " + a.PTR)
			}
		}
		row.Pane = append(row.Pane, line)
	}
	var about []string
	for _, t := range []string{h.Engine, h.Server, h.Title} {
		if t != "" {
			about = append(about, t)
		}
	}
	if h.Final != "" {
		about = append(about, "-> "+h.Final)
	}
	if len(about) > 0 {
		row.Pane = append(row.Pane, ui.Dim(strings.Join(about, "  ")))
	}
	if h.CertName != "" {
		row.Pane = append(row.Pane, ui.Dim("сертификат на "+h.CertName))
	}
	return row
}

// note: чей адрес у имени - тот же сервер, что у апекса, CDN или чужой.
func (v domainView) note(h domaudit.Host, ip string) string {
	a, ok := v.addrs[ip]
	switch {
	case !ok:
		return ""
	case h.Name == v.rep.Domain:
		return strings.TrimSpace(ownerText(a) + " " + placeText(a))
	case v.apex[ip]:
		return "тот же сервер"
	case a.CDN:
		return "за CDN " + ownerText(a)
	}
	return "другой сервер: " + strings.TrimSpace(ownerText(a)+" "+placeText(a))
}

// hostState: ответ сайта - уровень и слово; у молчащих и сломанных сразу и заметка.
func hostState(h domaudit.Host) (l level.Level, word, note string) {
	switch {
	case h.Takeover != nil:
		return level.Bad, "захват", "CNAME " + h.Takeover.Target + ": " + h.Takeover.Why
	case h.Status == 0 && h.CNAME != "" && len(h.IPs) == 0:
		return level.Warn, "в никуда", "CNAME " + h.CNAME + " не резолвится"
	case h.Internal:
		return level.Warn, "внутри", "внутренний адрес " + strings.Join(h.IPs, ", ")
	case h.Unchecked:
		return level.Skip, "", "по HTTP не спрашивали: имён больше предела"
	case h.Status == 0:
		return level.Bad, "молчит", "не отвечает по HTTP"
	case h.Status >= 500:
		return level.Bad, strconv.Itoa(h.Status), "сервер отвечает ошибкой"
	case h.CertError != "":
		return level.Warn, strconv.Itoa(h.Status), "сертификат: " + h.CertError
	case h.Status >= 400:
		return level.Warn, strconv.Itoa(h.Status), ""
	}
	return level.OK, strconv.Itoa(h.Status), ""
}

// sortHosts: сам домен первым, за ним имена с проблемами - молчащие и с 5xx, потом с 4xx.
func sortHosts(rep *domaudit.Report) []domaudit.Host {
	hosts := append([]domaudit.Host(nil), rep.Hosts...)
	rank := func(h domaudit.Host) int {
		switch {
		case h.Takeover != nil:
			return 4
		case h.Name == rep.Domain:
			return 3
		case h.Silent() || h.Internal || h.Status >= 500 || h.CertError != "":
			return 2
		case h.Status >= 400:
			return 1
		}
		return 0
	}
	sort.SliceStable(hosts, func(i, j int) bool { return rank(hosts[i]) > rank(hosts[j]) })
	return hosts
}
