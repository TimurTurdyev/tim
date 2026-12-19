package servers

import (
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/TimurTurdyev/tim/internal/level"
	"github.com/TimurTurdyev/tim/internal/srvinfo"
	"github.com/TimurTurdyev/tim/internal/ui"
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
	high  string // что не так, когда уровень не в порядке
}

// Gauge: последний известный показатель и его ход за сеанс. Values идут как Beats, nil - замера не было.
type Gauge struct {
	Name, Num, Note, Unit, High string
	Level                       level.Level
	At                          time.Time
	Least                       float64 // размах шкалы не уже
	Values                      []*float64
}

// Verdict: что известно про вход по SSH. Сам сервер при этом может работать. Since - с какого времени это длится.
type Verdict struct {
	Level           level.Level
	Said, Why, More string
	Since           time.Time
}

// Verdict: одни слова для терминала и окна. После остановки о связи говорится в прошлом.
func (w *Watched) Verdict() Verdict {
	v := w.verdict()
	if !w.On && w.Count > 0 && (w.Last.Trouble == nil || w.Missed > 1 && !w.Last.Trouble.Stop) {
		v.Level, v.Said = level.Skip, map[bool]string{true: "SSH отвечал", false: "SSH не отвечал"}[w.Last.Trouble == nil]
	}
	return v
}

func (w *Watched) verdict() Verdict {
	t := w.Last.Trouble
	switch {
	case w.Run == 0:
		return Verdict{Level: level.Skip, Said: "наблюдение не начато"}
	case w.Count == 0 && w.On:
		return Verdict{Level: level.Skip, Said: "первого ответа еще нет"}
	case w.Count == 0:
		return Verdict{Level: level.Skip, Said: "ни одного ответа не дождались"}
	case t != nil && t.Stop:
		return Verdict{Level: level.Bad, Said: t.Text, More: upper(t.Fix) + ". Сам tim больше не пробует"}
	case t != nil && t.In:
		return Verdict{Level: level.Warn, Said: t.Text, More: upper(t.Fix)}
	case w.Missed > 1:
		return Verdict{Level: level.Bad, Said: "SSH не отвечает", Since: w.Lost, Why: t.Text, More: "Сам сервер при этом может работать: дело бывает в сети или в порту SSH"}
	case t != nil:
		return Verdict{Level: level.Warn, Said: "SSH не ответил", Why: t.Text, More: "Пока один раз, следующий заход покажет"}
	case w.Back:
		return Verdict{Level: level.OK, Said: "SSH снова отвечает", More: "Связи не было " + ui.Duration(w.Gap) + ", с " + w.Lost.Format(clock)}
	case w.Gap > 0:
		return Verdict{Level: level.OK, Said: "SSH отвечает", More: "Последний перерыв связи: " + ui.Duration(w.Gap) + ", с " + w.Lost.Format(clock)}
	}
	return Verdict{Level: level.OK, Said: "SSH отвечает"}
}

// Head: что за показатели на экране; fresh - они из последнего ответа идущего наблюдения.
func (w *Watched) Head() (head string, fresh bool) {
	fresh = w.On && w.Last.Trouble == nil
	switch {
	case w.Load.At.IsZero() && w.Mem.At.IsZero() && w.Disk.At.IsZero():
		return "Показатели", false
	case w.Last.Trouble != nil:
		return "Прежние данные, не сейчас", false
	case !w.Last.Pulse.Whole():
		return "Получена часть показателей", fresh
	case !fresh:
		return "Последние данные", false
	}
	return "Последний ответ", true
}

// Cut: почему наблюдение остановилось само, если этого еще не сказал Verdict.
func (w *Watched) Cut() string {
	if w.On || (w.Last.Trouble != nil && w.Last.Trouble.Stop) {
		return ""
	}
	return w.Why
}

func (w *Watched) until() time.Time {
	if w.On {
		return wall()
	}
	return w.Ended
}

func upper(s string) string {
	r := []rune(s)
	if len(r) == 0 {
		return ""
	}
	return strings.ToUpper(string(r[0])) + string(r[1:])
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
			}, 0.5, "", "больше, чем ядер"},
		{"память", func(w *Watched) Beat { return w.Mem }, srvinfo.Pulse.HasMem, srvinfo.Pulse.MemLevel,
			func(p srvinfo.Pulse) float64 { return float64(p.MemUsed) * 100 / float64(max(p.MemTotal, 1)) },
			func(p srvinfo.Pulse) string { return percent(p.MemPct()) },
			func(p srvinfo.Pulse) string { return ui.Bytes(p.MemUsed) + " из " + ui.Bytes(p.MemTotal) }, 4, " п.п.", "свободно меньше 10%"},
		{"диск /", func(w *Watched) Beat { return w.Disk }, srvinfo.Pulse.HasDisk, srvinfo.Pulse.DiskLevel,
			func(p srvinfo.Pulse) float64 { return float64(p.DiskPct) },
			func(p srvinfo.Pulse) string { return percent(p.DiskPct) },
			func(p srvinfo.Pulse) string { return ui.Bytes(p.DiskUsed) + " из " + ui.Bytes(p.DiskSize) }, 4, " п.п.", "места осталось мало"},
	}
}

// Gauges: нагрузка, память и диск. Чего сервер ни разу не сообщил, у того нет At.
func (w *Watched) Gauges() []Gauge {
	var out []Gauge
	for _, m := range metrics() {
		g := Gauge{Name: m.name, Unit: m.unit, Least: m.least, Level: level.Skip}
		if b := m.beat(w); !b.At.IsZero() {
			g.At, g.Level, g.Num, g.Note = b.At, m.level(b.Pulse), m.short(b.Pulse), m.long(b.Pulse)
			if g.Level != level.OK {
				g.High = m.high
			}
		}
		for _, b := range w.Beats {
			var v *float64
			if b.Trouble == nil && m.has(b.Pulse) {
				v = new(m.value(b.Pulse))
			}
			g.Values = append(g.Values, v)
		}
		out = append(out, g)
	}
	return out
}
