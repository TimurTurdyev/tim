package sites

import (
	"slices"
	"strings"

	"github.com/TimurTurdyev/tim/internal/app"
	"github.com/TimurTurdyev/tim/internal/level"
	"github.com/TimurTurdyev/tim/internal/oneoff"
	"github.com/TimurTurdyev/tim/internal/runner"
	"github.com/TimurTurdyev/tim/internal/tui"
	"github.com/TimurTurdyev/tim/internal/ui"
)

const (
	reportTab  = 7 // после обзора и шести разделов
	schemeFrom = 60
)

// cardView: что известно об имени в эту минуту. own - сайт из списка, look - разовая проверка: идущая или последняя.
type cardView struct {
	host  string
	saved *oneoff.Saved
	look  *oneoff.Look
	own   *siteState
	bad   error // список не прочитан
	star  bool
}

// CardScreen: карточка имени, открытая не из раздела. В сеть не ходит, проверяют ее клавиши.
func CardScreen(env *app.Env, host string) tui.Screen {
	return (&siteDesk{env: env, cfg: env.Cfg, solo: true}).cardScreen(host, 0)
}

// AskScreen: имя вписали в другом месте, осталось посмотреть на цель и согласиться.
func AskScreen(env *app.Env, name string) tui.Screen {
	return (&siteDesk{env: env, cfg: env.Cfg}).askScreen(name, "")
}

func (d *siteDesk) cardScreen(host string, start int) tui.Screen {
	list := []tui.Tab{d.cardPage(host, "", "Обзор")}
	for _, t := range oneoff.TabNames {
		list = append(list, d.cardPage(host, t.ID, t.Title))
	}
	return tui.NewTabs([]string{webTitle, oneoff.Show(host)}, append(list, d.cardPage(host, webReport, "Отчет")), start)
}

func (d *siteDesk) cardPage(host, id, title string) tui.Tab {
	o := tui.PageOpts{Crumbs: []string{webTitle, oneoff.Show(host)}, Command: strings.TrimSpace("tim web " + host + " " + id), Every: sitesEvery, Stamp: webStamp,
		Tab: func() string { return title }, Left: func() { shelf.Stop(host) }, Load: func(string, bool) tui.PageData {
			v := d.view(host)
			p := tui.PageData{Status: v.status(), Actions: d.cardActions(v, id)}
			p.Busy = v.saved != nil && v.saved.Busy || v.own != nil && v.own.run != nil
			switch id {
			case "":
				p.Lines = v.overview
			case webReport:
				p.Lines = v.report
			default:
				p.Lines = func(w int) []string { return v.tab(id, w) }
			}
			return p
		}}
	if d.solo {
		o.Closed = func() { live.leave(d) }
	}
	return tui.NewPage(o).(tui.Tab)
}

func (d *siteDesk) view(host string) *cardView {
	cfg, bad := d.read()
	v := &cardView{host: host, saved: shelf.Get(host), bad: bad}
	hosts := Hosts(cfg)
	if slices.Contains(hosts, host) {
		s := stateOf(host)
		v.own, v.star = &s, slices.Contains(shelf.Stars(hosts), host)
	}
	if v.saved != nil {
		v.look = v.saved.Done
		if v.saved.Live != nil {
			v.look = v.saved.Live
		}
	}
	return v
}

func (v *cardView) status() string {
	switch {
	case v.saved != nil && v.saved.Busy:
		return "проверяю"
	case v.own != nil && v.own.run != nil:
		return "мониторинг: " + v.own.doing()
	case v.look != nil:
		return "разовая проверка " + v.ended()
	case v.own != nil:
		return "мониторинг: " + v.own.seen()
	}
	return "не проверяли"
}

