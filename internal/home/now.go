package home

import (
	"fmt"
	"os"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/TimurTurdyev/tim/internal/app"
	"github.com/TimurTurdyev/tim/internal/config"
	"github.com/TimurTurdyev/tim/internal/health"
	"github.com/TimurTurdyev/tim/internal/level"
	"github.com/TimurTurdyev/tim/internal/machine"
	"github.com/TimurTurdyev/tim/internal/motd"
	"github.com/TimurTurdyev/tim/internal/paths"
	"github.com/TimurTurdyev/tim/internal/servers"
	"github.com/TimurTurdyev/tim/internal/sites"
	"github.com/TimurTurdyev/tim/internal/tui"
	"github.com/TimurTurdyev/tim/internal/ui"
)

// groupFrom: одна и та же беда у стольких объектов складывается в строку с раскрытием.
const groupFrom = 3

// Буквы разделов, у которых бывают беды.
const (
	secServers = "s"
	secSites   = "w"
	secNet     = "n"
	secMachine = "m"
	secDisk    = "d"
)

// sectionKeys: разделы, у которых есть своя страница бед или состояния.
var sectionKeys = []string{secServers, secSites, secNet, secMachine, secDisk}

// causes: заголовок группы по разделу и имени проверки. Он верен для любой находки с этим именем:
// под одним "порт" бывают и база, и оболочка, а что именно - видно в строке объекта.
var causes = map[string]string{
	"s порт": "открытые порты", "s юнит": "упавшие службы", "s перезагрузка": "нужна перезагрузка",
	"s перезапуск": "перезапустить службы", "s обновления": "ждут обновления", "s защита": "защита от перебора",
	"s sshd": "настройки sshd", "s ssh": "замечания к ssh", "s диск": "место на диске", "s сертификат": "сертификат сервера",
	"s новое": "новое на сервере", "w сайт": "ответ сайта", "w почта": "замечания к почте", "w домен": "срок домена",
	"w новое": "новое у домена", "w почта bad": "почта настроена плохо",
}

// trouble: проблема раздела с переходом. now - сломано сейчас, даже если уровень только warn.
type trouble struct {
	health.Issue
	section string
	kind    string
	enter   string // подпись клавиши
	goes    string // то же полнее
	now     bool
	open    func() tui.Action
	about   health.Object // сайт или сервер целиком
}

func (t trouble) urgent() bool { return t.now || t.Check.Level == level.Bad }

func (t trouble) cause() string {
	key := t.section + " " + t.Check.Name
	if c, ok := causes[key+" bad"]; ok && t.Check.Level == level.Bad {
		return c
	}
	if c, ok := causes[key]; ok {
		return c
	}
	return t.Check.Name
}

// words: беда коротко - "сайт: нет ответа", "sshd: root по паролю".
func (t trouble) words() string {
	if t.Check.Name == "" || t.News {
		return t.Check.Text
	}
	return t.Check.Name + ": " + t.Check.Text
}

func (t trouble) id() string { return t.section + " " + t.Object }

func (t trouble) detail() tui.HomeDetail {
	d := tui.HomeDetail{Level: t.Check.Level, Name: t.Check.Name, Short: t.words(), Text: t.Check.Detail, Fix: t.Check.Fix}
	if d.Text == "" {
		d.Text = t.Check.Text
	}
	if !t.Check.At.IsZero() {
		age := " (" + ui.Ago(t.Check.At) + ")"
		d.Short, d.Text = d.Short+age, strings.TrimSuffix(d.Text, ".")+age
	}
	return d
}

// details: свои беды строки, за ними остальные беды объекта; повтор одной беды не нужен.
func details(own, all []trouble) (out []tui.HomeDetail, first int) {
	add := func(list []trouble) {
		for _, t := range list {
			if d := t.detail(); !slices.Contains(out, d) {
				out = append(out, d)
			}
		}
	}
	add(own)
	first = len(out)
	add(all)
	return out, first
}

// machineState: состояние машины, самая долгая часть главного.
type machineState struct {
	lines     []motd.Line
	health    health.Machine
	forgotten int
	saved     string // отметка проверок, по которым собраны страницы
}

// savedMark: меняется с любой записью проверок - файл всегда подменяется целиком, и время папки сдвигается.
func savedMark() string {
	var out strings.Builder
	out.WriteString(servers.LoginsStamp())
	for _, dir := range []string{"checks", "servers", "servers-explore", "baseline"} {
		if st, err := os.Stat(paths.State(dir)); err == nil {
			out.WriteString(dir + st.ModTime().String())
		}
	}
	if st, err := os.Stat(config.Path()); err == nil {
		fmt.Fprint(&out, "config", st.ModTime().UnixNano(), st.Size())
	}
	return out.String()
}

