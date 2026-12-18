package sites

import (
	"errors"
	"fmt"
	"strings"
	"sync"

	"github.com/TimurTurdyev/tim/internal/runner"
	"github.com/TimurTurdyev/tim/internal/safefile"
	"github.com/TimurTurdyev/tim/internal/tui"
	"github.com/TimurTurdyev/tim/internal/ui"
)

const dryNote = "--dry-run: на диск и в систему ничего не запишется"

// listEdit: одна правка списка. was - что меняется, пусто - сайт добавляется; drop - уходит совсем.
type listEdit struct {
	desk  *siteDesk
	was   string
	label string // was так, как его показать
	odd   string // почему запись не проверяется
	drop  bool

	mu    sync.Mutex
	done  []string // что сказать, когда записано
	broke string   // почему не записалось в прошлый раз
	daily Daily
}

func (d *siteDesk) addScreen() tui.Screen {
	e := &listEdit{desk: d}
	return e.screen("Добавить", tui.PageOpts{Field: "Имя сайта", Example: "example.com", Opener: "n"})
}

func (d *siteDesk) editScreen(item string) tui.Screen {
	e := d.edit(item)
	return e.screen("Поправить", tui.PageOpts{Field: "Имя сайта", Value: e.label, Opener: "i"})
}

func (d *siteDesk) dropScreen(item string) tui.Screen {
	e := d.edit(item)
	e.drop = true
	return e.screen("Убрать", tui.PageOpts{})
}

func (d *siteDesk) edit(item string) *listEdit {
	e := &listEdit{desk: d, was: item, label: item}
	for _, o := range OddOnes(d.now().Cfg) {
		if o.Item == item {
			e.label, e.odd = o.Host, o.Why
		}
	}
	return e
}

func (e *listEdit) screen(what string, o tui.PageOpts) tui.Screen {
	o.Crumbs = []string{"Сайты", what}
	if e.was != "" {
		o.Crumbs = []string{"Сайты", e.label, what}
	}
	o.Every, o.Stamp, o.Load = sitesEvery, siteStamp, e.load
	return tui.NewPage(o)
}

func (e *listEdit) load(text string, fresh bool) tui.PageData {
	e.mu.Lock()
	defer e.mu.Unlock()
	if len(e.done) > 0 {
		return tui.PageData{Done: true, Status: "готово", Lines: paragraphs(e.done)}
	}
	if fresh {
		e.daily = DailyState()
	}
	host := strings.TrimSpace(text)
	if e.drop {
		host = ""
	} else if host == "" || host == e.was {
		return tui.PageData{Lines: paragraphs(e.about())}
	}
	p, err := PlanList(host, e.was)
	if err != nil {
		return tui.PageData{Lines: paragraphs(append([]string{ui.Bad("\u2715 " + upper(err.Error())), ""}, e.about()...))}
	}
	label := "добавить"
	switch {
	case e.drop:
		label = "убрать"
	case e.was != "":
		label = "поправить"
	}
	return tui.PageData{Lines: e.plan(p), Actions: []tui.PageAction{{Key: "enter", Label: label, Do: func() tui.Action { return e.confirm(p) }}}}
}

// about: что сказать, пока записывать нечего.
func (e *listEdit) about() []string {
	var out []string
	if e.odd != "" {
		out = append(out, ui.Warn("\u25b2 Сейчас эта запись не проверяется: "+e.odd), "")
	}
	if e.was != "" {
		return append(out, ui.Dim("Впиши новое имя. Проверяется главная страница по https."))
	}
	return append(out, ui.Dim("Проверяется главная страница по https."), e.whenAsked())
}

func (e *listEdit) plan(p ListPlan) func(int) []string {
	broke := e.broke
	return func(w int) []string {
		var out []string
		add := func(text string) { out = append(out, tui.PageText(text, w, 0)...) }
		if broke != "" {
			add(ui.Bad("\u2715 " + broke))
		}
		if e.drop {
			add("Сам сайт не меняется, tim просто перестает его проверять. Прошлая история останется на диске.")
		} else {
			add("В список попадет " + ui.Strong(p.Host))
		}
		if e.odd != "" && !e.drop {
			add(ui.Warn("\u25b2 Сейчас запись не проверяется: " + e.odd))
			add("В списке останется одно имя, без остального адреса. Проверяться будет https://" + p.Host + "/")
		}
		out = append(out, "")
		add("В " + p.File + " поменяется только это:")
		for _, l := range p.Diff {
			paint := ui.OK
			if l.Sign == "-" {
				paint = ui.Bad
			}
			for i, part := range ui.Wrap(l.Text, max(10, w-9)) {
				head := fmt.Sprintf("%s %4d  ", l.Sign, l.Line)
				if i > 0 {
					head = strings.Repeat(" ", len(head))
				}
				out = append(out, paint(head+part))
			}
		}
		out = append(out, "")
		for _, n := range append(p.Notes, e.consequences()...) {
			add(n)
		}
		if p.old.Absent() {
			add(ui.Dim("Копии не будет: прежнего файла нет. В сеть tim сейчас не ходит."))
		} else {
			add(ui.Dim("Перед записью делается копия. В сеть tim сейчас не ходит."))
		}
		if runner.DryRun {
			add(ui.Warn("\u25b2 " + dryNote))
		}
		return out
	}
}

