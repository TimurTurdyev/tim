package sites

import (
	"cmp"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/TimurTurdyev/tim/internal/app"
	"github.com/TimurTurdyev/tim/internal/history"
	"github.com/TimurTurdyev/tim/internal/level"
	"github.com/TimurTurdyev/tim/internal/oneoff"
	"github.com/TimurTurdyev/tim/internal/runner"
	"github.com/TimurTurdyev/tim/internal/tui"
	"github.com/TimurTurdyev/tim/internal/ui"
)

const (
	webTitle  = "Веб"
	webChange = 8 // сколько последних перемен показывать
	webMemory = "Живет, пока открыт tim. На диск не пишется, убранное не вернуть"
)

// shelf: разовые проверки и избранное этого запуска tim, одни на все экраны.
var shelf = &oneoff.Shelf{}

// WebScreen: раздел целиком - свои сайты, недавние разовые проверки, мониторинг и отчеты. Сам в сеть не ходит.
func WebScreen(env *app.Env) tui.Screen {
	d := &siteDesk{env: env, cfg: env.Cfg}
	return tui.NewTabs([]string{webTitle}, []tui.Tab{d.ownTab(), d.recentTab(false), d.watchTab(), d.recentTab(true)}, 0)
}

func webStamp() string { return siteStamp() + " " + shelf.Mark() }

func askLine() string {
	return ui.Info("\u203a") + " Домен или URL   " + ui.Dim("e - вписать и проверить")
}

func (d *siteDesk) askAction() tui.BoardAction {
	return tui.BoardAction{Key: "e", Label: "вписать имя", Free: true, Do: func(*tui.BoardRow) tui.Action { return tui.Action{Push: d.askScreen("", "e")} }}
}

// askScreen: имя для разовой проверки. Пока его пишут, в сеть ничего не уходит, а цель видна до запроса.
func (d *siteDesk) askScreen(value, opener string) tui.Screen {
	return tui.NewPage(tui.PageOpts{Crumbs: []string{webTitle, "Проверить"}, Command: "tim web", Field: "Домен или URL", Value: value, Example: "example.com", Opener: opener,
		Load: func(text string, _ bool) tui.PageData {
			if strings.TrimSpace(text) == "" {
				return tui.PageData{Lines: paragraphs([]string{ui.Dim("Свой сайт или сайт клиента. В список и в историю он не попадет.")})}
			}
			host, trimmed, err := OneName(text)
			if err != nil {
				return tui.PageData{Lines: paragraphs([]string{ui.Bad("\u2715 " + upper(err.Error()))})}
			}
			lines := []string{"Проверится " + ui.Strong("https://"+host+"/")}
			if trimmed {
				lines = append(lines, ui.Dim("Из ссылки взято только имя, остальное никуда не уйдет и не запомнится"))
			}
			lines = append(lines, "", ui.Dim(upper(webAsks)+". Перенаправления только называются, туда проверка не идет."))
			if shelf.Get(host) != nil {
				lines = append(lines, ui.Dim("Это имя уже проверялось: новый итог сравнится с прежним."))
			}
			return tui.PageData{Lines: paragraphs(lines), Actions: []tui.PageAction{{Key: "enter", Label: "проверить", Do: func() tui.Action {
				if runner.DryRun {
					return dryCheck()
				}
				shelf.Start(host)
				return tui.Action{Swap: d.cardScreen(host, 0)}
			}}}}
		}})
}

func dryCheck() tui.Action {
	return tui.Action{Work: &tui.Work{Doing: "проверяю", Loose: true, Do: func() (string, error) { return dryChecks, nil }}}
}

