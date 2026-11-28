// Package motd: сводка при открытии терминала и tim status - лок-ап с маскотом и карточка машины. Те же
// строки показывает главный экран.
package motd

import (
	"fmt"
	"os"
	osuser "os/user"
	"slices"
	"strings"
	"time"

	"github.com/TimurTurdyev/tim/internal/brand"
	"github.com/TimurTurdyev/tim/internal/bypass"
	"github.com/TimurTurdyev/tim/internal/config"
	"github.com/TimurTurdyev/tim/internal/health"
	"github.com/TimurTurdyev/tim/internal/machine"
	"github.com/TimurTurdyev/tim/internal/netinfo"
	"github.com/TimurTurdyev/tim/internal/par"
	"github.com/TimurTurdyev/tim/internal/paths"
	"github.com/TimurTurdyev/tim/internal/stack"
	"github.com/TimurTurdyev/tim/internal/sysinfo"
	"github.com/TimurTurdyev/tim/internal/ui"
	"github.com/TimurTurdyev/tim/internal/view"
	"github.com/TimurTurdyev/tim/report"
)

// sections: разделы карточки по порядку. Раздел, не успевший к сроку, пропускается: сводка не должна
// задерживать открытие терминала.
var sections = []section{
	{"system", 800 * time.Millisecond, system},
	{"net", 800 * time.Millisecond, network},
	{"ports", 800 * time.Millisecond, ports},
	{"services", 800 * time.Millisecond, services},
	{"procs", 800 * time.Millisecond, hogs},
	{"versions", 800 * time.Millisecond, versions},
}

// defaultSections: службы не меняются неделями - они в --full.
var defaultSections = []string{"system", "net", "ports"}

// goneSections: разделы, которых больше нет; в ключе motd конфига они пропускаются, а не роняют сводку.
var goneSections = []string{"project", "repos"}

// Куда ведёт строка карточки на главном экране.
const (
	ToProcs Dest = iota + 1
	ToDisk
	ToNet
	ToRunning
)

// labelW: подпись карточки и пробелы до значения - значение с той же колонки, что текст лок-апа.
const labelW = brand.MascotCompactWidth + 2

// Dest: экран, куда ведёт строка карточки.
type Dest int

// Line: строка карточки. Пустая подпись - продолжение строки выше. Brief - то же коротко, для шапки
// главного экрана.
type Line struct {
	Label, Value string
	Dest         Dest
	Brief        string
}

// Text: строка для терминала, с отступом подписи.
func (l Line) Text() string { return ui.Label(ui.Pad(l.Label, labelW)) + l.Value }

// section: раздел сводки и сколько его ждать.
type section struct {
	name    string
	timeout time.Duration
	collect func(*config.Config) []Line
}

// result: строки раздела и успел ли он.
type result struct {
	lines []Line
	took  time.Duration
	late  bool
}

// show: лок-ап, карточка по выбранным разделам, беды под ней; timing - сколько занял каждый раздел.
func show(cfg *config.Config, build string, want []string, all, full, timing bool) error {
	if full && len(want) == 0 && !all {
		want = append(slices.Clone(defaultSections), "services")
	}
	chosen, err := choose(cfg, want, all)
	if err != nil {
		return err
	}
	start := time.Now()
	var head [][]string
	var rows []Line
	var h health.Machine
	var results []result
	par.All(
		func() { head = Lockup(cfg, build, true) },
		func() { rows, h, results = collectAll(cfg, chosen) },
	)
	if view.AsJSON {
		return view.JSON(report.Report{Schema: "tim.status/1", Data: statusData(rows, h)})
	}
	_, depth := ui.Colors()
	look := brand.Look{Mood: h.Mood(time.Now()), Light: ui.Light()}
	cols := ui.Cols()
	out := append([]string{""}, ui.Header(head, ui.HeaderOpts{Look: look, Indent: 1, Width: cols, Sprite: depth != brand.Basic})...)
	out = append(out, "")
	// Длинное значение переносится под себя же, с колонки значения; беда - под текстом после ▲.
	for _, r := range rows {
		out = append(out, ui.WrapHanging("  "+r.Text(), cols, 2+labelW)...)
	}
	var warns []string
	for _, w := range h.Warnings() {
		warns = append(warns, ui.WrapHanging("  "+ui.Warn("\u25b2 "+w.Full()), cols, 4)...)
	}
	for _, l := range machine.HogLines("  " + ui.Warn("\u25b2 ")) {
		warns = append(warns, ui.WrapHanging(l, cols, 4)...)
	}
	if len(warns) > 0 {
		out = append(append(out, ""), warns...)
	}
	if timing {
		out = append(out, "")
		out = append(out, ui.WrapHanging("  "+ui.Dim(timingNote(chosen, results, time.Since(start))), cols, 2)...)
	}
	for _, l := range out {
		ui.Println(l)
	}
	// Пустая строка после сводки: иначе приглашение оболочки прилипает к ней.
	ui.Println()
	return nil
}

