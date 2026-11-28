package home

import (
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/TimurTurdyev/tim/internal/health"
	"github.com/TimurTurdyev/tim/internal/level"
	"github.com/TimurTurdyev/tim/internal/machine"
	"github.com/TimurTurdyev/tim/internal/motd"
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

// sectionNames: как раздел назвать в колонке "где".
var sectionNames = map[string]string{secServers: "Серверы", secSites: "Сайты", secNet: "Сеть", secMachine: "Машина", secDisk: "Диск"}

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
	enter   string
	now     bool
	open    func() tui.Action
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

// detail: беда целиком, для подробности под списком.
func (t trouble) detail() string {
	if t.Check.Detail != "" {
		return t.Check.Detail
	}
	return t.words()
}

// noteOf: объект, все его беды и давность проверки.
func noteOf(list []trouble) string {
	var details []string
	for _, t := range list {
		if d := t.detail(); !slices.Contains(details, d) {
			details = append(details, d)
		}
	}
	note := list[0].Object + ": " + strings.Join(details, "; ")
	if at := list[0].At; !at.IsZero() {
		note += " \u00b7 проверено " + ui.Ago(at)
	}
	return note
}

// machine: беды, состояние машины и содержимое разделов - то, что считается дольше остального.
func (h *Home) machine() tui.HomeMachine {
	lines, m := motd.Rows(h.env.Cfg, nil)
	srv, web := servers.Known(h.env), sites.Known(h.env.Cfg)
	list := h.machineTroubles(m)
	for _, i := range web.Issues {
		list = append(list, trouble{Issue: i, section: secSites, enter: "домен",
			open: func() tui.Action { return tui.Action{Push: sites.DomainScreen(h.env, i.Object)} }})
	}
	for _, i := range srv.Issues {
		list = append(list, trouble{Issue: i, section: secServers, enter: "сервер",
			open: func() tui.Action { return tui.Action{Push: servers.Screen(h.env, i.Object)} }})
	}
	out := tui.HomeMachine{Mood: m.Mood(time.Now()), Counts: map[string]tui.HomeCount{}, Pages: map[string][]tui.HomeRow{},
		Notes: map[string]string{
			"":         knownNote("сайты", web, true) + " \u00b7 " + knownNote("серверы", srv, true),
			secServers: knownNote("серверы", srv, false), secSites: knownNote("сайты", web, false),
		}}
	out.Pages[""] = nowPage(list)
	for key := range sectionNames {
		own := only(list, func(t trouble) bool { return t.section == key })
		out.Pages[key], out.Counts[key] = objectRows(own, "sec"), countOf(own)
		for i := range out.Pages[key] {
			out.Pages[key][i].Where = ""
		}
	}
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
func (h *Home) machineTroubles(m health.Machine) []trouble {
	var out []trouble
	for _, w := range m.Warnings() {
		name, text, ok := strings.Cut(w.Text, ": ")
		if !ok {
			name, text = w.Text, ""
		}
		dest, key, open := h.trouble(w, m.MemHolder)
		f := w.Finding()
		out = append(out, trouble{section: key, enter: strings.ToLower(dest), now: w.Kind != health.Guard, open: open,
			Issue: health.Issue{Object: name, Check: health.Check{Level: f.Level, Text: text, Detail: strings.TrimPrefix(w.Full(), name+": ")}}})
	}
	if n := len(machine.Forgotten(machine.PortsFull(h.env.Cfg), machine.ForgottenAfter)); n > 0 {
		out = append(out, trouble{section: secMachine, enter: "запущенные",
			open:  func() tui.Action { return tui.Action{Push: machine.RunningScreen(h.env)} },
			Issue: health.Issue{Object: "забытые процессы", Check: health.Check{Level: level.Warn, Text: strconv.Itoa(n) + " на портах"}}})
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
	_, open := h.lineDest(l.Dest)
	return key, tui.HomeRow{Key: "line " + l.Label, Name: l.Label, Value: l.Value, Enter: "открыть", Open: open}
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
	var out []tui.HomeRow
	if len(urgent) > 0 {
		out = append(out, tui.HomeRow{Head: true, Name: "ТРЕБУЕТ ВНИМАНИЯ"})
		var single []trouble
		var groups []tui.HomeRow
		for _, g := range byCause(urgent) {
			if len(objects(g)) >= groupFrom {
				groups = append(groups, groupRow(g, "now"))
			} else {
				single = append(single, g...)
			}
		}
		out = append(append(out, objectRows(single, "now")...), groups...)
	}
	if len(later) > 0 {
		out = append(out, tui.HomeRow{Head: true, Name: "МОЖНО ПОЗЖЕ"})
		for _, g := range byCause(later) {
			out = append(out, groupRow(g, "later"))
		}
	}
	return out
}

// objectRows: строка на объект со всеми его бедами; срочные объекты и беды первыми.
func objectRows(list []trouble, prefix string) []tui.HomeRow {
	list = slices.Clone(list)
	slices.SortStableFunc(list, func(a, b trouble) int { return int(b.Check.Level) - int(a.Check.Level) })
	index := map[string]int{}
	named := map[string]bool{}
	var own [][]trouble
	var out []tui.HomeRow
	for _, t := range list {
		id := t.section + " " + t.Object
		i, ok := index[id]
		words := t.words()
		// Вторая беда той же проверки - без повтора имени: "юнит: a.service, b.service".
		if check := id + " " + t.Check.Name; named[check] {
			words = t.Check.Text
		} else {
			named[check] = true
		}
		if !ok {
			index[id] = len(out)
			out = append(out, tui.HomeRow{Key: prefix + " " + id, Level: t.Check.Level, Name: t.Object, Where: sectionNames[t.section],
				Parts: []string{words}, Enter: t.enter, Open: t.open})
			own = append(own, []trouble{t})
			continue
		}
		own[i] = append(own[i], t)
		if !slices.Contains(out[i].Parts, words) {
			out[i].Parts = append(out[i].Parts, words)
		}
	}
	for i := range out {
		out[i].Note = noteOf(own[i])
	}
	return out
}

// groupRow: беда у нескольких объектов; у одного - сразу он, раскрывать нечего.
func groupRow(g []trouble, prefix string) tui.HomeRow {
	t, names := g[0], objects(g)
	if t.Check.Name == "" {
		return objectRows(g, prefix)[0]
	}
	row := tui.HomeRow{Key: prefix + " " + t.section + " " + t.cause(), Level: t.Check.Level, Name: t.cause(), Where: sectionNames[t.section]}
	if len(names) == 1 {
		row.Parts, row.Note, row.Enter, row.Open = names, noteOf(g), t.enter, t.open
		return row
	}
	row.Parts = []string{ui.Count(len(names), "сервер", "сервера", "серверов")}
	if t.section == secSites {
		row.Parts = []string{ui.Count(len(names), "сайт", "сайта", "сайтов")}
	}
	row.Kids = objectRows(g, row.Key)
	for i := range row.Kids {
		row.Kids[i].Where = ""
	}
	row.Note = row.Name + ": " + strings.Join(names, ", ")
	return row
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
