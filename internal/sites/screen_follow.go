package sites

import (
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/TimurTurdyev/tim/internal/level"
	"github.com/TimurTurdyev/tim/internal/runner"
	"github.com/TimurTurdyev/tim/internal/tui"
	"github.com/TimurTurdyev/tim/internal/ui"
	"github.com/TimurTurdyev/tim/internal/watch"
)

const (
	clock       = "15:04:05"
	dryFollow   = "--dry-run: наблюдение не началось, в сеть tim не ходил"
	leftForeign = "открыли другой экран"
)

// followScreen: наблюдение за одним сайтом. Запросы идут, только пока эта страница на экране.
func (d *siteDesk) followScreen(host string) tui.Screen {
	s := newSession(host, live)
	return tui.NewPage(tui.PageOpts{Crumbs: []string{"Веб", host, "Наблюдение"},
		Every: sitesEvery, Stamp: s.stamp, Left: func() { s.halt(leftForeign) },
		Load: func(string, bool) tui.PageData {
			s.check()
			n := s.see()
			var before siteState
			if n.run == 0 {
				before = stateOf(host)
			}
			p := tui.PageData{Status: "не идет", Lines: func(w int) []string { return n.page(host, &before, w) }}
			stop := tui.PageAction{Key: "t", Label: "остановить", Hidden: !n.on, Do: func() tui.Action { s.halt(""); return tui.Action{} }}
			p.Actions = []tui.PageAction{stop}
			switch {
			case n.on:
				p.Status, p.Busy = "слежу, раз в "+everyText(n.every), true
				return p
			case n.run > 0:
				p.Status = "остановлено"
			}
			if gone(host, time.Time{}) != "" {
				return p
			}
			p.Actions = append(d.followActions(s, n), stop)
			return p
		}})
}

func (d *siteDesk) followActions(s *session, n now) []tui.PageAction {
	label := "следить"
	if n.run > 0 {
		label = "следить снова"
	}
	out := []tui.PageAction{{Key: "enter", Label: label, Do: func() tui.Action {
		if runner.DryRun {
			return tui.Action{Work: &tui.Work{Doing: label, Loose: true, Do: func() (string, error) { return dryFollow, nil }}}
		}
		s.start()
		return tui.Action{}
	}}}
	for i, every := range FollowEvery {
		out = append(out, tui.PageAction{Key: strconv.Itoa(i + 1), Label: "раз в " + everyText(every), Do: func() tui.Action {
			s.pick(every)
			return tui.Action{}
		}})
	}
	return append(out, tui.PageAction{Key: "h", Label: "история", Do: func() tui.Action { return tui.Action{Push: d.historyScreen(s.host)} }})
}

// stamp: пока следим, на странице идет отсчет, и она меняется каждую секунду.
func (s *session) stamp() string {
	n := s.see()
	out := fmt.Sprint(n.run, n.on, n.every, n.last.Count, n.waiting, n.saving, n.asking.IsZero()) + Stamp()
	if n.on {
		out += time.Now().Format(clock)
	}
	return out
}

func everyText(d time.Duration) string { return ui.Short(d) }

func (n now) page(host string, before *siteState, w int) []string {
	var out []string
	add := func(indent int, text string) { out = append(out, tui.PageText(text, w, indent)...) }
	fact := func(label, value string) { out = append(out, tui.PageFact(label, value, w)...) }
	add(0, ui.Strong(host))
	out = append(out, "")
	l, said, more := n.verdict()
	add(0, level.Lamp(l, said))
	if more != "" {
		add(2, more)
	}
	if !n.on && n.why != "" {
		add(0, ui.Warn("\u25b2 Наблюдение остановлено: "+n.why))
	}
	if n.lost != "" {
		add(0, ui.Bad("\u2715 "+upper(n.lost)))
	}
	out = append(out, "")
	if n.run == 0 {
		_, was := before.headline()
		if before.open != nil {
			was += ui.Dim(", " + before.seen())
		}
		fact("раньше", was)
	}
	if n.on {
		fact("дальше", n.ahead())
	}
	if n.last.Count > 0 {
		fact("ответ", fmt.Sprintf("%s, спросили в %s, ждали %s", ui.Plain(n.last.Text), n.last.Asked.Format(clock), tookText(n.last.Took)))
		fact(n.held())
		fact("счет", ui.Count(n.last.Count, "ответ", "ответа", "ответов")+", неудач "+strconv.Itoa(n.fails))
	}
	fact("сеанс", n.span())
	out = append(out, "")
	if n.run == 0 {
		add(0, ui.Dim("Спрашивает главную страницу по https. Сбой - это две неудачи подряд: одна бывает и от моргнувшей сети. В историю идут только переходы."))
		add(0, ui.Dim("Следит, только пока открыта эта страница. Уведомлений отсюда нет."))
		if runner.DryRun {
			add(0, ui.Warn("\u25b2 "+dryNote))
		}
		return out
	}
	return append(out, n.lines(w)...)
}