// cardActions: enter здесь нет - зажатый после набора имени, он не должен снова идти в сеть.
func (d *siteDesk) cardActions(v *cardView, id string) []tui.PageAction {
	host := v.host
	push := func(open func(string) tui.Screen) func() tui.Action {
		return func() tui.Action { return tui.Action{Push: open(host)} }
	}
	check := tui.PageAction{Key: "r", Label: "проверить сейчас", Do: func() tui.Action {
		if d.held("r " + host) {
			return tui.Action{}
		}
		if runner.DryRun {
			return dryCheck()
		}
		shelf.Start(host, oneoff.Ask{})
		return tui.Action{}
	}}
	done := v.saved != nil && v.saved.Done != nil
	if v.saved != nil && v.saved.Busy {
		check = tui.PageAction{Key: "t", Label: "остановить", Do: func() tui.Action { shelf.Stop(host); return tui.Action{} }}
	}
	out := []tui.PageAction{check}
	if done && id == webReport {
		out = append(out, tui.PageAction{Key: "y", Label: "скопировать", Do: func() tui.Action { return copyLetter(v.saved) }},
			tui.PageAction{Key: "p", Label: "сохранить", Do: func() tui.Action { return saveReport(v.saved) }})
	}
	if done && !v.saved.Busy && v.saved.Diff != nil {
		out = append(out, tui.PageAction{Key: "b", Label: "взять за образец", Do: func() tui.Action { shelf.Rebase(host, v.saved.Done.Ended); return tui.Action{} }})
	}
	parse := tui.PageAction{Key: "o", Label: "домен целиком", Rare: true, Do: func() tui.Action { return tui.Action{Push: d.whole(host)} }}
	browser := tui.PageAction{Key: "w", Label: "браузер", Rare: true, Do: func() tui.Action { return browse(host) }}
	if v.own == nil {
		return append(out, tui.PageAction{Key: "n", Label: "добавить", Do: func() tui.Action { return tui.Action{Push: d.addNamed(host)} }}, parse, browser)
	}
	steps := tui.PageAction{Key: "s", Label: "по шагам", Do: func() tui.Action { return d.steps(host) }}
	if walking(host) {
		steps = tui.PageAction{Key: "t", Label: "остановить", Do: func() tui.Action { shelf.Stop(host); return d.halt(host) }}
		out = slices.DeleteFunc(out, func(a tui.PageAction) bool { return a.Key == steps.Key })
	}
	return append(out, tui.PageAction{Key: "c", Label: "обновить мониторинг", Do: func() tui.Action { return d.check(host) }}, steps,
		tui.PageAction{Key: "h", Label: "история", Do: push(d.historyScreen)},
		tui.PageAction{Key: "l", Label: "следить", Do: push(d.followScreen)},
		tui.PageAction{Key: "f", Label: "избранное", Rare: true, Do: func() tui.Action { shelf.Star(host); return tui.Action{} }}, parse, browser,
		tui.PageAction{Key: "i", Label: "поправить", Rare: true, Do: push(d.editScreen)},
		tui.PageAction{Key: "x", Label: "убрать", Rare: true, Do: push(d.dropScreen)})
}

// whole: прежний разбор домена. Открытый с главного, он обновляет и то, что там видно.
func (d *siteDesk) whole(host string) tui.Screen {
	if d.solo {
		return SiteScreen(d.now(), host)
	}
	return DomainScreen(d.now(), host)
}

func (d *siteDesk) addNamed(host string) tui.Screen {
	e := &listEdit{desk: d}
	return e.screen("Добавить", tui.PageOpts{Field: "Имя сайта", Value: oneoff.Show(host), Opener: "n"})
}

func (v *cardView) overview(w int) []string {
	var out []string
	if v.bad != nil {
		out = append(wrapped(ui.Bad("\u2715 список сайтов не прочитан, на экране прежний: "+ui.ShortErr(v.bad)), w, 0), "")
	}
	if v.look != nil || v.saved != nil {
		out = append(out, v.once(w)...)
	}
	switch {
	case v.own != nil:
		if len(out) > 0 {
			out = append(out, "")
		}
		out = append(out, tui.PageHead("Мониторинг"), "")
		if v.look == nil {
			out = out[:len(out)-2]
		}
		out = append(out, v.own.page(w, nil)...)
		if v.look == nil {
			out = append(append(out, ""), wrapped(ui.Dim("Это то, что уже известно. r - разовая проверка: DNS, HTTPS, почта, SEO и скорость сейчас"), w, 0)...)
		}
	case v.saved == nil:
		out = append(out, wrapped("Этого имени нет ни в списке, ни среди разовых проверок.", w, 0)...)
		out = append(out, wrapped(ui.Dim("r - проверить https://"+v.host+"/: "+webAsks), w, 0)...)
	}
	return out
}

