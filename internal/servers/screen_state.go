package servers

import (
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/TimurTurdyev/tim/internal/baseline"
	"github.com/TimurTurdyev/tim/internal/health"
	"github.com/TimurTurdyev/tim/internal/level"
	"github.com/TimurTurdyev/tim/internal/srvinfo"
	"github.com/TimurTurdyev/tim/internal/tui"
	"github.com/TimurTurdyev/tim/internal/ui"
)

// Вкладка "Состояние": что с сервером и что важнее. Причина и что делать - в карточке выбранной строки,
// исправное - в конце списка, чтобы не заслоняло беды.

// failedData: собрать не вышло. Прежнее состояние остается на экране со своей давностью, а без него так и
// сказано - это не "замечаний нет".
func failedData(s serverState) tui.BoardData {
	old, at, ok := saved(s.Target)
	if !ok {
		return tui.BoardData{Status: "\u2715 не достучался",
			Empty: "Не достучался до " + s.Target + ": " + s.Err + "; прежних проверок нет"}
	}
	d := stateData(old, at)
	d.Status = "\u2715 не достучался"
	d.Head[0] = ui.Warn("до этого, "+ui.Ago(at)+": ") + strings.TrimSuffix(d.Head[0], checkedNote(at))
	d.Head = append(ui.Wrap(ui.Bad("\u2715 не достучался: ")+s.Err, 74), d.Head...)
	return d
}

func stateData(s serverState, at time.Time) tui.BoardData {
	r := s.Report
	d := tui.BoardData{Status: osLine(r), Columns: ui.Pad("ЧТО", 25) + "СОСТОЯНИЕ", Empty: "Сервер ничего о себе не сказал"}
	all := append(slices.Clone(s.Findings), deepFindings(s.Target)...)
	fresh := baseline.Pending(object(s.Target))
	usage, unknown := usageRows(r)
	d.Head = []string{verdictLine(all, fresh, s.Target, len(unknown)) + checkedNote(at), usageLine(r)}
	if len(fresh) > 0 {
		d.Status += " \u00b7 " + strconv.Itoa(len(fresh)) + " " + ui.Plural(len(fresh), "новое", "новых", "новых")
	}

	add := func(group string, rows []tui.BoardRow) {
		for _, row := range rows {
			row.Group = group + " \u00b7 " + strconv.Itoa(len(rows))
			d.Rows = append(d.Rows, row)
		}
	}
	of := func(levels ...level.Level) (rows []tui.BoardRow) {
		for _, c := range all {
			if slices.Contains(levels, c.Level) {
				rows = append(rows, checkRow(c))
			}
		}
		return rows
	}
	add("СРОЧНО", of(level.Bad))
	var news []tui.BoardRow
	for _, it := range fresh {
		news = append(news, newsRow(s.Target, it))
	}
	add("НОВОЕ С "+baseline.Since(fresh).Local().Format("02.01 15:04"), news)
	add("МОЖНО ПОЗЖЕ", of(level.Warn))
	add("НЕ ПРОВЕРЕНО", append(of(level.Skip), unknown...))
	add("РЕСУРСЫ", usage)
	var fine []tui.BoardRow
	if !silent(r) {
		fine = serverLamps(r)
	}
	if text, lvl, ok := forecast(s.Target); ok && lvl == level.OK {
		fine = append(fine, okRow("прогноз места", text))
	}
	add("В ПОРЯДКЕ", fine)
	about := of(level.OK, level.Info)
	if silent(r) {
		about = nil
	}
	if ports := portsLine(r, s.Findings); ports != "" {
		about = append(about, plainRow("порты наружу", ports))
	}
	if age := deepAge(s.Target); age != "" {
		about = append(about, plainRow("файлы сайтов", age))
	}
	add("К СВЕДЕНИЮ", about)
	if silent(r) {
		d.Head[0] = ui.Warn("состояние неизвестно: отчет пустой") + checkedNote(at)
	}
	if s.Remembered != "" && len(fresh) == 0 {
		d.Foot = append(d.Foot, ui.Dim(s.Remembered))
	}
	return d
}

func checkedNote(at time.Time) string { return ui.Dim(" \u00b7 проверено " + ui.Ago(at)) }

// silent: сервер ничего о себе не отдал - пустые поля тогда не значат "все хорошо".
func silent(r srvinfo.Report) bool {
	return r.OS == "" && len(r.Disks) == 0 && r.MemTotal == 0 && r.Cores == 0
}

// verdictLine: сколько чего, как в строках ниже; unknown - ресурсы без данных. Новое, которое объяснил
// обход, не считается.
func verdictLine(all []health.Check, fresh []baseline.Item, target string, unknown int) string {
	n := map[level.Level]int{level.Skip: unknown}
	for _, c := range all {
		n[c.Level]++
	}
	for _, it := range fresh {
		if explained(target, it) == "" {
			n[level.Warn]++
		}
	}
	return level.Summary(n[level.Bad], n[level.Warn], n[level.Skip])
}

// checkRow: находка строкой, а причина и что делать - в карточке.
func checkRow(c health.Check) tui.BoardRow {
	row := findingRow(c)
	what, text := findingName(c), c.Text
	if c.Name == "порт" || text == "" {
		text = c.Detail
	}
	row.Cells, row.Inline = ui.Pad(level.Lamp(c.Level, ui.Clip(what, 22)), 25)+text, ""
	row.Card = &tui.Card{Title: what, Sub: level.Word(c.Level), About: []string{c.Detail}}
	if c.Detail == "" {
		row.Card.About = []string{c.Text}
	}
	if c.Fix != "" {
		row.Card.Facts = []tui.Fact{{Label: "что делать", Value: c.Fix}}
	}
	return row
}

