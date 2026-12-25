package machine

import (
	"errors"
	"fmt"
	"path/filepath"
	"runtime"
	"sort"
	"strconv"
	"strings"

	"github.com/TimurTurdyev/tim/internal/app"
	"github.com/TimurTurdyev/tim/internal/config"
	"github.com/TimurTurdyev/tim/internal/procs"
	"github.com/TimurTurdyev/tim/internal/runner"
	"github.com/TimurTurdyev/tim/internal/ui"
	"github.com/TimurTurdyev/tim/internal/view"
	"github.com/TimurTurdyev/tim/report"
)

type topOptions struct {
	by        string
	count     int
	cpu, json bool
}

type killOptions struct{ force, foreign bool }

func printTop(cfg *config.Config, o topOptions) error {
	full, err := procs.All()
	if err != nil {
		return err
	}
	list := make([]procs.Sample, len(full))
	for i, p := range full {
		list[i] = p.Sample
	}
	key := func(s procs.Sample) string { return procs.Name(s.Comm, s.Args) }
	label := "ПРИЛОЖЕНИЕ"
	switch o.by {
	case "app":
	case "project":
		key, label = projectOf(cfg), "ПРОЕКТ"
	default:
		return ui.Errorf("--by app или project, а не %s", o.by)
	}
	groups := procs.GroupBy(list, key, o.cpu)
	if o.json {
		return ui.JSON(groups[:min(o.count, len(groups))])
	}
	if len(groups) == 0 {
		ui.Println(ui.Dim("процессов проектов не нашлось"))
		return nil
	}
	var total int64
	for _, g := range groups {
		total += g.RSS
	}
	t := report.Table{Columns: []report.Column{{Title: label, Style: report.Key}, {Title: "ПАМЯТЬ", Kind: report.Bytes}, {Title: "CPU", Kind: report.Number},
		{Title: "ПРОЦЕССОВ", Kind: report.Number, Style: report.Muted}}}
	for _, g := range groups[:min(o.count, len(groups))] {
		t.Rows = append(t.Rows, []any{ui.Clip(g.Name, 32), g.RSS, fmt.Sprintf("%.1f%%", g.CPU), g.Count})
	}
	blocks := []report.Block{t}
	if len(groups) > o.count {
		blocks = append(blocks, report.Note(fmt.Sprintf("и ещё %d", len(groups)-o.count)))
	}
	if o.by == "project" {
		blocks = append(blocks, report.Note("всего у папок работы "+ui.Bytes(total)))
	}
	return view.Show(report.Report{Blocks: blocks}, false)
}

// projectOf: папка работы по рабочей папке процесса - корень git-репозитория или сама папка;
// приложения из .app не записываем - они стартуют в той папке, откуда их открыли.
func projectOf(cfg *config.Config) func(procs.Sample) string {
	cwd := procs.Cwds(nil)
	return func(s procs.Sample) string {
		if strings.Contains(s.Comm, ".app/") {
			return ""
		}
		if dir := folderOf(cwd[s.PID]); dir != "" {
			return filepath.Base(dir)
		}
		return ""
	}
}

// busiestFirst: процессы по CPU, при равном - по памяти.
func busiestFirst(list []procs.Full) []procs.Full {
	sorted := append([]procs.Full(nil), list...)
	sort.SliceStable(sorted, func(i, j int) bool {
		if sorted[i].CPU != sorted[j].CPU {
			return sorted[i].CPU > sorted[j].CPU
		}
		return sorted[i].RSS > sorted[j].RSS
	})
	return sorted
}

// kill: процесс по номеру или приложение по имени с опечатками; несколько похожих - выбором.
func kill(query string, o killOptions) error {
	list, err := procs.All()
	if err != nil {
		return err
	}
	target, err := killTarget(list, query)
	if err != nil {
		return err
	}
	target, left := keepOwn(target, o.foreign)
	if left != nil && !left.some {
		return left.err(target.Name)
	}
	printApp(target, 5)
	err = killApp(target, o)
	if left != nil {
		err = errors.Join(err, left.err(target.Name))
	}
	return err
}

func killTarget(list []procs.Full, query string) (procs.App, error) {
	if _, err := strconv.Atoi(query); err == nil {
		for _, p := range list {
			if p.PID == query {
				// Cmd+Q - только главному процессу: python из комплекта Xcode закрыл бы весь Xcode.
				_, inside, _ := strings.Cut(p.Comm, ".app/")
				return procs.App{Name: procs.Name(p.Comm, p.Args), Procs: []procs.Full{p}, Main: p, RSS: p.RSS, CPU: p.CPU,
					IsApp: strings.HasPrefix(inside, "Contents/MacOS/")}, nil
			}
		}
		return procs.App{}, ui.Errorf("процесса %s нет", query)
	}
	apps := procs.Find(list, query)
	switch len(apps) {
	case 0:
		return procs.App{}, ui.Errorf("ничего похожего на %s не запущено; все: tim top", query)
	case 1:
		return apps[0], nil
	}
	opts := make([]app.Option, len(apps))
	for i, a := range apps {
		opts[i] = app.Option{Title: a.Name, Hint: ui.Count(len(a.Procs), "процесс", "процесса", "процессов") + ", " + ui.Bytes(a.RSS)}
	}
	k, err := app.Choose("что закрыть", "точное имя", opts)
	if err != nil {
		return procs.App{}, err
	}
	return apps[k], nil
}

// killApp: сначала как человек - Cmd+Q у приложения или SIGTERM у программы; не помогло - SIGKILL.
func killApp(a procs.App, o killOptions) error {
	pids, err := Killable(a)
	if err != nil {
		return err
	}
	if runner.DryRun {
		// В dry-run сигналы не уходят - ждать завершения и пугать "не закрылся" бессмысленно.
		if a.IsApp && runtime.GOOS == "darwin" && !o.force {
			_ = runner.Run("osascript", "-e", `quit app "`+a.Name+`"`)
		}
		_ = SignalAll("TERM", pids)
		ui.Println(ui.Dim("не закроется за 8 с - следом SIGKILL; dry-run: ничего не отправлено"))
		return nil
	}
	if !o.force {
		q := "завершить " + a.Name + " (" + ui.Count(len(pids), "процесс", "процесса", "процессов") + ")?"
		if a.IsApp && runtime.GOOS == "darwin" {
			q = "закрыть " + a.Name + " как Cmd+Q?"
		}
		// Бережное закрытие ты и так попросил, словом kill, - Enter соглашается.
		if !runner.ConfirmDefault(q, true) {
			return ui.Errorf("отменено")
		}
		text, err := Close(a, false)
		if err == nil {
			ui.Println(ui.Label(text))
			return nil
		}
		ui.Println(ui.Warn(strings.TrimSuffix(err.Error(), "; принудительно - X")))
	}
	if !runner.Confirm("убить принудительно? несохранённое пропадёт") {
		return ui.Errorf("оставлен как есть")
	}
	text, err := Close(a, true)
	if err != nil {
		return err
	}
	ui.Println(ui.Label(text))
	return nil
}
