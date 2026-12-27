package why

import (
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/TimurTurdyev/tim/internal/srvinfo"
	"github.com/TimurTurdyev/tim/internal/ui"
)

// brief: задания, которые кончаются за секунды. Через минуту они уже ни при чем.
var brief = []string{"certbot", "logrotate", "apt-daily", "man-db"}

var anyNumber = regexp.MustCompile(`[0-9]+`)

// appKind: класс исключения, вид ошибки PHP или код базы.
var appKind = regexp.MustCompile(`PHP (?:Fatal|Parse) error(?::\s+Uncaught [\w\\]+)?|PHP (?:Warning|Notice|Deprecated)|SQLSTATE\[\w+\]`)

func (j *judge) neighbors() {
	o := j.a.Outage
	if o == nil || o.Before.IsZero() || len(j.a.Near) > 0 {
		return
	}
	add := func(at time.Time, text string) {
		if d := o.From.Sub(at); d >= -time.Second && d <= around {
			j.a.Near = append(j.a.Near, Neighbor{At: at, Seconds: max(0, int(d.Seconds())), Text: text})
		}
	}
	said := j.a.Text
	if j.a.Proof != nil {
		said += j.a.Proof.Line
	}
	if strings.Contains(said, j.web()) {
		said += " " + j.w.WebUnit
	}
	for i, e := range j.w.Events {
		name, what := strings.TrimSuffix(e.Unit, ".service"), happens[e.Kind]
		if strings.Contains(strings.ToLower(said), name) && o.From.Sub(e.At).Abs() < 2*time.Second || j.byApt(e.At) {
			continue // уже сказано в самом ответе или следует из работы apt
		}
		if j.restart(i) || e.Kind == srvinfo.Failed && j.outOfMemory(e.At) {
			continue
		}
		if e.Kind == srvinfo.Started && slices.ContainsFunc(j.w.Events[:i], func(p srvinfo.WhyEvent) bool { return stopFor(p, e) }) {
			what = "перезапущен"
		}
		add(e.At, name+" "+what)
	}
	for _, k := range j.w.Kills {
		if !slices.Contains(j.a.Facts, k.Text) && !j.outOfMemory(k.At) {
			add(k.At, "ядро остановило процесс: "+k.Text)
		}
	}
	for _, p := range j.w.Apt {
		add(p.To, "apt "+aptWords(p.Text))
	}
	for _, x := range j.w.Jobs {
		if o.From.Sub(x.At) < time.Minute || !slices.Contains(brief, x.Name) {
			add(x.At, planned(x))
		}
	}
	for _, b := range j.w.Boxes {
		if b.State != "running" {
			add(b.Finished, "контейнер "+b.Name+" остановился")
		} else if j.serves(b) {
			add(b.Started, "контейнер "+b.Name+" запущен")
		}
	}
	slices.SortStableFunc(j.a.Near, func(a, b Neighbor) int { return a.Seconds - b.Seconds })
	j.a.Near = slices.CompactFunc(j.a.Near, func(a, b Neighbor) bool { return a.Text == b.Text && a.Seconds-b.Seconds > -2 })
	j.a.Near = j.a.Near[:min(5, len(j.a.Near))]
}

func moved(m srvinfo.WhyMove) string {
	switch m.What {
	case "link":
		return "переставили ссылку " + m.Path
	case "dir":
		return "менялась папка сайта " + m.Path
	case "in":
		return "что-то добавили или удалили в папке " + m.Path
	}
	return "выполнен " + m.What
}

func planned(x srvinfo.WhyJob) string {
	switch {
	case x.Who == "":
		return "по расписанию запущен " + x.Name + " (таймер systemd)"
	case x.Name == "":
		return "по расписанию запущено задание пользователя " + x.Who + " (cron)"
	}
	return "по расписанию запущен " + x.Name + " (cron, " + x.Who + ")"
}

// byApt: в это время apt ставил пакеты, службы перезапускает он сам.
func (j *judge) byApt(at time.Time) bool {
	return slices.ContainsFunc(j.w.Apt, func(p srvinfo.WhyApt) bool {
		return !at.Before(p.From.Add(-time.Second)) && !at.After(p.To.Add(3*time.Second))
	})
}

// outOfMemory: systemd сам записал, что службе в это время не хватило памяти.
func (j *judge) outOfMemory(at time.Time) bool {
	return slices.ContainsFunc(j.w.Events, func(e srvinfo.WhyEvent) bool {
		return e.Kind == srvinfo.OutOfMemory && e.At.Sub(at).Abs() < 2*time.Second
	})
}

// restart: событие i - остановка, за которой сразу пошел запуск.
func (j *judge) restart(i int) bool {
	return slices.ContainsFunc(j.w.Events[i+1:], func(n srvinfo.WhyEvent) bool { return stopFor(j.w.Events[i], n) })
}

func stopFor(stop, start srvinfo.WhyEvent) bool {
	return stop.Unit == start.Unit && stop.Kind == srvinfo.Stopped && start.Kind == srvinfo.Started && start.At.Sub(stop.At) < 5*time.Second
}