// fresh: окружение с конфигом, какой он сейчас: список сайтов правят и другой экран, и окно, и редактор. Общее не
// меняется, его читают в фоне. Конфиг не прочитался - действует прежний.
func (h *Home) fresh() *app.Env {
	env := *h.env
	if cfg, err := config.Load(); err == nil {
		h.cfg.Store(cfg)
	}
	if cfg := h.cfg.Load(); cfg != nil {
		env.Cfg = cfg
	}
	return &env
}

// machine: беды, состояние машины и содержимое разделов.
func (h *Home) machine() tui.HomeMachine {
	lines, m := motd.Rows(h.env.Cfg, nil)
	s := &machineState{lines, m, len(machine.Forgotten(machine.PortsFull(h.env.Cfg), machine.ForgottenAfter)), savedMark()}
	h.last.Store(s)
	return h.pages(s)
}

// reread: сохраненные проверки заново, машина - какой была; false - с прошлого раза ничего не записано.
func (h *Home) reread() (tui.HomeMachine, bool) {
	s, mark := h.last.Load(), savedMark()
	if s == nil || s.saved == mark {
		return tui.HomeMachine{}, false
	}
	next := *s
	next.saved = mark
	h.last.Store(&next)
	return h.pages(&next), true
}

func (h *Home) pages(s *machineState) tui.HomeMachine {
	lines, m := s.lines, s.health
	srv, web := servers.Known(h.env), sites.Known(h.fresh().Cfg)
	list := h.machineTroubles(m, s.forgotten)
	siteOf := func(name string) trouble {
		return trouble{section: secSites, kind: "сайт", enter: "проверить домен", goes: "открыть и проверить домен",
			open: func() tui.Action { return tui.Action{Push: sites.SiteScreen(h.fresh(), name)} }}
	}
	serverOf := func(name string) trouble {
		return trouble{section: secServers, kind: "сервер", enter: "обновить по ssh", goes: "открыть и обновить по ssh",
			open: func() tui.Action { return tui.Action{Push: servers.Screen(h.env, name)} }}
	}
	list = append(append(list, about(web, siteOf)...), about(srv, serverOf)...)
	out := tui.HomeMachine{Mood: m.Mood(time.Now()), Counts: map[string]tui.HomeCount{}, Pages: map[string][]tui.HomeRow{},
		Notes: map[string]string{
			"":         knownNote("сайты", web, true) + " \u00b7 " + knownNote("серверы", srv, true),
			secServers: knownNote("серверы", srv, false), secSites: knownNote("сайты", web, false),
		},
		Empty: map[string]string{"": nowEmpty(web, srv),
			secServers: "серверов нет: tim берет их из ~/.ssh/config", secSites: "сайтов нет: открой Сайты и нажми n, чтобы добавить первый"}}
	if err := servers.OffError(); err != nil {
		off := "серверы не опрашиваются: список отключенных не читается"
		out.Notes[""], out.Notes[secServers] = knownNote("сайты", web, true)+" \u00b7 "+off, off
		out.Empty[secServers] = err.Error()
	} else if servers.AllOff() {
		off := "серверы отключены в tim"
		out.Notes[""], out.Notes[secServers] = knownNote("сайты", web, true)+" \u00b7 "+off, off
		out.Empty[secServers] = off + ": вернуть - tim servers logins"
	}
	out.Pages[""] = nowPage(list)
	for _, key := range sectionKeys {
		own := only(list, func(t trouble) bool { return t.section == key })
		out.Pages[key], out.Counts[key] = objectRows(own, byObject(own), "sec"), countOf(own)
	}
	out.Pages[secSites] = objectPage(out.Pages[secSites], web, siteOf)
	out.Pages[secServers] = objectPage(out.Pages[secServers], srv, serverOf)
	out.Counts[""] = countOf(only(list, trouble.urgent))
	for _, l := range lines {
		if l.Brief != "" {
			out.Brief = append(out.Brief, tui.HomeBrief{Text: l.Brief, Net: l.Dest == motd.ToNet})
		}
		if l.Label != "" {
			key, row := h.machineRow(l)
			if page := out.Pages[key]; len(page) > 0 && page[len(page)-1].Value == "" {
				out.Pages[key] = append(page, tui.HomeRow{Head: true, Name: "СОСТОЯНИЕ"})
			}
			out.Pages[key] = append(out.Pages[key], row)
		}
	}
	return out
}