func (e *listEdit) consequences() []string {
	var out []string
	if e.was == "" {
		return []string{e.whenAsked()}
	}
	if live.of(e.was) != nil {
		out = append(out, "Идущая проверка этого сайта больше не нужна: ее ответ не запишется.")
	}
	if e.daily.On && e.daily.Other == "" {
		if e.drop && len(e.daily.Names) == 1 {
			return append(out, "Ежедневная проверка останется включенной, но проверять ей будет нечего.")
		}
		out = append(out, "Ежедневная проверка в "+e.daily.At+" возьмет новый список сама.")
	}
	return out
}

// whenAsked: когда новый сайт спросят в первый раз.
func (e *listEdit) whenAsked() string {
	switch {
	case e.daily.Error != "":
		return "Стоит ли ежедневная проверка, узнать не вышло. Если стоит, новый сайт она возьмет сама."
	case e.daily.On && e.daily.Other == "":
		return "Сейчас проверка не начнется, а ежедневная в " + e.daily.At + " возьмет новый сайт сама."
	}
	return "Проверка сама не начнется: ее запускают c и s."
}

func (e *listEdit) confirm(p ListPlan) tui.Action {
	title, ok, line := "Добавить "+p.Host+"?", "Добавить", p.Host+" появится в "+p.File
	switch {
	case e.drop:
		title, ok, line = "Убрать "+e.label+" из списка?", "Убрать", "Запись уйдет из "+p.File+", история останется"
	case e.was != "":
		title, ok, line = "Поправить запись?", "Поправить", e.label+" станет "+p.Host+" в "+p.File
	}
	lines := []string{line}
	if runner.DryRun {
		lines = append(lines, dryNote)
	}
	note := "прежний файл останется копией"
	if p.old.Absent() {
		note = "файл настроек появится впервые, копии не будет"
	}
	return tui.Action{Confirm: &tui.Dialog{Title: title, Lines: lines, Note: note, OK: ok, Danger: e.drop,
		Then: &tui.Action{Work: &tui.Work{Doing: "записываю список", Do: func() (string, error) { return e.write(p) }}}}}
}

// write записывает ровно показанную правку. Файл изменился - отказ, и страница покажет новую разницу.
func (e *listEdit) write(p ListPlan) (string, error) {
	d, err := ApplyList(p.Host, e.was, p.Code)
	e.mu.Lock()
	defer e.mu.Unlock()
	e.broke = ""
	switch {
	case errors.Is(err, safefile.ErrChanged):
		return "", errors.New("ничего не записано, файл изменился: проверь новую разницу и повтори")
	case d.Restore == "" && err != nil:
		e.broke = "Ничего не записано: " + err.Error()
		return "", errors.New("ничего не записано, причина выше")
	case runner.DryRun:
		return "--dry-run: список не менялся", nil
	}
	said := p.Host + " добавлен"
	switch {
	case e.drop:
		said = e.label + " убран из списка"
	case e.was != "":
		said = e.label + " заменен на " + p.Host
	}
	e.desk.choose(p.Host)
	e.done = []string{ui.OK("\u25cf " + upper(said)), ""}
	if err != nil {
		e.done = append(e.done, ui.Warn("\u25b2 "+upper(err.Error())), "")
	}
	note := ListRestoreNote
	if d.Backup == "" {
		note = "уберет файл настроек, который tim только что создал"
	}
	e.done = append(e.done, "Вернуть как было: "+d.Restore, ui.Dim("Команда "+note+"."), "",
		ui.Dim("Если файл открыт в редакторе, перечитай его там: иначе он вернет старое."))
	if err != nil {
		return "", errors.New("список записан, очистка не завершена")
	}
	return said, nil
}

// choose: на какой сайт встать, когда список перечитается.
func (d *siteDesk) choose(host string) {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.pick = host
}

func paragraphs(list []string) func(int) []string {
	return func(w int) []string {
		var out []string
		for _, t := range list {
			out = append(out, tui.PageText(t, w, 0)...)
		}
		return out
	}
}

// upper: ошибка движка с большой буквы; имя сайта в начале не трогается.
func upper(s string) string {
	r := []rune(s)
	if len(r) == 0 || r[0] < 'а' {
		return s
	}
	return strings.ToUpper(string(r[:1])) + string(r[1:])
}
