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
)

// metric: один показатель - для полосы, строки ленты и хода за сеанс.
type metric struct {
	name  string
	beat  func(w *Watched) Beat
	has   func(p srvinfo.Pulse) bool
	level func(p srvinfo.Pulse) level.Level
	value func(p srvinfo.Pulse) float64
	short func(p srvinfo.Pulse) string
	long  func(p srvinfo.Pulse) string
	least float64 // размах шкалы не уже: иначе дрожь рисуется обвалом
	unit  string
}

func percent(n int) string { return strconv.Itoa(n) + "%" }

func metrics() []metric {
	return []metric{
		{"нагрузка", func(w *Watched) Beat { return w.Load }, func(p srvinfo.Pulse) bool { return p.HasLoad }, srvinfo.Pulse.LoadLevel,
			func(p srvinfo.Pulse) float64 { return p.Load }, func(p srvinfo.Pulse) string { return fmt.Sprintf("%.2f", p.Load) },
			func(p srvinfo.Pulse) string {
				if p.Cores == 0 {
					return "за минуту"
				}
				return "за минуту, ядер " + strconv.Itoa(p.Cores)
			}, 0.5, ""},
		{"память", func(w *Watched) Beat { return w.Mem }, srvinfo.Pulse.HasMem, srvinfo.Pulse.MemLevel,
			func(p srvinfo.Pulse) float64 { return float64(p.MemUsed) * 100 / float64(max(p.MemTotal, 1)) },
			func(p srvinfo.Pulse) string { return percent(p.MemPct()) },
			func(p srvinfo.Pulse) string { return ui.Bytes(p.MemUsed) + " из " + ui.Bytes(p.MemTotal) }, 4, " п.п."},
		{"диск /", func(w *Watched) Beat { return w.Disk }, srvinfo.Pulse.HasDisk, srvinfo.Pulse.DiskLevel,
			func(p srvinfo.Pulse) float64 { return float64(p.DiskPct) },
			func(p srvinfo.Pulse) string { return percent(p.DiskPct) },
			func(p srvinfo.Pulse) string { return ui.Bytes(p.DiskUsed) + " из " + ui.Bytes(p.DiskSize) }, 4, " п.п."},
	}
}

// followScreen: нагрузка, память и диск одного сервера. Заходы идут, только пока эта страница на экране.
func followScreen(alias string) tui.Screen {
	f := NewFollow(alias, func() {})
	return tui.NewPage(tui.PageOpts{Crumbs: []string{"Серверы", alias, "Наблюдение"},
		Every: 300 * time.Millisecond, Stamp: f.stamp, Left: func() { f.Leave(leftPage) },
		Load: func(string, bool) tui.PageData {
			w := f.See()
			why, listed := "", ""
			if !w.On {
				why, listed = FollowBlock(alias), Leads(alias)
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
				p.Actions = f.actions(w)
			}
			p.Actions = append(p.Actions, stop)
			return p
		}})
}

func (f *Follow) actions(w Watched) []tui.PageAction {
	label := "следить"
	if w.Run > 0 {
		label = "следить снова"
	}
	out := []tui.PageAction{{Key: "enter", Label: label, Do: func() tui.Action {
		if runner.DryRun {
			return tui.Action{Work: &tui.Work{Doing: label, Loose: true, Do: func() (string, error) { return dryFollow, nil }}}
		}
		f.Start()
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
	l, said, more := w.verdict()
	add(0, ui.Strong(alias)+"  "+level.Lamp(l, said))
	if more != "" {
		add(2, more)
	}
	if !w.On && w.Why != "" && (w.Last.Trouble == nil || !w.Last.Trouble.Stop) {
		add(0, ui.Warn("\u25b2 Наблюдение остановлено: "+w.Why))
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

// verdict говорит только про вход по SSH: сам сервер при этом может работать.
func (w *Watched) verdict() (l level.Level, said, more string) {
	t := w.Last.Trouble
	switch {
	case w.Run == 0:
		return level.Skip, "наблюдение не начато", ""
	case w.Count == 0 && w.On:
		return level.Skip, "первого ответа еще нет", ""
	case w.Count == 0:
		return level.Skip, "ни одного ответа не дождались", ""
	case t != nil && t.Stop:
		return level.Bad, t.Text, upper(t.Fix) + ". Сам tim больше не пробует"
	case t != nil && t.In:
		return level.Warn, t.Text, upper(t.Fix)
	case w.Missed > 1:
		return level.Bad, "SSH не отвечает " + ui.Duration(w.until().Sub(w.Lost)) + ": " + t.Text, "Сам сервер при этом может работать: дело бывает в сети или в порту SSH"
	case t != nil:
		return level.Warn, "SSH не ответил: " + t.Text, "Пока один раз, следующий заход покажет"
	case w.Back:
		return level.OK, "SSH снова отвечает", "Связи не было " + ui.Duration(w.Gap) + ", с " + w.Lost.Format(clock)
	case w.Gap > 0:
		return level.OK, "SSH отвечает", "Последний перерыв связи: " + ui.Duration(w.Gap) + ", с " + w.Lost.Format(clock)
	}
	return level.OK, "SSH отвечает", ""
}

func upper(s string) string {
	r := []rune(s)
	if len(r) == 0 {
		return ""
	}
	return strings.ToUpper(string(r[0])) + string(r[1:])
}

func (w *Watched) until() time.Time {
	if w.On {
		return wall()
	}
	return w.Ended
}

// gauges: последние известные показатели. Не из последнего ответа - тусклые и со своим временем.
func (w *Watched) gauges(width int) []string {
	fresh := w.On && w.Last.Trouble == nil
	head := "Последний ответ"
	switch {
	case w.Load.At.IsZero() && w.Mem.At.IsZero() && w.Disk.At.IsZero():
		return []string{tui.PageHead("Показатели"), ui.Dim("Ни одного замера еще не было")}
	case w.Last.Trouble != nil:
		head = "Прежние данные, не сейчас"
	case !w.Last.Pulse.Whole():
		head = "Получена часть показателей"
	case !fresh:
		head = "Последние данные"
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
