package sites

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"github.com/TimurTurdyev/tim/internal/paths"
	"github.com/TimurTurdyev/tim/internal/runner"
	"github.com/TimurTurdyev/tim/internal/schedule"
	"github.com/TimurTurdyev/tim/internal/tui"
	"github.com/TimurTurdyev/tim/internal/ui"
)

const usualTime = "09:30"

// dailyScreen: что с ежедневной проверкой на самом деле. Читает систему при открытии, возврате и по r.
func (d *siteDesk) dailyScreen() tui.Screen {
	broke := &failure{}
	return tui.NewPage(tui.PageOpts{Crumbs: []string{"Веб", "Расписание"}, Command: "tim site daily", Reread: true,
		Load: func(string, bool) tui.PageData {
			s := DailyState()
			p := tui.PageData{Status: dailyWord(s), Lines: broke.above(dailyLines(s))}
			if s.Error == "" && s.Conflict == "" {
				p.Actions = append(p.Actions, tui.PageAction{Key: "enter", Label: dailyVerb(s), Do: func() tui.Action {
					return tui.Action{Push: d.timeScreen(s.At)}
				}})
			}
			if s.Exists && s.Foreign == "" && s.Error == "" {
				p.Actions = append(p.Actions, tui.PageAction{Key: "x", Label: "выключить", Do: func() tui.Action { return dailyOffAction(s, broke) }})
			}
			return p
		}})
}

func dailyVerb(d Daily) string {
	switch {
	case d.Other != "":
		return "перевести сюда"
	case d.On:
		return "сменить время"
	}
	return "включить"
}

func dailyWord(d Daily) string {
	switch {
	case d.Error != "" || d.Conflict != "" || d.Other != "" || d.Exists && !d.On:
		return "\u25b2 нужно внимание"
	case d.On:
		return "каждый день в " + d.At
	}
	return "выключена"
}

// failure: чем кончилась последняя попытка. В строку состояния длинная ошибка не влезает, поэтому целиком она на
// странице.
type failure struct {
	mu   sync.Mutex
	text []string
}

// keep запоминает отказ; nil стирает прежний. Ошибка сама говорит, вернулось ли прежнее, а рядом - что стоит на деле.
func (f *failure) keep(err error) error {
	var text []string
	if err != nil {
		text = []string{ui.Bad("\u2715 Не вышло: " + err.Error()), "Ежедневная проверка сейчас: " + dailyNow(DailyState()), ""}
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	f.text = text
	if err != nil {
		return errors.New("расписание: не вышло, подробности выше")
	}
	return nil
}

func (f *failure) above(rest func(int) []string) func(int) []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	text := f.text
	return func(w int) []string { return append(paragraphs(text)(w), rest(w)...) }
}

func dailyNow(s Daily) string {
	switch {
	case s.Error != "":
		return "неизвестно, состояние не читается"
	case s.On:
		return "включена, каждый день в " + s.At
	case s.Foreign != "":
		return "под этим именем стоит чужое задание"
	case s.Exists:
		return "файл задания есть, но система его не запускает"
	}
	return "выключена"
}