// machineTroubles: память, диск, обход и страж машины и забытые процессы.
func (h *Home) machineTroubles(m health.Machine, forgotten int) []trouble {
	var out []trouble
	for _, w := range m.Warnings() {
		name, text, ok := strings.Cut(w.Text, ": ")
		if !ok {
			name, text = w.Text, ""
		}
		dest, key, open := h.trouble(w, m.MemHolder)
		f := w.Finding()
		out = append(out, trouble{section: key, enter: strings.ToLower(dest), goes: goesTo(dest), now: w.Kind != health.Guard, open: open,
			Issue: health.Issue{Object: name, Check: health.Check{Level: f.Level, Text: text, Detail: strings.TrimPrefix(w.Full(), name+": ")}}})
	}
	if forgotten > 0 {
		out = append(out, trouble{section: secMachine, enter: "запущенные", goes: goesTo("Запущенные"),
			open:  func() tui.Action { return tui.Action{Push: machine.RunningScreen(h.env)} },
			Issue: health.Issue{Object: "забытые процессы", Check: health.Check{Level: level.Warn, Text: strconv.Itoa(forgotten) + " на портах"}}})
	}
	return out
}

func (h *Home) machineRow(l motd.Line) (string, tui.HomeRow) {
	key := secMachine
	switch l.Dest {
	case motd.ToDisk:
		key = secDisk
	case motd.ToNet:
		key = secNet
	}
	dest, open := h.lineDest(l.Dest)
	return key, tui.HomeRow{Key: "line " + l.Label, Name: l.Label, Value: l.Value, Enter: "открыть", Goes: goesTo(dest), Open: open}
}

// goesTo: переход коротко, чтобы влез и в узкую панель.
func goesTo(dest string) string {
	if i := strings.LastIndex(dest, "\u203a "); i >= 0 {
		dest = dest[i+len("\u203a "):]
	}
	return "открыть: " + strings.TrimSuffix(dest, " по памяти")
}

// nowPage: срочное поштучно, у многих сразу - строкой с раскрытием; остальное по причинам.
func nowPage(list []trouble) []tui.HomeRow {
	urgent, later := only(list, trouble.urgent), only(list, func(t trouble) bool { return !t.urgent() })
	slices.SortStableFunc(urgent, func(a, b trouble) int { return int(b.Check.Level) - int(a.Check.Level) })
	// Перемена важнее того, что висит давно.
	slices.SortStableFunc(later, func(a, b trouble) int {
		switch {
		case a.News == b.News:
			return 0
		case a.News:
			return -1
		}
		return 1
	})
	all := byObject(list)
	var out []tui.HomeRow
	if len(urgent) > 0 {
		out = append(out, tui.HomeRow{Head: true, Name: "ТРЕБУЕТ ВНИМАНИЯ"})
		var single []trouble
		var groups []tui.HomeRow
		for _, g := range byCause(urgent) {
			if len(objects(g)) >= groupFrom {
				groups = append(groups, groupRow(g, all, "now"))
			} else {
				single = append(single, g...)
			}
		}
		out = append(append(out, objectRows(single, all, "now")...), groups...)
	}
	if len(later) > 0 {
		out = append(out, tui.HomeRow{Head: true, Name: "МОЖНО ПОЗЖЕ"})
		for _, g := range byCause(later) {
			out = append(out, groupRow(g, all, "later"))
		}
	}
	return out
}

// byObject: все беды каждого объекта, худшие первыми.
func byObject(list []trouble) map[string][]trouble {
	out := map[string][]trouble{}
	for _, t := range worstFirst(list) {
		out[t.id()] = append(out[t.id()], t)
	}
	return out
}

func worstFirst(list []trouble) []trouble {
	list = slices.Clone(list)
	slices.SortStableFunc(list, func(a, b trouble) int { return int(b.Check.Level) - int(a.Check.Level) })
	return list
}

