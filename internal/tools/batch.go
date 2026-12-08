package tools

import (
	"context"
	"errors"
	"os"
	"os/signal"
	"strconv"
	"strings"
	"syscall"

	"github.com/TimurTurdyev/tim/internal/app"
	"github.com/TimurTurdyev/tim/internal/pics"
	"github.com/TimurTurdyev/tim/internal/runner"
	"github.com/TimurTurdyev/tim/internal/ui"
)

// many: несколько картинок или папка вместо одной.
func (j *job) many(args []string) bool {
	if j.entry.ID != "image" {
		return false
	}
	if len(args) > 1 || j.outDir != "" {
		return true
	}
	if len(args) == 0 {
		return false
	}
	st, err := os.Stat(args[0])
	return err == nil && st.IsDir()
}

func (j *job) runMany(parent context.Context, args []string) error {
	switch {
	case j.out != "":
		return errors.New("--out - для одной картинки. Для папки и нескольких файлов есть --out-dir")
	case len(args) == 0:
		return errors.New("--out-dir нужен для папки или файлов: назови их")
	}
	for _, a := range args {
		if a == "-" {
			return errors.New("stdin - только для одной картинки, без --out-dir и других файлов")
		}
	}
	if parent == nil {
		parent = context.Background()
	}
	ctx, stop := signal.NotifyContext(parent, os.Interrupt, syscall.SIGTERM)
	defer stop()
	p, err := pics.New(ctx, args, j.outDir, j.opt["to"])
	if pics.Stopped(err) {
		ui.Aside(ui.Warn, "Остановлено, ничего не записано")
		return interrupted
	}
	if err != nil {
		return err
	}
	passed(p)
	if runner.DryRun {
		return planned(p)
	}
	return j.queue(ctx, p)
}

func (j *job) queue(ctx context.Context, p *pics.Plan) error {
	seen, notes := 0, map[string]int{}
	var order []string
	for _, one := range p.Pictures {
		if one.State == pics.Failed {
			seen++
			missed(seen, len(p.Pictures), one)
		}
	}
	err := p.Run(ctx, j.opt, func(_ int, one pics.Picture) {
		switch one.State {
		case pics.Done:
			seen++
			ui.Println(place(seen, len(p.Pictures)) + ui.Plain(one.Show) + " -> " + ui.Plain(one.Name) + "  " + ui.Dim(ui.Bytes(one.Before)+" -> "+ui.Bytes(one.After)) + "  " + gain(one.Before, one.After))
		case pics.Failed:
			seen++
			missed(seen, len(p.Pictures), one)
		}
		for _, n := range one.Notes {
			if notes[n]++; notes[n] == 1 {
				order = append(order, n)
			}
		}
	})
	for _, n := range order {
		ui.Aside(ui.Warn, n+" - "+ui.Count(notes[n], "картинка", "картинки", "картинок"))
	}
	t := p.Total()
	if t.Done > 0 {
		ui.Println()
		ui.Println("Готово " + strconv.Itoa(t.Done) + " из " + strconv.Itoa(len(p.Pictures)) + ": " + ui.Bytes(t.Before) + " -> " + ui.Bytes(t.After) + "  " + gain(t.Before, t.After))
		ui.Println("Папка: " + ui.Plain(p.Out))
	}
	switch {
	case pics.Stopped(err):
		ui.Aside(ui.Warn, "Остановлено. "+left(t))
		return interrupted
	case err != nil:
		return ui.Verdictf("%s. %s", err.Error(), left(t))
	case t.Failed > 0:
		return ui.Verdictf("не вышло с %s, остальное готово", ui.Count(t.Failed, "картинкой", "картинками", "картинками"))
	case p.Closed > 0:
		return ui.Verdictf("взято не все: не прочитались папки, %d", p.Closed)
	}
	return nil
}

func left(t pics.Total) string {
	if t.Done == 0 {
		return "Ни одной картинки не записано"
	}
	return "Готовые остались, не дошла очередь до " + strconv.Itoa(t.Left)
}

// planned: --dry-run. Файлы открывались только ради заголовков.
func planned(p *pics.Plan) error {
	bad := 0
	for i, one := range p.Pictures {
		if one.State == pics.Failed {
			bad++
			missed(i+1, len(p.Pictures), one)
			continue
		}
		ui.Println(place(i+1, len(p.Pictures)) + ui.Plain(one.Show) + " -> " + ui.Plain(one.Name) + "  " + ui.Dim(ui.Bytes(one.Before)))
	}
	ui.Println()
	ui.Println("Папка: " + ui.Plain(p.Out))
	ui.Aside(ui.Dim, "dry-run: ничего не записано. Повреждение внутри файла видно только при сжатии")
	if bad+p.Closed > 0 {
		return app.ExitCode(1)
	}
	return nil
}

// passed: что в очередь не попало.
func passed(p *pics.Plan) {
	if p.Links > 0 {
		ui.Aside(ui.Warn, "Пропущены ссылки: "+strconv.Itoa(p.Links))
	}
	if len(p.Old) > 0 {
		ui.Aside(ui.Dim, "Пропущены папки с результатами: "+ui.Plain(strings.Join(p.Old, ", ")))
	}
	if p.Closed > 0 {
		ui.Aside(ui.Warn, "Не прочитались папки: "+strconv.Itoa(p.Closed))
	}
}

func missed(n, all int, one pics.Picture) {
	ui.Aside(ui.Warn, place(n, all)+ui.Plain(one.Show)+": "+ui.Plain(one.Error))
}

func place(n, all int) string {
	total := strconv.Itoa(all)
	return ui.Pad(strconv.Itoa(n)+"/"+total, 2*len(total)+3)
}

// gain: насколько легче стал файл.
func gain(before, after int64) string {
	if before <= 0 || before == after {
		return ui.Dim("вес тот же")
	}
	part := strconv.FormatFloat(max(float64(after)/float64(before)-1, -1)*100, 'f', 0, 64)
	if after > before {
		return ui.Warn("+" + part + "%, стал тяжелее")
	}
	return ui.OK(part + "%")
}