// once: разовая проверка - вывод, сравнение, схема, замечания.
func (v *cardView) once(w int) []string {
	l := v.look
	if l == nil {
		text := "Начинаю"
		if v.saved.Halted {
			text = "Проверка остановлена, итога нет. r - проверить"
		}
		return wrapped(text, w, 0)
	}
	var out []string
	if v.saved.Busy {
		out = append(out, wrapped(ui.Info("\u25cb Проверяю https://"+l.Host+"/"), w, 0)...)
		if v.saved.Live != nil {
			out = append(append(out, ""), scheme(l, w)...)
			return out
		}
	}
	if v.saved.Halted {
		out = append(out, wrapped(ui.Warn("\u25b2 Последняя проверка остановлена, ниже прежний итог"), w, 0)...)
	}
	out = append(out, verdictLines(l.Verdict, w)...)
	if v.own != nil {
		out = append(out, wrapped(ui.Dim("разовая проверка, "+v.ended()), w, 2)...)
		if text := v.own.differs(l); text != "" {
			out = append(out, wrapped(ui.Warn("\u25b2 "+text+": c"), w, 0)...)
		}
	}
	out = append(out, diffLines(v.saved.Diff, w)...)
	out = append(append(out, ""), scheme(l, w)...)
	if len(l.Notes) > 0 {
		out = append(out, "")
	}
	for _, n := range l.Notes {
		out = append(out, wrapped(level.Lamp(n.Level, n.Text), w, 0)...)
		if n.Fix != "" {
			out = append(out, wrapped(ui.Info(n.Fix), w, 2)...)
		}
	}
	return out
}

// ended: время разовой проверки. Прежняя рядом могла пройти в ту же минуту.
func (v *cardView) ended() string {
	if v.saved != nil && v.saved.Diff != nil {
		return oneoff.When(v.look.Ended, v.saved.Diff.Since)
	}
	return webDate(v.look.Ended)
}

func (v *cardView) tab(id string, w int) []string {
	tabs, head := []oneoff.Tab(nil), ""
	switch {
	case v.look != nil:
		tabs, head = v.look.Tabs, "Разовая проверка "+v.ended()
		if v.look.Ended.IsZero() {
			head = "Разовая проверка идет"
		}
	case v.own != nil:
		tabs, head = v.own.tabs(), "Мониторинг, разовой проверки еще не было"
	default:
		return wrapped("Еще не проверяли. r - проверить", w, 0)
	}
	out := wrapped(ui.Dim(head), w, 0)
	for _, t := range tabs {
		if t.ID == id {
			out = append(append(out, ""), tabLines(t, w)...)
		}
	}
	return out
}

func (v *cardView) report(w int) []string {
	if v.saved == nil || v.saved.Done == nil {
		return append(wrapped("Отчета еще нет: он появляется, когда разовая проверка дошла до конца.", w, 0),
			wrapped(ui.Dim("По данным мониторинга отчет не делается: они собраны в разное время."), w, 0)...)
	}
	var out []string
	if v.saved.Busy {
		out = append(out, wrapped(ui.Info("\u25cb Идет новая проверка, ниже отчет по прежней"), w, 0)...)
		out = append(out, "")
	}
	for _, line := range strings.Split(v.saved.Letter, "\n") {
		out = append(out, wrapped(line, w, 0)...)
	}
	return append(append(out, ""), wrapped(ui.Dim("Это уйдет в буфер по y. По p - страница для печати в PDF: то же, а еще сроки и замеры. Записей DNS, путей и сведений об этом компьютере нет ни там, ни там."), w, 0)...)
}

// scheme: кто обслуживает имя - сайт, почта и DNS под ним. В узком месте - строками.
func scheme(l *oneoff.Look, w int) []string {
	if w < schemeFrom {
		return partLines(l.Parts, w)
	}
	col := min(w/len(l.Parts), 32)
	middle := func(s string, width int) string {
		s = ui.Clip(s, width)
		return ui.Pad(strings.Repeat(" ", max(0, (width-ui.Width(s))/2))+s, width)
	}
	half := (col - 1) / 2
	bar := strings.Repeat("\u2500", col-1)
	out := []string{middle(ui.Strong(l.Show), col*3), ui.Dim(strings.Repeat(" ", half) + "\u250c" + bar + "\u253c" + bar + "\u2510")}
	rows := make([]string, 2)
	deep := 0
	for _, p := range l.Parts {
		rows[0] += middle(ui.Dim(partNames[p.ID]), col)
		rows[1] += middle(level.Lamp(p.Level, ui.Clip(p.Title, col-4)), col)
		deep = max(deep, len(p.Lines))
	}
	for i := range min(deep, 2) {
		line := ""
		for _, p := range l.Parts {
			text := ""
			if i < len(p.Lines) {
				if text = p.Lines[i]; ui.Width(text) > col-2 {
					text = ui.Clip(strings.Replace(text, "сертификат", "серт.", 1), col-2)
				}
			}
			line += middle(ui.Dim(text), col)
		}
		rows = append(rows, line)
	}
	return append(out, rows...)
}
