package servers

import (
	"cmp"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/TimurTurdyev/tim/internal/level"
	"github.com/TimurTurdyev/tim/internal/runner"
	"github.com/TimurTurdyev/tim/internal/srvinfo"
	"github.com/TimurTurdyev/tim/internal/tui"
	"github.com/TimurTurdyev/tim/internal/ui"
)

const (
	clock     = "15:04:05"
	dryFollow = "--dry-run: наблюдение не началось, на сервер tim не заходил"
	leftPage  = "открыли другой экран"

	// heldGap и heldAfter: насколько часты нажатия удержанной клавиши и сколько ждать первого из них.
	heldGap   = 500 * time.Millisecond
	heldAfter = 2 * time.Second
)

// followScreen: нагрузка, память и диск одного сервера. Заходы идут, только пока эта страница на экране.
func followScreen(alias string) tui.Screen {
	f := NewFollow(alias, func() {})
	var pressed time.Time
	return tui.NewPage(tui.PageOpts{Crumbs: []string{"Серверы", alias, "Наблюдение"},
		Every: 300 * time.Millisecond, Stamp: f.stamp, Left: func() { f.Leave(leftPage) },
		Load: func(string, bool) tui.PageData {
			w := f.See()
			why, listed, entry := "", "", w.Entry
			if !w.On {
				why, listed, entry = FollowBlock(alias), Leads(alias), EntryOf(alias)
				if entry != w.Entry { // прежняя цель уже не про эту запись
					w.Login = ""
				}
			}
			p := tui.PageData{Status: "не идет", Lines: func(width int) []string { return w.page(alias, listed, why, width) }}
			stop := tui.PageAction{Key: "t", Label: "остановить", Hidden: !w.On, Do: func() tui.Action { f.Halt(""); return tui.Action{} }}
			switch {
			case w.On:
				p.Status, p.Busy = "слежу, раз в "+ui.Short(w.Every), true
			case w.Run > 0:
				p.Status = "остановлено"
			}
			if !w.On && why == "" {
				p.Actions = f.actions(w, entry, &pressed)
			}
			p.Actions = append(p.Actions, stop)
			return p
		}})
}

func (f *Follow) actions(w Watched, entry string, pressed *time.Time) []tui.PageAction {
	label := "следить"
	if w.Run > 0 {
		label = "следить снова"
	}
	out := []tui.PageAction{{Key: "enter", Label: label, Do: func() tui.Action {
		if runner.DryRun {
			return tui.Action{Work: &tui.Work{Doing: label, Loose: true, Do: func() (string, error) { return dryFollow, nil }}}
		}
		// Терминал не отличает удержание от нажатий, а после отказа оно заходило бы снова и снова.
		streak := time.Since(*pressed) < heldGap
		*pressed = time.Now()
		if refused := w.Last.Trouble != nil && w.Last.Trouble.Stop; w.Why != "" && (streak || refused && wall().Sub(w.Ended) < heldAfter) {
			return tui.Action{}
		}
		f.Start(entry, w.Login)
		return tui.Action{}
	}}}
	for i, every := range PulseEvery {
		out = append(out, tui.PageAction{Key: strconv.Itoa(i + 1), Label: "раз в " + ui.Short(every), Do: func() tui.Action {
			f.Pick(every)
			return tui.Action{}
		}})
	}
	return out
}

// stamp: пока следим, на странице идет отсчет, и она меняется каждую секунду.
func (f *Follow) stamp() string {
	w := f.See()
	out := fmt.Sprint(w.Run, w.On, w.Every, w.Count, w.Asking.IsZero(), w.Login) + LoginsStamp()
	if w.On || w.Count > 0 {
		out += time.Now().Format(clock)
	}
	return out
}