func timingNote(chosen map[string]bool, results []result, total time.Duration) string {
	var notes []string
	for i, s := range sections {
		if !chosen[s.name] {
			continue
		}
		note := fmt.Sprintf("%s %d мс", s.name, results[i].took.Milliseconds())
		if results[i].late {
			note += " (не успел)"
		}
		notes = append(notes, note)
	}
	return strings.Join(notes, ", ") + fmt.Sprintf("; всего %d мс", total.Milliseconds())
}

// Rows: строки карточки машины по разделам (nil - из конфига или по умолчанию) и признаки беды -
// то же, что в сводке, для главного экрана.
func Rows(cfg *config.Config, want []string) ([]Line, health.Machine) {
	chosen, err := choose(cfg, want, false)
	if err != nil {
		return nil, health.Machine{}
	}
	rows, h, _ := collectAll(cfg, chosen)
	return rows, h
}

// collectAll: разделы параллельно, каждый в свой срок; беды считаются тут же.
func collectAll(cfg *config.Config, chosen map[string]bool) ([]Line, health.Machine, []result) {
	results := make([]result, len(sections))
	var h health.Machine
	g := par.NewGroup(len(sections) + 1)
	g.Go(func() { h = Troubles(cfg) })
	for i, s := range sections {
		if chosen[s.name] {
			g.Go(func() { results[i] = collect(cfg, s) })
		}
	}
	g.Wait()
	var rows []Line
	for i, s := range sections {
		if chosen[s.name] {
			rows = append(rows, results[i].lines...)
		}
	}
	return rows, h, results
}

// Lockup: три строки лок-апа - имя и сборка; машина; где ты. withDate - сводка печатается один раз,
// и время в ней верно; на экране часы врали бы через минуту.
func Lockup(cfg *config.Config, build string, withDate bool) [][]string {
	var who, where []string
	par.All(
		func() { who = machineLine(withDate) },
		func() { where = placeLine(cfg) },
	)
	return [][]string{{ui.Strong(brand.Name) + "  " + ui.Dim(build)}, who, where}
}

// HomeHeader: шапка главного экрана - имя и машина одной строкой; состояние под ней дописывает экран.
func HomeHeader(build string) []string {
	return append([]string{ui.Strong(brand.Name) + "  " + ui.Dim(build)}, machineLine(false)...)
}

// machineLine: пользователь и машина, система, дата, сколько работает, батарея.
func machineLine(withDate bool) []string {
	var osName string
	var boot time.Time
	var booted, battOK bool
	var batt sysinfo.Battery
	par.All(
		func() { osName = sysinfo.OS() },
		func() { boot, booted = sysinfo.Boot() },
		func() { batt, battOK = sysinfo.BatteryNow() },
	)
	user := os.Getenv("USER")
	if u, err := osuser.Current(); err == nil {
		user = u.Username
	}
	host, _ := os.Hostname()
	host, _, _ = strings.Cut(host, ".")
	segs := []string{ui.Dim(user + "@" + host), ui.Dim(osName)}
	if withDate {
		segs = append(segs, ui.Dim(ui.DateShort(time.Now())))
	}
	if booted {
		segs = append(segs, ui.Dim("работает "+ui.Short(time.Since(boot))))
	}
	if battOK {
		segs = append(segs, batteryText(batt))
	}
	return segs
}

