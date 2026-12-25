package shell

import (
	"context"
	"errors"
	"os"
	"os/signal"
	"path/filepath"
	"slices"
	"syscall"
	"time"

	"github.com/TimurTurdyev/tim/internal/app"
	"github.com/TimurTurdyev/tim/internal/bypass"
	"github.com/TimurTurdyev/tim/internal/paths"
	"github.com/TimurTurdyev/tim/internal/release"
	"github.com/TimurTurdyev/tim/internal/runner"
	"github.com/TimurTurdyev/tim/internal/ui"
	"github.com/TimurTurdyev/tim/internal/update"
)

// selfUpdate ставит последний релиз вместо себя и окна; check - только сказать, есть ли он.
func selfUpdate(current string, check bool) (err error) {
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	if exe, err = filepath.EvalSymlinks(exe); err != nil {
		return err
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	rel, err := release.Latest(ctx)
	if err != nil {
		return ui.Errorf("последний релиз не получен: %v", err)
	}
	if list := update.Copies(); !check {
		if t, ok := update.Plan(list); ok && (runner.Yes || !app.Interactive()) {
			ui.Println(ui.Warn("окно tim стоит не в одном месте") + ui.Dim("  оставить одно: tim self-update --copies"))
		} else if ok {
			open, fail := tidy(list, t)
			if fail != nil {
				return errors.Join(fail, open())
			}
			defer func() { err = errors.Join(err, open()) }()
		}
	}
	self := update.Program{Path: exe, Version: current}
	all := append([]update.Program{self}, update.Windows()...)
	old := update.Stale(all, rel.Tag)
	if len(old) == 0 {
		ui.Println(ui.Label("уже последняя ") + current)
		return nil
	}
	open, locked := update.Allowed(old)
	for _, p := range old {
		ui.Println(ui.Info(p.Name()+": есть "+rel.Tag) + ui.Dim(", сейчас "+p.Version+"  "+paths.Show(p.Path)))
	}
	if check {
		return nil
	}
	for _, p := range locked {
		ui.Println(ui.Warn(p.Name() + " останется прежним: нет прав менять " + paths.Show(p.Path)))
	}
	if len(open) == 0 {
		return ui.Errorf("обновлять нечего")
	}
	if runner.DryRun {
		ui.Println(ui.Dim("dry-run: скачал бы " + rel.Page + " и заменил их"))
		return nil
	}
	updated := time.Now()
	if err := update.Install(ctx, rel, open, progress("tim "+rel.Tag)); err != nil {
		return ui.Errorf("обновление не удалось: %v", err)
	}
	ui.Println(ui.Label("обновлено до ") + rel.Tag)
	if slices.ContainsFunc(open, func(p update.Program) bool { return p.Window }) {
		ui.Println(ui.Dim(`открытое окно перейдет на новую версию после перезапуска: значок tim в строке меню, "Выйти", и открыть снова`))
	}
	if slices.Contains(open, self) {
		bypass.GuardAfterUpdate(updated)
	}
	return nil
}