func (w *Watched) page(alias, listed, block string, width int) []string {
	var out []string
	add := func(indent int, text string) { out = append(out, tui.PageText(text, width, indent)...) }
	fact := func(label, value string) { out = append(out, tui.PageFact(label, value, width)...) }
	v := w.Verdict()
	said := v.Said
	if !v.Since.IsZero() {
		said += " " + ui.Duration(w.until().Sub(v.Since))
	}
	if v.Why != "" {
		said += ": " + v.Why
	}
	add(0, ui.Strong(alias)+"  "+level.Lamp(v.Level, said))
	if v.More != "" {
		add(2, v.More)
	}
	if why := w.Cut(); why != "" {
		add(0, ui.Warn("\u25b2 Наблюдение остановлено: "+why))
	} else if block != "" {
		add(0, ui.Warn("\u25b2 Следить нельзя: "+block))
	}
	out = append(out, "")
	if w.Count > 0 {
		out = append(out, w.gauges(width)...)
		out = append(out, "")
	}
	if w.On {
		fact("дальше", w.ahead())
	}
	if w.Count > 0 {
		fact("ответ", w.answered())
	}
	if login := cmp.Or(w.Login, listed); login != "" {
		fact("вход", ui.Plain(login))
	}
	fact("сеанс", w.span())
	out = append(out, "")
	if w.Run == 0 {
		add(0, ui.Dim("Заходит по SSH под этим именем и только читает нагрузку, память и диск /. Полную проверку не заменяет и ее данные не трогает."))
		add(0, ui.Dim("Следит, только пока открыта эта страница. Замеры живут в памяти, каждый заход остается в журнале входов сервера."))
		if runner.DryRun {
			add(0, ui.Warn("\u25b2 "+dryFollow))
		}
		return out
	}
	return append(out, w.tape(width)...)
}

// gauges: последние известные показатели. Не из последнего ответа - тусклые и со своим временем.
func (w *Watched) gauges(width int) []string {
	head, fresh := w.Head()
	if w.Load.At.IsZero() && w.Mem.At.IsZero() && w.Disk.At.IsZero() {
		return []string{tui.PageHead(head), ui.Dim("Ни одного замера еще не было")}
	}
	out := []string{tui.PageHead(head)}
	room := max(8, min(28, width-60))
	for _, m := range metrics() {
		b := m.beat(w)
		name := ui.Pad(m.name, 10)
		if b.At.IsZero() {
			out = append(out, ui.Dim(name+"сервер не сообщил"))
			continue
		}
		num, text := ui.Pad(m.short(b.Pulse), 6), ui.Pad(m.long(b.Pulse), 21)
		old := !b.At.Equal(w.Last.At)
		if old || !fresh {
			num, text = ui.Dim(num), ui.Dim(text)
		} else if l := m.level(b.Pulse); l == level.Bad {
			num = ui.Bad(num)
		} else if l == level.Warn {
			num = ui.Warn(num)
		}
		line := ui.Dim(name) + num + text + "  " + ui.Pad(w.trend(m, room), room) + "  "
		if old {
			line += ui.Dim(b.At.Format(clock) + ", " + ui.Short(max(0, wall().Sub(b.At))) + " назад")
		} else {
			line += ui.Dim(w.moved(m, room))
		}
		out = append(out, strings.TrimRight(line, " "))
	}
	return out
}

// trend: ход за последние room замеров, старые слева. Пропуск - точка, а не ноль.
func (w *Watched) trend(m metric, room int) string {
	list := w.Beats[:min(len(w.Beats), room)]
	lo, hi, seen := 0.0, 0.0, 0
	for _, b := range list {
		if v := m.value(b.Pulse); b.Trouble == nil && m.has(b.Pulse) {
			if seen == 0 {
				lo, hi = v, v
			}
			lo, hi = min(lo, v), max(hi, v)
			seen++
		}
	}
	if len(list) < 2 {
		return ""
	}
	if gap := m.least - (hi - lo); gap > 0 {
		lo = max(0, lo-gap/2)
		hi = lo + m.least
	}
	var out strings.Builder
	for i := len(list) - 1; i >= 0; i-- {
		b := list[i]
		if b.Trouble != nil || !m.has(b.Pulse) {
			out.WriteString(ui.Dim("\u00b7"))
			continue
		}
		out.WriteString(ui.Label(string(rune('\u2581' + int((m.value(b.Pulse)-lo)/(hi-lo)*7+0.5)))))
	}
	return out.String()
}

