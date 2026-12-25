package shell

import (
	"errors"
	"slices"

	"github.com/TimurTurdyev/tim/internal/paths"
	"github.com/TimurTurdyev/tim/internal/runner"
	"github.com/TimurTurdyev/tim/internal/ui"
	"github.com/TimurTurdyev/tim/internal/update"
	"github.com/TimurTurdyev/tim/internal/view"
	"github.com/TimurTurdyev/tim/report"
)

// tidyWindows: tim self-update --copies.
func tidyWindows() error {
	list := update.Copies()
	t, ok := update.Plan(list)
	switch {
	case ok:
		open, err := tidy(list, t)
		return errors.Join(err, open())
	case len(list) == 0:
		ui.Println("Окна tim на этой машине нет")
	case slices.ContainsFunc(list, func(c update.Copy) bool { return c.Old }):
		return reopenOld(list)
	default:
		showCopies(list)
		if slices.ContainsFunc(list, func(c update.Copy) bool { return c.Blocked }) {
			ui.Println(ui.Dim("поставить заново: tim self-update"))
			return nil
		}
		ui.Println(ui.Label("других копий не нашел"))
	}
	return nil
}

// tidy после согласия оставляет одно окно. Запущенное из другой папки закрывает; open открывает оставшееся.
func tidy(list []update.Copy, t update.Tidy) (open func() error, err error) {
	open = func() error { return nil }
	showCopies(list)
	i := slices.IndexFunc(list, t.Moves)
	if i >= 0 {
		ui.Println(ui.Dim("открытое окно tim закроется и откроется заново"))
	}
	if hint := t.Asks(); hint != "" {
		ui.Println(ui.Dim(hint))
	}
	if !runner.Confirm(t.Question()) {
		return open, nil
	}
	if runner.DryRun {
		for _, c := range t.Drop {
			ui.Println(ui.Dim("dry-run: в Корзину " + paths.Show(c.Path)))
		}
		ui.Println(ui.Dim("dry-run: остался бы " + paths.Show(t.To)))
		return open, nil
	}
	if i >= 0 {
		if !update.CloseWindow(list[i].PID) {
			return open, ui.Errorf("окно tim не закрылось, похоже, спрашивает о несохраненном. Закрой его сам и повтори, ничего не тронуто")
		}
		open = func() error {
			if _, ok := update.Window(t.To); ok {
				return openWindow(t.To)
			}
			return openWindow(t.Keep.Path)
		}
	}
	if err := t.Do(); err != nil {
		return open, ui.Errorf("%v", err)
	}
	ui.Println(ui.Label("осталось одно окно ") + t.Keep.Version + ui.Dim("  "+paths.Show(t.To)))
	return open, nil
}

// reopenOld предлагает перезапустить окно, которое работает еще с прежней версией.
func reopenOld(list []update.Copy) error {
	for _, c := range list {
		if !c.Old || !runner.Confirm("Окно tim обновлено, но открыто еще прежнее. Перезапустить?") || runner.DryRun {
			continue
		}
		if !update.CloseWindow(c.PID) {
			return ui.Errorf("окно не закрылось, похоже, спрашивает о несохраненном. Закрой его сам и открой снова")
		}
		return openWindow(c.Path)
	}
	return nil
}

func openWindow(path string) error {
	if _, err := runner.Output("open", path); err != nil {
		return ui.Errorf("окно не открыть, открой сам: %s", paths.Show(path))
	}
	return nil
}

func showCopies(list []update.Copy) {
	t := report.Table{Columns: []report.Column{{Title: "ОКНО", Style: report.Key}, {Title: "ГДЕ"}, {Title: "ПАПКА", Style: report.Muted}, {Title: ""}}}
	for _, c := range list {
		t.Rows = append(t.Rows, []any{c.Version, c.Place(), paths.Show(c.Path), c.Note()})
	}
	view.Print(report.Report{Blocks: []report.Block{t}})
}
