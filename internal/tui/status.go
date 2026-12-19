package tui

import (
	"fmt"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/TimurTurdyev/tim/internal/brand"
	"github.com/TimurTurdyev/tim/internal/level"
	"github.com/TimurTurdyev/tim/internal/ui"
)

// Строка состояния - последняя строка тела на всех экранах. Одна грамматика: знак, "<объект>: <итог>"
// и время; у работы - "<что делаю>" и идущие секунды. Та же строка
// показывает фоновую работу, даже если экран, который её начал, уже закрыт.

const (
	moodAfter = 30 * time.Second // сколько маскот помнит исход действия
	moodShown = 6 * time.Second  // сколько показывает его на главном, потом настроение машины
)

// outcome: исход последнего действия сессии. Действие идет на своем экране, поэтому на главном исход ждет,
// пока туда вернутся: seen - когда его там увидели и на каком кадре.
var outcome struct {
	ok    bool
	at    time.Time
	seen  time.Time
	frame int
}

// JobDone: фоновая работа закончилась. Приходит экрану, который её запустил, если он ещё открыт;
// исход уже написан в строке состояния.
type JobDone struct {
	Text string
	Err  error
}

type (
	sayExpireMsg struct{ id int }
	jobDoneMsg   struct {
		id   int
		done JobDone
	}
)

// Work: работа в фоне и что писать, пока она идет. Loose - клавиши экрана при этом живут; такая работа сама следит,
// чтобы ее не запустили дважды.
type Work struct {
	Doing string
	Do    func() (string, error)
	Loose bool
}

// sayState: строка состояния - исход действия, предупреждение, ошибка или подсказка.
type sayState struct {
	text  string
	lvl   level.Level
	plain bool // серая подсказка без знака
	id    int
}

// job: фоновая работа, которую видно в строке состояния, пока она идёт.
type job struct {
	id, owner int
	text      string
	start     time.Time
	loose     bool
}

// markOutcome запоминает исход действия для настроения маскота.
func markOutcome(ok bool) {
	outcome.ok, outcome.at, outcome.seen = ok, time.Now(), time.Time{}
}

// seeOutcome: главный на экране, исход с этого кадра считается увиденным.
func seeOutcome(frame int) {
	if outcome.seen.IsZero() && time.Since(outcome.at) < moodAfter {
		outcome.seen, outcome.frame = time.Now(), frame
	}
}

// outcomePerk: на увиденный исход уши дрогнут дважды.
func outcomePerk(frame int) bool {
	n := frame - outcome.frame
	return !outcome.seen.IsZero() && (n == 0 || n == 2)
}

// sessionMood: настроение машины, а сразу после действия - его исход.
func sessionMood(base brand.Mood) brand.Mood {
	switch {
	case time.Since(outcome.at) >= moodAfter, !outcome.seen.IsZero() && time.Since(outcome.seen) >= moodShown:
		return base
	case outcome.ok:
		return brand.Happy
	}
	return brand.Upset
}

// Say пишет в строку состояния: успех гаснет через 5 с, предупреждение через 8 с или от клавиши, ошибка висит до
// следующей клавиши и её не съедает. Грамматика текста: "<объект>: <итог>".
func (a *App) Say(l level.Level, text string) tea.Cmd {
	switch l {
	case level.Bad:
		a.lastErr = text
		markOutcome(false)
	case level.OK:
		markOutcome(true)
	}
	a.say = sayState{text: text, lvl: l, id: a.say.id + 1}
	switch l {
	case level.Bad:
		return nil
	case level.Warn:
		return a.expire(8 * time.Second)
	}
	return a.expire(5 * time.Second)
}

// hint: серая подсказка в строке состояния на d.
func (a *App) hint(text string, d time.Duration) tea.Cmd {
	a.say = sayState{text: text, plain: true, id: a.say.id + 1}
	return a.expire(d)
}

func (a *App) expire(d time.Duration) tea.Cmd {
	id := a.say.id
	return tea.Tick(d, func(time.Time) tea.Msg { return sayExpireMsg{id} })
}

// LastError: полный текст последней ошибки этой сессии.
func (a *App) LastError() string { return a.lastErr }