// moved: на сколько показатель ушел за тот же отрезок, что на графике.
func (w *Watched) moved(m metric, room int) string {
	var ends []float64
	for _, b := range w.Beats[:min(len(w.Beats), room)] {
		if b.Trouble == nil && m.has(b.Pulse) {
			ends = append(ends, m.value(b.Pulse))
		}
	}
	if len(ends) < 2 {
		return ""
	}
	d := ends[0] - ends[len(ends)-1]
	text := fmt.Sprintf("%+.1f", d)
	if m.unit == "" {
		text = fmt.Sprintf("%+.2f", d)
	}
	if strings.Trim(text, "+-0.") == "" {
		return "ровно"
	}
	return text + m.unit
}

func (w *Watched) ahead() string {
	switch {
	case !w.Asking.IsZero():
		return "жду ответа " + ui.Short(max(0, wall().Sub(w.Asking))) + ", не дольше " + ui.Short(srvinfo.PulseLimit)
	case w.Next.IsZero():
		return "начинаю"
	}
	return "следующий заход через " + ui.Short(max(0, w.Next.Sub(wall())+time.Second-time.Millisecond))
}

func (w *Watched) answered() string {
	total := ", заходов " + strconv.Itoa(w.Count)
	if w.Fails > 0 {
		total += ", без связи " + strconv.Itoa(w.Fails)
	}
	at := w.Last.At.Format(clock)
	if w.Last.Linked() {
		return "в " + at + ", " + ui.Ago(w.Last.At) + ", за " + tookText(w.Last.Took) + total
	}
	return "нет, спросили в " + at + total
}

func (w *Watched) span() string {
	every := "раз в " + ui.Short(w.Every)
	switch {
	case w.Run == 0:
		return every
	case w.On:
		return "идет " + ui.Duration(max(0, wall().Sub(w.Started))) + ", " + every + ", пока открыта эта страница"
	}
	return "шел " + ui.Duration(max(0, w.Ended.Sub(w.Started))) + ", до " + w.Ended.Format(clock) + ". Новый запуск: " + every
}

func (w *Watched) tape(width int) []string {
	out := []string{tui.PageHead("Замеры этого сеанса")}
	if len(w.Beats) == 0 {
		return append(out, ui.Dim("Пока пусто"))
	}
	out = append(out, ui.Dim(ui.Pad("когда", 10)+ui.Pad("нагрузка", 10)+ui.Pad("память", 8)+ui.Pad("диск /", 8)+"ответ"))
	for _, b := range w.Beats {
		line := b.At.Format(clock) + "  "
		if b.Trouble != nil {
			l := level.Bad
			if b.Trouble.In {
				l = level.Warn
			}
			out = append(out, line+level.Lamp(l, ui.Clip(b.Trouble.Text, max(10, width-14))))
			continue
		}
		for i, m := range metrics() {
			cell := ui.Dim("-")
			if m.has(b.Pulse) {
				cell = m.short(b.Pulse)
			}
			line += ui.Pad(cell, []int{10, 8, 8}[i])
		}
		out = append(out, line+tookText(b.Took))
	}
	if w.Count > len(w.Beats) {
		out = append(out, ui.Dim("Показаны последние "+strconv.Itoa(len(w.Beats))+" из "+strconv.Itoa(w.Count)))
	}
	return out
}

func tookText(d time.Duration) string {
	if d < time.Second {
		return fmt.Sprintf("%d мс", d.Milliseconds())
	}
	return fmt.Sprintf("%.1f с", d.Seconds())
}