func dailyLines(d Daily) func(int) []string {
	return func(w int) []string {
		var out []string
		add := func(text string) { out = append(out, tui.PageText(text, w, 0)...) }
		switch {
		case d.Error != "":
			add(ui.Bad("\u2715 " + upper(d.Error)))
		case d.Foreign != "":
			add(ui.Warn("\u25b2 Под этим именем стоит чужое задание"))
		case d.On && d.Other != "":
			add(ui.Warn("\u25b2 Включена, каждый день в " + d.At + ", но не по этому списку"))
		case d.On:
			add(ui.OK("\u25cf Включена, каждый день в " + d.At))
		case d.Stale:
			add(ui.Warn("\u25b2 Система держит не то задание, что в файле. Время и список не подтвердить: включи заново или выключи"))
		case d.Exists:
			add(ui.Warn("\u25b2 Файл задания есть, но система его не запускает: включи заново или выключи"))
		default:
			add(ui.Dim("- ") + "Выключена")
		}
		if d.Conflict != "" {
			add(upper(d.Conflict))
		}
		if d.Other != "" {
			out = append(out, "")
			add("В файле задания записан другой конфиг: " + d.Other + ". Что в нем за сайты, отсюда не видно.")
		}
		if d.On {
			if _, err := os.Stat(d.Program); err != nil {
				add(ui.Warn("\u25b2 Программы " + paths.Show(d.Program) + " на месте нет: поставь tim и включи заново"))
			}
		}
		out = append(out, "")
		fact := func(name, value string) { out = append(out, tui.PageFact(name, value, w)...) }
		fact("сайты", dailyScope(d))
		if d.Program != "" {
			fact("запускает", paths.Show(d.Program))
		}
		fact("список", d.Config)
		fact("задание", d.File)
		fact("журнал", paths.Show(d.Log))
		out = append(out, "")
		add(ui.Dim("Ответ, сертификат, почта и срок домена. Уведомление - только на этой машине и только если стало хуже. Время местное, открытый tim не нужен."))
		return out
	}
}

func dailyScope(d Daily) string {
	text := "список пуст"
	if n := len(d.Names); n > 0 {
		text = ui.Count(n, "сайт", "сайта", "сайтов") + ": " + strings.Join(d.Names[:min(n, 4)], ", ")
		if n > 4 {
			text += fmt.Sprintf(" и еще %d", n-4)
		}
	}
	if d.Odd > 0 {
		text += ". Без проверки: " + ui.Count(d.Odd, "запись", "записи", "записей") + ", поправить - в списке раздела Веб"
	}
	return text
}

// timeEdit: время, на которое ставится проверка.
type timeEdit struct {
	mu      sync.Mutex
	state   Daily
	program string
	missing error
	done    string
	broke   failure
}

func (d *siteDesk) timeScreen(at string) tui.Screen {
	if at == "" {
		at = usualTime
	}
	e := &timeEdit{}
	return tui.NewPage(tui.PageOpts{Crumbs: []string{"Веб", "Расписание", "Время"}, Command: "tim site daily",
		Field: "Время", Value: at, Example: usualTime, Every: sitesEvery, Stamp: Stamp, Load: e.load})
}

func (e *timeEdit) load(text string, fresh bool) tui.PageData {
	e.mu.Lock()
	defer e.mu.Unlock()
	if fresh {
		e.state = DailyState()
		if e.program, e.missing = InstalledProgram(); e.missing == nil {
			e.missing = steady(e.program)
		}
	}
	s, at := e.state, strings.TrimSpace(text)
	if e.done != "" {
		return tui.PageData{Done: true, Status: dailyWord(s), Lines: dailyLines(s)}
	}
	_, _, wrong := schedule.ParseDaily(at)
	if s.Error != "" || s.Conflict != "" {
		return tui.PageData{Lines: dailyLines(s)}
	}
	for _, err := range []error{wrong, e.missing} {
		if err != nil {
			return tui.PageData{Lines: paragraphs([]string{ui.Bad("\u2715 " + upper(err.Error())), "", "Ничего не поменяется, пока это не исправить."})}
		}
	}
	if s.On && s.Other == "" && s.At == at {
		return tui.PageData{Lines: paragraphs([]string{"Проверка уже стоит на " + at + ". Впиши другое время."})}
	}
	program := e.program
	return tui.PageData{Command: "tim site daily on --at " + at, Lines: e.broke.above(timePlan(s, at, program)), Actions: []tui.PageAction{{Key: "enter", Label: dailyVerb(s), Do: func() tui.Action {
		lines := []string{"Каждый день в " + at + " tim проверит " + dailyScope(s)}
		if s.Other != "" {
			lines = append(lines, "Прежнее задание для "+s.Other+" будет заменено")
		}
		if runner.DryRun {
			lines = append(lines, dryNote)
		}
		return tui.Action{Confirm: &tui.Dialog{Title: "Ежедневная проверка в " + at + "?", Lines: lines, Note: "выключить можно здесь же", OK: upper(dailyVerb(s)),
			Then: &tui.Action{Work: &tui.Work{Doing: "ставлю расписание", Do: func() (string, error) { return e.set(program, at, s.Code) }}}}}
	}}}}
}