// verdict: вывод, а не только последний ответ. Успеха нет, пока нет ответа.
func (n now) verdict() (l level.Level, said, more string) {
	f := n.last
	text := ui.Plain(f.Text)
	switch {
	case n.run == 0:
		return level.Skip, "Наблюдение не начато", ""
	case f.Count == 0 && n.on:
		return level.Skip, "Первого ответа еще нет", ""
	case f.Count == 0:
		return level.Skip, "Ни одного ответа не дождались", ""
	case f.Level == level.Info:
		more = "Работает ли он, по этому ответу не узнать"
		if f.State == watch.Down {
			more = "До этого был сбой с " + n.down.Format(clock) + ". Кончился ли он, отсюда не видно"
		}
		return level.Info, "Вместо сайта отвечает " + text, more
	case f.State == watch.Down:
		return level.Bad, "Сбой подтвержден: " + text, "Не отвечает как надо " + ui.Duration(n.until().Sub(n.down)) + ", с " + n.down.Format(clock)
	case f.Level == level.Bad:
		more = "Сбой это или сеть моргнула, покажет следующий ответ"
		if !n.on {
			more = "Сбой это или сеть моргнула, осталось неясно: второго ответа не было"
		}
		return level.Warn, "Одна неудача: " + text, more
	}
	l, said = level.OK, "Отвечает: "+text
	if len(n.tape) > 0 && n.tape[0].back {
		said = "Снова отвечает: " + text
	}
	if n.recovered() {
		more = "До этого сбой длился " + ui.Duration(n.lay) + ", с " + n.down.Format(clock) + " до " + n.down.Add(n.lay).Format(clock)
	}
	if f.Level == level.Warn {
		l = level.Warn
		note := "Сервер на месте, это не сбой связи"
		if strings.HasPrefix(text, "404") {
			note = "Страница не найдена. " + note
		}
		if more != "" {
			note += ". " + more
		}
		more = note
	}
	if more == "" && len(n.tape) > 1 && n.tape[1].level == level.Bad {
		more = "Неудача перед этим была одна, сбоем не считается"
	}
	return l, said, more
}

func (n now) recovered() bool { return !n.down.IsZero() && n.last.State == watch.Up }

// until: до какого времени считать длительность.
func (n now) until() time.Time {
	if n.on {
		return time.Now()
	}
	return n.ended
}

// held: сколько длится нынешнее. Одиночная неудача состояния не меняет, поэтому рядом с ней - последняя удача.
func (n now) held() (label, value string) {
	span := ui.Duration(n.until().Sub(n.last.Held)) + ", с " + n.last.Held.Format(clock)
	switch {
	case n.last.State == watch.Down && n.last.Level != level.Info:
		return "держится", "лежит " + span
	case n.last.State == watch.Up && n.last.Level > level.Info && n.last.Level != level.Bad:
		return "держится", "отвечает " + span
	case n.good.IsZero():
		return "успех", "в этом сеансе еще не было"
	}
	return "успех", "последний в " + n.good.Format(clock)
}

func (n now) ahead() string {
	switch {
	case !n.asking.IsZero():
		return "жду ответа " + ui.Short(time.Since(n.asking)) + ", не дольше " + ui.Short(followWait)
	case n.waiting:
		return "сайт уже проверяется, спрошу после"
	case n.saving:
		return "ответ есть, записываю"
	case n.next.IsZero():
		return "начинаю"
	}
	// Вверх: иначе последнюю секунду стоит "через 0 с".
	return "следующий запрос через " + ui.Short(max(0, time.Until(n.next)+time.Second-time.Millisecond))
}

func (n now) span() string {
	switch {
	case n.run == 0:
		return "раз в " + everyText(n.every)
	case n.on:
		return "идет " + ui.Duration(time.Since(n.started)) + ", раз в " + everyText(n.every) + ", пока открыта эта страница"
	}
	return "шел " + ui.Duration(n.ended.Sub(n.started)) + ", до " + n.ended.Format(clock) + ". Новый запуск: раз в " + everyText(n.every)
}

func (n now) lines(w int) []string {
	out := []string{tui.PageHead("Ответы этого сеанса")}
	if len(n.tape) == 0 {
		return append(out, ui.Dim("Пока пусто"))
	}
	room := min(w-34, 42)
	for _, a := range n.tape {
		turn := ""
		switch {
		case a.turn == watch.Down:
			turn = ui.Bad("сбой")
		case a.back:
			turn = ui.OK("восстановился")
		}
		text := level.Lamp(a.level, ui.Clip(ui.Plain(a.text), max(8, room-2)))
		out = append(out, a.at.Format(clock)+"  "+ui.Pad(text, max(10, room))+"  "+ui.Pad(tookText(a.took), 8)+turn)
	}
	if n.last.Count > len(n.tape) {
		out = append(out, ui.Dim("Показаны последние "+strconv.Itoa(len(n.tape))+" из "+strconv.Itoa(n.last.Count)))
	}
	return out
}

func tookText(d time.Duration) string {
	if d < time.Second {
		return fmt.Sprintf("%d мс", d.Milliseconds())
	}
	return fmt.Sprintf("%.1f с", d.Seconds())
}