// recentTab: разовые проверки этого запуска; reports - только законченные, enter ведет сразу к отчету.
func (d *siteDesk) recentTab(reports bool) tui.Tab {
	name, start := "Недавние", 0
	empty := "Разовых проверок еще не было: e - вписать имя и проверить. " + webMemory
	enter, shown := "карточка", &onScreen{}
	if reports {
		name, start, enter = "Отчеты", reportTab, "отчет"
		empty = "Отчетов еще нет: отчет появляется после разовой проверки, e - вписать имя. " + webMemory
	}
	actions := []tui.BoardAction{
		{Key: "enter", Label: enter, Do: func(row *tui.BoardRow) tui.Action { return tui.Action{Push: d.cardScreen(row.ID, start)} }},
		{Key: "x", Label: "забыть", Do: func(row *tui.BoardRow) tui.Action { shelf.Forget(row.ID); return tui.Action{} }},
		d.askAction(),
		{Key: "d", Label: "очистить", Free: true, Do: func(*tui.BoardRow) tui.Action {
			n := len(shelf.Recent())
			if n == 0 {
				return tui.Action{}
			}
			return tui.Action{Confirm: &tui.Dialog{Title: "Забыть разовые проверки?", Lines: []string{ui.Count(n, "имя", "имени", "имен") + " вместе с итогами, сравнением и отчетами. Свои сайты и их история останутся"},
				OK: "Забыть", Then: &tui.Action{Work: &tui.Work{Doing: "очищаю", Loose: true, Do: func() (string, error) { shelf.Clear(); return "разовые проверки забыты", nil }}}}}
		}},
	}
	if reports {
		actions = slices.Insert(actions, 1, tui.BoardAction{Key: "y", Label: "скопировать", Do: func(row *tui.BoardRow) tui.Action { return copyLetter(shown.of(row.ID)) }},
			tui.BoardAction{Key: "p", Label: "сохранить", Do: func(row *tui.BoardRow) tui.Action { return saveReport(shown.of(row.ID)) }})
	}
	return tui.NewBoard(tui.BoardOpts{Crumbs: []string{webTitle}, Named: func() string { return counted(name, len(recentRows(reports))) }, Order: "новые сверху", Static: true, Quiet: true, Every: sitesEvery, Stamp: webStamp,
		Command: func(*tui.BoardRow) string { return "tim web" }, Actions: actions,
		Load: func(bool) tui.BoardData { return shown.data(empty, reports) }}).(tui.Tab)
}

// recentRows: у отчетов - только имена с законченной проверкой.
func recentRows(reports bool) []oneoff.Brief {
	return slices.DeleteFunc(shelf.Recent(), func(b oneoff.Brief) bool { return reports && b.At.IsZero() })
}

func counted(name string, n int) string {
	if n == 0 {
		return name
	}
	return name + " " + strconv.Itoa(n)
}

// onScreen: итоги, по которым собраны строки списка.
type onScreen struct {
	mu   sync.Mutex
	list map[string]*oneoff.Saved
}

func (o *onScreen) of(host string) *oneoff.Saved {
	o.mu.Lock()
	defer o.mu.Unlock()
	return o.list[host]
}

func (o *onScreen) data(empty string, reports bool) tui.BoardData {
	for {
		mark, list := shelf.Mark(), map[string]*oneoff.Saved{}
		recent := recentRows(reports)
		for _, r := range recent {
			list[r.Host] = shelf.Get(r.Host)
		}
		if shelf.Mark() == mark {
			o.mu.Lock()
			o.list = list
			o.mu.Unlock()
			return recentData(recent, empty, reports)
		}
	}
}