// serves: сайт отдает запросы в этот контейнер.
func (j *judge) serves(b srvinfo.WhyBox) bool {
	return slices.ContainsFunc(j.w.Backends, func(u srvinfo.WhyBackend) bool {
		host, port := split(u.Addr)
		return slices.Contains(b.Addrs, host) || j.here(u.Addr) && slices.Contains(b.Ports, port)
	})
}

// facts: обстоятельства, которые причиной не названы.
func (j *judge) facts() {
	a, w := j.a, j.w
	if a.Sure != Unknown || a.Outage != nil {
		j.neighbors()
	}
	if w.Shared && (j.kind == code || j.kind == hang) && a.Key != "moved" && a.Key != "no-site" {
		a.Facts = append(a.Facts, "С какого времени и у кого, не знаю: журнал запросов общий с другими сайтами")
	}
	if a.Key != "space" {
		for _, d := range w.Disks {
			if d.Full() {
				a.Facts = append(a.Facts, "Раздел "+d.Mount+" полон")
			}
		}
	}
	if w.Cores > 0 && w.Load > 2*float64(w.Cores) {
		a.Facts = append(a.Facts, fmt.Sprintf("Нагрузка %.1f при %s", w.Load, ui.Count(w.Cores, "ядре", "ядрах", "ядрах")))
	}
	if w.MemTotal > 0 && w.MemFree*20 < w.MemTotal {
		a.Facts = append(a.Facts, "Свободно меньше 5% памяти")
	}
	for _, n := range w.Notes {
		if w.Now.Sub(n.At) < around {
			a.Facts = append(a.Facts, "В журнале ядра: "+n.Text)
			break
		}
	}
	if a.Key != "moved" && a.Key != "no-site" && !j.fine() && (j.kind == code || j.kind == hang || j.kind == cut) {
		var others []string
		own := slices.ContainsFunc(w.Errors, func(e srvinfo.WhyError) bool { return e.Mine && e.App })
		for _, e := range w.Errors {
			// закрытое правилом чаще всего ищут сканеры, к поломке это не относится
			if e.Mine || w.Now.Sub(e.Last) >= fresh || a.Proof != nil && alike(e.Text, a.Proof.Line) || strings.Contains(e.Text, "forbidden by rule") {
				continue
			}
			text := named(e)
			if own && e.App && !appKind.MatchString(e.Text) {
				continue // тот же безымянный вид, что и у ошибки на наш запрос
			}
			if !slices.ContainsFunc(others, func(s string) bool { return strings.HasSuffix(s, ": "+text) }) && len(others) < 2 {
				others = append(others, "На сайте есть и другая ошибка, "+j.times(e.Count)+": "+text)
			}
		}
		a.Facts = append(a.Facts, others...)
	}
}

// times: сколько раз и за какое время. Журнал ошибок бывает короче суток.
func (j *judge) times(n int) string {
	out := ui.Count(n, "раз", "раза", "раз")
	if from := j.w.ErrorsSince; from.After(j.w.Now.Add(-day)) {
		return out + " с " + stamp(from, j.a.Asked) + ", раньше журнал не прочитан"
	}
	return out + " за сутки"
}

// unread: что не прочитано и почему.
func unread(u srvinfo.WhyUnread) string {
	return strings.Replace(u.What, " journal:", " службы ", 1) + ": " + unreadWhy[u.Why]
}

// alike: одна и та же ошибка, разные в ней только числа.
func alike(a, b string) bool {
	return anyNumber.ReplaceAllString(a, "") == anyNumber.ReplaceAllString(b, "")
}

// kindOf: ошибка словами для показа. Сообщение приложения бывает и с чужими данными, поэтому от него остается только вид.
func kindOf(e srvinfo.WhyError) string {
	if !e.App {
		return e.Text
	}
	if m := appKind.FindString(e.Text); m != "" {
		return m
	}
	return "сообщение приложения"
}

// named: то же с адресом приложения, если речь о нем.
func named(e srvinfo.WhyError) string {
	text := kindOf(e)
	if e.Addr != "" && strings.HasSuffix(text, "upstream") {
		text += " " + strings.TrimPrefix(e.Addr, "unix:")
	}
	return text
}

func aptWords(s string) string {
	for from, to := range map[string]string{"Install:": "поставил ", "Upgrade:": "обновил ", "Reinstall:": "переустановил ", "Remove:": "удалил ", "Purge:": "удалил ", "Downgrade:": "откатил "} {
		s = strings.ReplaceAll(s, from, to)
	}
	if list := strings.Split(s, ","); len(list) > 4 {
		s = strings.Join(list[:4], ", ") + " и еще " + strconv.Itoa(len(list)-4)
	}
	return s
}

func stamp(t, now time.Time) string {
	t = t.In(now.Location())
	if t.YearDay() == now.YearDay() && t.Year() == now.Year() {
		return t.Format("15:04:05")
	}
	return t.Format("02.01 15:04")
}

func lower(s string) string { return strings.ToLower(s[:min(2, len(s))]) + s[min(2, len(s)):] }