// steady: годится ли найденный tim для задания, которое переживет этот терминал. Временная сборка завтра может
// исчезнуть, а относительный PATH отсекает сам поиск программы.
func steady(program string) error {
	real, err := filepath.EvalSymlinks(program)
	if err != nil {
		return fmt.Errorf("%s не открыть: %w", paths.Show(program), err)
	}
	// В задание идет сам путь, а не то, куда ведет ссылка: временным не должно быть ни то ни другое.
	home, err := filepath.EvalSymlinks(filepath.Dir(program))
	if err != nil {
		return fmt.Errorf("%s не открыть: %w", paths.Show(program), err)
	}
	for _, dir := range []string{os.TempDir(), "/tmp", "/var/tmp"} {
		if dir, err = filepath.EvalSymlinks(dir); err != nil {
			continue
		}
		for _, at := range []string{filepath.Join(home, filepath.Base(program)), real} {
			if in, err := filepath.Rel(dir, at); err == nil && filepath.IsLocal(in) {
				return fmt.Errorf("первым в PATH стоит временный tim: %s. Когда его уберут, проверка перестанет работать. Поставь tim и открой экран заново", paths.Show(at))
			}
		}
	}
	return nil
}

func timePlan(s Daily, at, program string) func(int) []string {
	return func(w int) []string {
		var out []string
		now := "выключена"
		if s.At != "" {
			now = s.At
		}
		out = append(out, tui.PageText("Сейчас "+now+", станет каждый день в "+ui.Strong(at)+" по местному времени", w, 0)...)
		if s.Other != "" {
			out = append(out, tui.PageText(ui.Warn("\u25b2 Задание живет по другому конфигу: "+s.Other+". Оно будет переведено на "+s.Config), w, 0)...)
		}
		out = append(out, "")
		for _, f := range [][2]string{{"сайты", dailyScope(s)}, {"запускает", paths.Show(program)}, {"список", s.Config}, {"задание", s.File}, {"журнал", paths.Show(s.Log)}} {
			out = append(out, tui.PageFact(f[0], f[1], w)...)
		}
		out = append(out, "")
		out = append(out, tui.PageText(ui.Dim("Проверка пойдет и без открытого tim. Если машина спит, она пройдет после пробуждения."), w, 0)...)
		if runner.DryRun {
			out = append(out, tui.PageText(ui.Warn("\u25b2 "+dryNote), w, 0)...)
		}
		return out
	}
}

func (e *timeEdit) set(program, at, code string) (string, error) {
	err := steady(program)
	if err == nil {
		err = DailyOn(program, at, code)
	}
	if err := e.broke.keep(err); err != nil {
		return "", err
	}
	if runner.DryRun {
		return "--dry-run: расписание не менялось", nil
	}
	if s := DailyState(); !s.On || s.At != at {
		return "", fmt.Errorf("задание записано, но система его не подтвердила: открой расписание и проверь")
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	e.done = at
	return "ежедневная проверка включена, каждый день в " + at, nil
}

func dailyOffAction(s Daily, broke *failure) tui.Action {
	lines := []string{"Задание уйдет из системы, файл " + s.File + " удалится", "Список сайтов, прошлые ответы и история останутся"}
	if s.Other != "" {
		lines = append(lines, "Это задание живет по другому конфигу: "+s.Other)
	}
	if runner.DryRun {
		lines = append(lines, dryNote)
	}
	return tui.Action{Confirm: &tui.Dialog{Title: "Выключить ежедневную проверку?", Lines: lines, Note: "включить снова можно здесь же", OK: "Выключить", Danger: true,
		Then: &tui.Action{Work: &tui.Work{Doing: "выключаю", Do: func() (string, error) {
			if err := broke.keep(DailyOff(s.Code)); err != nil {
				return "", err
			}
			if runner.DryRun {
				return "--dry-run: расписание не менялось", nil
			}
			return "ежедневная проверка выключена", nil
		}}}}}
}