func newsRow(target string, it baseline.Item) tui.BoardRow {
	what := newWhat(it)
	lvl, fact := level.Warn, tui.Fact{Label: "что делать", Value: newFix(target, it)}
	if why := explained(target, it); why != "" {
		lvl, fact = level.OK, tui.Fact{Label: "откуда", Value: why + " - так панель заводит пользователя под сайт; подробнее - вкладка Пользователи"}
	}
	return tui.BoardRow{ID: newPrefix + it.Kind + " " + it.Key, Cells: ui.Pad(level.Lamp(lvl, ui.Clip(what, 22)), 25) + newText(it),
		Card: &tui.Card{Title: what, Sub: "новое", About: []string{newText(it)}, Facts: []tui.Fact{fact}}}
}

func okRow(what, text string) tui.BoardRow {
	row := plainRow(what, text)
	row.Cells = ui.Pad(level.Lamp(level.OK, what), 25) + text
	return row
}

func plainRow(what, text string) tui.BoardRow {
	return tui.BoardRow{ID: "about " + what, Cells: ui.Pad("  "+what, 25) + text, Card: &tui.Card{Title: what, About: []string{text}}}
}

func memoryPct(r srvinfo.Report) int { return int((r.MemTotal - r.MemAvail) * 100 / r.MemTotal) }

func loadText(r srvinfo.Report) string {
	return fmt.Sprintf("%.2f на %d %s", r.Load[0], r.Cores, ui.Plural(r.Cores, "ядро", "ядра", "ядер"))
}

// usageLine: ресурсы одной строкой под итогом; чего сервер не отдал - так и сказано.
func usageLine(r srvinfo.Report) string {
	disk, memory, load := "нет данных", "нет данных", "нет данных"
	if d, ok := r.Root(); ok {
		disk = strconv.Itoa(d.Pct) + "%"
	}
	if r.MemTotal > 0 {
		memory = strconv.Itoa(memoryPct(r)) + "%"
	}
	if r.Cores > 0 {
		load = loadText(r)
	}
	return ui.Label("диск ") + disk + ui.Label("   память ") + memory + ui.Label("   нагрузка ") + load
}

// usageRows: диск, память и нагрузка полосами; unknown - о чем сервер не сказал.
func usageRows(r srvinfo.Report) (rows, unknown []tui.BoardRow) {
	bar := func(what string, pct int, tail string) {
		row := plainRow(what, tail)
		row.Cells = ui.Pad("  "+what, 25) + ui.Bar(pct, 12) + ui.Dim("  "+tail)
		rows = append(rows, row)
	}
	none := func(what string) {
		unknown = append(unknown, checkRow(health.Check{Name: what, Level: level.Skip, Text: "нет данных", Detail: "сервер не отдал эти сведения"}))
	}
	if d, ok := r.Root(); ok {
		bar("место", d.Pct, ui.Bytes(d.Used)+" из "+ui.Bytes(d.Size))
	} else {
		none("место")
	}
	if r.MemTotal > 0 {
		tail := ui.Bytes(r.MemTotal-r.MemAvail) + " из " + ui.Bytes(r.MemTotal)
		if r.SwapTotal > 0 {
			tail += " \u00b7 swap " + ui.Bytes(r.SwapTotal-r.SwapFree)
		}
		bar("память", memoryPct(r), tail)
	} else {
		none("память")
	}
	if r.Cores > 0 {
		bar("нагрузка", min(100, int(r.Load[0]*100/float64(r.Cores))), fmt.Sprintf("%.2f %.2f %.2f за 1, 5, 15 мин на %d %s",
			r.Load[0], r.Load[1], r.Load[2], r.Cores, ui.Plural(r.Cores, "ядре", "ядрах", "ядрах")))
	} else {
		none("нагрузка")
	}
	return rows, unknown
}

// serverLamps: что проверено и в порядке.
func serverLamps(r srvinfo.Report) []tui.BoardRow {
	var lamps []tui.BoardRow
	if !slices.ContainsFunc(r.Failed, func(u string) bool { return srvinfo.Harmless(u, r) == "" }) {
		lamps = append(lamps, okRow("службы", "все работают"))
	}
	if len(r.SecurityUpdates) == 0 && !r.Reboot && !r.NoApt {
		lamps = append(lamps, okRow("обновления", "безопасность обновлена"))
	}
	if srvinfo.KeyOnly(r) {
		lamps = append(lamps, okRow("вход по ssh", "только по ключу"))
	}
	if r.Fail2ban {
		lamps = append(lamps, okRow("fail2ban", "работает"))
	}
	if r.CrowdSec {
		lamps = append(lamps, okRow("CrowdSec", "работает"))
	}
	if r.UFW == "active" {
		lamps = append(lamps, okRow("ufw", "включен"))
	}
	return lamps
}

// portsLine: порты наружу одной строкой; те, о которых есть находка, - янтарные и в конце, чтобы лампа
// не спорила с находками ниже.
func portsLine(r srvinfo.Report, findings []health.Check) string {
	risky := map[string]bool{}
	for _, c := range findings {
		if c.Name == "порт" && c.Level >= level.Warn {
			for _, f := range strings.Fields(c.Text) {
				if _, err := strconv.Atoi(f); err == nil {
					risky[f] = true
				}
			}
		}
	}
	var open []int
	for _, l := range r.Listening {
		if l.Public {
			open = append(open, l.Port)
		}
	}
	if len(open) == 0 {
		return ""
	}
	slices.Sort(open)
	var calm, warn []string
	for _, p := range slices.Compact(open) {
		if ps := strconv.Itoa(p); risky[ps] {
			warn = append(warn, ui.Warn("\u25b2 "+ps))
		} else {
			calm = append(calm, ps)
		}
	}
	return strings.Join(append(calm, warn...), " ")
}