// Job запускает работу в фоне. Пока она идёт, строка состояния показывает what с идущими
// секундами, клавиши экрана стоят; исход - там же, текст или ошибка. Экран получает
// JobDone, если ещё открыт; закрытый экран работу не отменяет.
func (a *App) Job(what string, fn func() (string, error)) tea.Cmd {
	return a.work(Work{Doing: what, Do: fn})
}

func (a *App) work(w Work) tea.Cmd {
	a.lastJob++
	j := job{id: a.lastJob, owner: a.top().id, text: w.Doing, start: time.Now(), loose: w.Loose}
	a.jobs = append(a.jobs, j)
	return func() tea.Msg {
		text, err := w.Do()
		return jobDoneMsg{id: j.id, done: JobDone{Text: text, Err: err}}
	}
}

// finish: работа закончилась - исход в строку состояния; owner - экран, который её запустил.
func (a *App) finish(m jobDoneMsg) (owner int, cmd tea.Cmd) {
	var took time.Duration
	for i, j := range a.jobs {
		if j.id == m.id {
			took, owner = time.Since(j.start), j.owner
			a.jobs = append(a.jobs[:i], a.jobs[i+1:]...)
			break
		}
	}
	switch {
	case m.done.Err != nil:
		return owner, a.Say(level.Bad, m.done.Err.Error())
	case m.done.Text != "" && took < 100*time.Millisecond:
		return owner, a.Say(level.OK, m.done.Text)
	case m.done.Text != "":
		return owner, a.Say(level.OK, m.done.Text+" "+symSep+" "+tookText(took))
	}
	return owner, nil
}

// tookText: сколько шла работа - "0.4 с", "4 с", "2 мин".
func tookText(d time.Duration) string {
	if d < time.Second {
		return fmt.Sprintf("%.1f с", d.Seconds())
	}
	return ui.Short(d)
}

// returned: верхний экран снова на виду или работа закрытого экрана закончилась - сохраненное могло поменяться.
func (a *App) returned() tea.Cmd {
	f := a.top()
	if s, ok := f.s.(interface{ Returned() tea.Cmd }); ok {
		return own(f.id, s.Returned())
	}
	return nil
}

// covered: поверх верхнего экрана открывают другой.
func (a *App) covered() {
	if len(a.stack) == 0 { // Replace единственного экрана
		return
	}
	if c, ok := a.cur().(interface{ Covered() }); ok {
		c.Covered()
	}
}

// closeAll: tim закрывается, а выбранная команда может еще долго работать в этом же процессе.
func (a *App) closeAll() {
	for _, f := range a.stack {
		if c, ok := f.s.(interface{ Closed() }); ok {
			c.Closed()
		}
	}
}

// busy: верхний экран ждёт свою работу - его клавиши стоят.
func (a *App) busy() bool {
	id := a.top().id
	for _, j := range a.jobs {
		if j.owner == id && !j.loose {
			return true
		}
	}
	return false
}

// statusLine: последняя строка тела. Ошибка важнее идущей работы, работа - остального.
func (a *App) statusLine(w int) string {
	text := ""
	switch {
	case a.say.text != "" && a.say.lvl == level.Bad && !a.say.plain:
		text = styleSayBad.Render(symCross + " " + a.say.text)
	case len(a.jobs) > 0:
		j := a.jobs[len(a.jobs)-1]
		line := Spinner() + " " + j.text
		if d := time.Since(j.start); d >= time.Second {
			line += " " + symSep + " " + ui.Short(d)
		}
		if n := len(a.jobs) - 1; n > 0 {
			line += " " + symSep + " ещё " + ui.Count(n, "работа", "работы", "работ")
		}
		text = styleSayWork.Render(line)
	case a.say.plain:
		text = styleDim.Render(a.say.text)
	case a.say.text != "":
		st, mark := styleSayOK, symCheck
		if a.say.lvl == level.Warn {
			st, mark = styleSayWarn, symWarn
		}
		text = st.Render(mark + " " + a.say.text)
	}
	if text == "" {
		return ""
	}
	return ui.Clip(" "+text, w)
}