func recentData(recent []oneoff.Brief, empty string, reports bool) tui.BoardData {
	b := tui.BoardData{Head: []string{askLine()}, Empty: empty,
		Columns: ui.Pad("САЙТ", hostW) + ui.Pad("ИТОГ", answerW) + "КОГДА",
		Long:    ui.Pad("САЙТ", hostW) + ui.Pad("ИТОГ", 32) + "КОГДА"}
	for _, r := range recent {
		when, text := since(r.At), r.Text
		if r.Busy {
			when, b.Busy = ui.Info("проверяю"), true
			text = cmp.Or(text, "жду ответа")
		}
		c := &tui.Card{Cut: true, Title: r.Show, Sub: "разовая проверка", About: []string{level.Lamp(r.Level, text)}, Enter: "карточка с вкладками"}
		if !r.At.IsZero() {
			c.Sub += ", " + webDate(r.At)
		}
		if reports {
			c.Enter = "отчет целиком"
		}
		if !r.Since.IsZero() {
			said := "отличий нет"
			if r.Changes > 0 {
				said = ui.Count(r.Changes, "отличие", "отличия", "отличий")
			}
			c.Facts = append(c.Facts, tui.Fact{Label: "сравнение", Value: said + " от проверки " + webDate(r.Since)})
		}
		row := tui.BoardRow{ID: r.Host, Find: r.Show, Card: c}
		row.Cells = ui.Pad(ui.Clip(r.Show, hostW-1), hostW) + ui.Pad(level.Lamp(r.Level, ui.Clip(text, answerW-4)), answerW) + when
		row.Long = ui.Pad(ui.Clip(r.Show, hostW-1), hostW) + ui.Pad(level.Lamp(r.Level, ui.Clip(text, 28)), 32) + when
		b.Rows = append(b.Rows, row)
	}
	if len(b.Rows) > 0 {
		b.Status, b.Foot = "только в памяти", []string{ui.Dim(webMemory)}
	}
	return b
}

// watchTab: что стоит на постоянной проверке и что недавно поменялось. Читает систему при открытии, возврате и по r.
func (d *siteDesk) watchTab() tui.Tab {
	push := func(open func() tui.Screen) func() tui.Action {
		return func() tui.Action { return tui.Action{Push: open()} }
	}
	return tui.NewPage(tui.PageOpts{Crumbs: []string{webTitle}, Command: "tim site daily", Reread: true, Tab: func() string { return "Мониторинг" },
		Load: func(string, bool) tui.PageData {
			cfg, bad := d.read()
			s := DailyState()
			hosts, odd := readList(cfg)
			return tui.PageData{Status: "по расписанию: " + dailyWord(s), Lines: func(w int) []string { return watchLines(s, hosts, odd, bad, w) }, Actions: []tui.PageAction{
				{Key: "enter", Label: "расписание", Do: push(d.dailyScreen)},
				{Key: "c", Label: "проверить", Do: func() tui.Action { return d.check("") }},
				{Key: "n", Label: "добавить", Do: push(d.addScreen)},
			}}
		}}).(tui.Tab)
}

func watchLines(s Daily, hosts []string, odd []Odd, bad error, w int) []string {
	var out []string
	add := func(text string) { out = append(out, tui.PageText(text, w, 0)...) }
	if bad != nil {
		add(ui.Bad("\u2715 список сайтов не прочитан, на экране прежний: " + ui.ShortErr(bad)))
	}
	switch {
	case s.Error != "" || s.Conflict != "" || s.Other != "" || s.Exists && !s.On:
		add(ui.Warn("\u25b2 Ежедневная проверка: " + dailyNow(s) + ". Подробности - enter"))
	case s.On:
		add(ui.OK("\u25cf Ежедневная проверка включена, каждый день в " + s.At))
	default:
		add(ui.Dim("- ") + "Ежедневная проверка выключена. Включается отдельно, по enter")
	}
	out = append(out, "")
	fact := func(name, value string) { out = append(out, tui.PageFact(name, value, w)...) }
	fact("охват", watchScope(hosts, odd))
	fact("смотрит", "ответ главной страницы, срок сертификата, почту и срок домена")
	fact("не смотрит", "SEO, скорость и другие страницы: это видно разовой проверке")
	fact("уведомит", "на этой машине и только если стало хуже")
	out = append(out, "", tui.PageHead("Последние перемены"))
	list, err := lastChanges(hosts)
	if err != nil {
		add(ui.Bad("\u2715 " + ui.ShortErr(err)))
	}
	if len(list) == 0 && err == nil {
		add(ui.Dim("Перемен в истории нет"))
	}
	for _, c := range list {
		add(ui.Dim(webDate(c.at)+"  ") + ui.Strong(c.host) + "  " + c.text)
	}
	return out
}