// objectRows: строка на объект с его бедами из list; срочные объекты и беды первыми. Остальные беды
// объекта из all видны в подробностях.
func objectRows(list []trouble, all map[string][]trouble, prefix string) []tui.HomeRow {
	own := byObject(list)
	var out []tui.HomeRow
	for _, t := range worstFirst(list) {
		mine := own[t.id()]
		if mine == nil {
			continue
		}
		delete(own, t.id())
		row := tui.HomeRow{Key: prefix + " " + t.id(), Level: t.Check.Level, Name: t.Object, Kind: t.kind, At: t.about.At,
			Facts: factsOf(t.about, all[t.id()]),
			Parts: parts(mine), Enter: t.enter, Goes: t.goes, Open: t.open}
		row.Details, row.Own = details(mine, all[t.id()])
		out = append(out, row)
	}
	return out
}

// parts: беды коротко; вторая беда той же проверки - без повтора имени: "юнит: a.service, b.service".
func parts(list []trouble) []string {
	named := map[string]bool{}
	var out []string
	for _, t := range list {
		words := t.words()
		if named[t.Check.Name] {
			words = t.Check.Text
		}
		named[t.Check.Name] = true
		if !slices.Contains(out, words) {
			out = append(out, words)
		}
	}
	return out
}

// groupRow: беда у нескольких объектов; у одного - сразу он, раскрывать нечего.
func groupRow(g []trouble, all map[string][]trouble, prefix string) tui.HomeRow {
	t, names := g[0], objects(g)
	if t.Check.Name == "" {
		return objectRows(g, all, prefix)[0]
	}
	key := prefix + " " + t.section + " " + t.cause()
	kids := objectRows(g, all, key)
	if len(kids) == 1 {
		row := kids[0]
		row.Key, row.Name, row.Kind, row.Parts = key, t.cause(), row.Kind+" "+t.Object, names
		row.Note = t.Object
		return row
	}
	count := ui.Count(len(names), "сервер", "сервера", "серверов")
	switch {
	case t.section == secSites && t.News:
		count = ui.Count(len(names), "домен", "домена", "доменов")
	case t.section == secSites:
		count = ui.Count(len(names), "сайт", "сайта", "сайтов")
	}
	return tui.HomeRow{Key: key, Level: t.Check.Level, Name: t.cause(), Parts: []string{count}, Kids: kids}
}

// byCause: беды по причине в порядке появления.
func byCause(list []trouble) [][]trouble {
	index := map[string]int{}
	var out [][]trouble
	for _, t := range list {
		key := t.section + " " + t.cause()
		if t.Check.Name == "" {
			key += t.Object
		}
		i, ok := index[key]
		if !ok {
			i = len(out)
			index[key], out = i, append(out, nil)
		}
		out[i] = append(out[i], t)
	}
	return out
}

func objects(list []trouble) []string {
	var out []string
	for _, t := range list {
		if !slices.Contains(out, t.Object) {
			out = append(out, t.Object)
		}
	}
	return out
}

// countOf: сколько объектов с ошибкой и сколько только с замечаниями.
func countOf(list []trouble) tui.HomeCount {
	worst := map[string]level.Level{}
	for _, t := range list {
		id := t.section + " " + t.Object
		worst[id] = max(worst[id], t.Check.Level)
	}
	var c tui.HomeCount
	for _, l := range worst {
		if l == level.Bad {
			c.Bad++
		} else {
			c.Warn++
		}
	}
	return c
}

func only(list []trouble, keep func(trouble) bool) []trouble {
	return slices.DeleteFunc(slices.Clone(list), func(t trouble) bool { return !keep(t) })
}

// knownNote: давность проверок и сколько не проверено - без этого пустой список читался бы как "все хорошо".
func knownNote(what string, k health.Known, short bool) string {
	switch {
	case k.Total == 0:
		return what + " не заданы"
	case k.Checked == 0:
		return what + " не проверялись"
	}
	note := what + " проверены " + ui.Ago(k.Oldest)
	if from, to := ui.Short(time.Since(k.Newest)), ui.Short(time.Since(k.Oldest)); from != to {
		note = what + " проверены от " + from + " до " + to + " назад"
	}
	if n := k.Total - k.Checked; n > 0 {
		note += ", " + strconv.Itoa(n) + " без проверки"
	}
	if !short {
		note = "всего " + strconv.Itoa(k.Total) + " \u00b7 " + note
	}
	return note
}

// nowEmpty: бед не видно - потому что их нет или потому что никто не смотрел.
func nowEmpty(web, srv health.Known) string {
	if web.Checked+srv.Checked == 0 && web.Total+srv.Total > 0 {
		return "с машиной все в порядке, а сайты и серверы еще не проверялись: открой их раздел"
	}
	return "известных проблем нет"
}