func batteryText(b sysinfo.Battery) string {
	text := fmt.Sprintf("батарея %d%%", b.Percent)
	if note := b.Note(); note != "" {
		text += ", " + note
	}
	if b.Low() {
		return ui.Warn(text)
	}
	return ui.Dim(text)
}

// placeLine: папка, откуда запущен tim, и её стек.
func placeLine(cfg *config.Config) []string {
	cwd, _ := os.Getwd()
	segs := []string{ui.Dim(paths.Show(cwd))}
	if st := stack.Name(cwd); st != "" {
		segs = append(segs, ui.Dim(st))
	}
	return segs
}

// Troubles: признаки беды для маскота и предупреждений - память, диск, страж, обход. Обход - по
// последней проверке стража: резолвить сотни целей при каждом старте терминала слишком долго.
func Troubles(cfg *config.Config) health.Machine {
	var h health.Machine
	par.All(
		func() {
			if d, ok := sysinfo.DataDisk(); ok {
				h.DiskPct, h.DiskFree = d.Percent(), int64(d.Avail)
			}
		},
		func() {
			h.MemFree, _ = sysinfo.MemFree()
			if sw, ok := machine.SwapNow(); ok {
				h.SwapUsed, h.SwapTotal = sw.Used, sw.Total
			}
			if h.MemoryShort() {
				h.MemHolder = machine.MemHolder()
			}
		},
		func() {
			if len(cfg.Hosts) == 0 {
				return
			}
			h.GuardMissing = !bypass.GuardAlive()
			if netinfo.IsTunnelIface(netinfo.InternetIface()) {
				h.BypassOK, h.BypassAll, _ = bypass.QuickCount()
			}
		},
	)
	return h
}

// choose: разделы из аргументов, а без них - ключ motd конфига или разделы по умолчанию.
func choose(cfg *config.Config, want []string, all bool) (map[string]bool, error) {
	switch {
	case all:
		want = names()
	case len(want) == 0:
		want = slices.DeleteFunc(slices.Clone(cfg.Motd), func(w string) bool { return slices.Contains(goneSections, w) })
		if len(want) == 0 {
			want = defaultSections
		}
	}
	known := names()
	chosen := map[string]bool{}
	for _, w := range want {
		if !slices.Contains(known, w) {
			return nil, ui.Errorf("нет раздела %s: %s", w, strings.Join(known, ", "))
		}
		chosen[w] = true
	}
	return chosen, nil
}

// collect: раздел, но не дольше его срока; опоздавший досчитается в фоне и пропадёт.
func collect(cfg *config.Config, s section) result {
	t0 := time.Now()
	done := make(chan []Line, 1)
	go func() { done <- s.collect(cfg) }()
	select {
	case lines := <-done:
		return result{lines: lines, took: time.Since(t0)}
	case <-time.After(s.timeout):
		return result{took: s.timeout, late: true}
	}
}

func names() []string {
	out := make([]string, len(sections))
	for i, s := range sections {
		out[i] = s.name
	}
	return out
}

// statusRow: строка карточки для --json; пустая подпись - продолжение строки выше.
type statusRow struct {
	Label string `json:"label,omitempty"`
	Value string `json:"value"`
}

// statusData: карточка и беды под ней - форма --json у tim status.
func statusData(rows []Line, h health.Machine) any {
	out := struct {
		Rows     []statusRow      `json:"rows"`
		Findings []report.Finding `json:"findings"`
	}{Findings: Findings(h)}
	for _, r := range rows {
		out.Rows = append(out.Rows, statusRow{r.Label, ui.StripANSI(r.Value)})
	}
	return out
}

// Findings: беды машины находками - память, диск, обход и страж, процессы, которые едят ядро.
func Findings(h health.Machine) []report.Finding {
	out := []report.Finding{}
	for _, w := range h.Warnings() {
		out = append(out, w.Finding())
	}
	return append(out, machine.HogFindings()...)
}