func watchScope(hosts []string, odd []Odd) string {
	text := "своих сайтов нет, n - добавить"
	if len(hosts) > 0 {
		text = ui.Count(len(hosts), "сайт", "сайта", "сайтов") + " из списка"
	}
	if len(odd) > 0 {
		var names []string
		for _, o := range odd {
			names = append(names, o.Host)
		}
		text += ", " + ui.Warn("не проверяются: "+strings.Join(names, ", "))
	}
	return text
}

type siteChange struct {
	host, text string
	at         time.Time
}

// lastChanges: последние перемены из журналов всех сайтов, новые первыми.
func lastChanges(hosts []string) ([]siteChange, error) {
	var out []siteChange
	var broken []error
	for _, h := range hosts {
		list, err := history.List(h)
		if err != nil {
			broken = append(broken, err)
		}
		for _, e := range list {
			for _, c := range e.Changes {
				out = append(out, siteChange{h, c, e.Asked})
			}
		}
	}
	slices.SortStableFunc(out, func(a, b siteChange) int { return b.at.Compare(a.at) })
	return out[:min(len(out), webChange)], errors.Join(broken...)
}

// copyLetter копирует тот отчет, что на экране: новый мог прийти, пока тянулись к клавише.
func copyLetter(s *oneoff.Saved) tui.Action {
	if s == nil || s.Letter == "" {
		return tui.Action{}
	}
	return tui.Action{Work: &tui.Work{Doing: "копирую", Loose: true, Do: func() (string, error) {
		if err := runner.Copy(s.Letter); err != nil {
			return "", errors.New("отчет не скопирован: " + ui.ShortErr(err))
		}
		return "отчет скопирован", nil
	}}}
}

// saveReport: куда сохранить страницу отчета, что на экране.
func saveReport(s *oneoff.Saved) tui.Action {
	if s == nil || s.Done == nil {
		return tui.Action{}
	}
	host := s.Host
	var mu sync.Mutex
	done := ""
	return tui.Action{Push: tui.NewPage(tui.PageOpts{Crumbs: []string{webTitle, s.Show, "Сохранить отчет"}, Command: "tim web " + host + " report --out .", Opener: "p",
		Field: "Файл", Value: oneoff.FileName(host, s.Done.Ended), Load: func(text string, _ bool) tui.PageData {
			mu.Lock()
			defer mu.Unlock()
			if done != "" {
				return tui.PageData{Done: true, Status: "готово", Lines: paragraphs([]string{ui.OK("\u25cf Отчет сохранен"), done, "", ui.Dim("Открой его в браузере и напечатай в PDF. Скриптов и внешних файлов в нем нет.")})}
			}
			path, err := savePath(text, host)
			if err != nil {
				return tui.PageData{Lines: paragraphs([]string{ui.Bad("\u2715 " + upper(err.Error()))})}
			}
			return tui.PageData{Lines: paragraphs([]string{"Ляжет в " + path, "", ui.Dim("Страница для клиента: вывод, что сделать, сроки, замеры и сравнение. Существующий файл tim не заменит.")}),
				Actions: []tui.PageAction{{Key: "enter", Label: "сохранить", Do: func() tui.Action {
					return tui.Action{Work: &tui.Work{Doing: "сохраняю", Loose: true, Do: func() (string, error) {
						if runner.DryRun {
							return dryNote, nil
						}
						if err := writeNew(path, s.Page); err != nil {
							return "", err
						}
						mu.Lock()
						defer mu.Unlock()
						done = path
						return "отчет сохранен", nil
					}}}
				}}}}
		}})}
}

func savePath(text, host string) (string, error) {
	text = strings.TrimSpace(text)
	if text == "" {
		return "", errors.New("впиши имя файла или папку")
	}
	if rest, ok := strings.CutPrefix(text, "~/"); ok {
		home, err := os.UserHomeDir()
		if err != nil {
			return "", err
		}
		text = filepath.Join(home, rest)
	}
	path, err := filepath.Abs(text)
	if err != nil {
		return "", err
	}
	return freeFile(path, host)
}
