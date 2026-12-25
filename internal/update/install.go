package update

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/TimurTurdyev/tim/internal/fetch"
	"github.com/TimurTurdyev/tim/internal/paths"
	"github.com/TimurTurdyev/tim/internal/release"
	"github.com/TimurTurdyev/tim/internal/runner"
	"github.com/TimurTurdyev/tim/internal/ui"
)

const (
	archiveLimit = 200 << 20
	stageName    = ".tim-update-"
	translocated = "/AppTranslocation/"
	stageOld     = time.Hour
)

var errNotTim = errors.New("это не tim")

// ready: новое лежит рядом с прежним и уже проверено.
type ready struct {
	Program
	dir, fresh string
}

// Install ставит релиз rel вместо программ list. Пока не готовы все, прежние не тронуты; progress - сколько байт
// скачано из скольких.
func Install(ctx context.Context, rel release.Release, list []Program, progress func(done, total int64)) error {
	sums, err := release.Sums(ctx, rel)
	if err != nil {
		return err
	}
	assets, total := make([]release.Asset, len(list)), int64(0)
	for i, p := range list {
		var ok bool
		if p.Window {
			assets[i], ok = release.WindowAsset(rel.Assets)
		} else {
			assets[i], ok = release.PickAsset(rel.Assets, runtime.GOOS, runtime.GOARCH)
		}
		if !ok {
			return fmt.Errorf("в релизе %s нет архива для %s/%s: %s", rel.Tag, runtime.GOOS, runtime.GOARCH, p.Name())
		}
		if sums[assets[i].Name] == "" {
			return fmt.Errorf("в checksums.txt нет суммы для %s: без проверки не ставлю", assets[i].Name)
		}
		total += assets[i].Size
	}
	var all []*ready
	defer func() {
		for _, r := range all {
			_ = os.RemoveAll(r.dir)
		}
	}()
	before := int64(0)
	for i, p := range list {
		r, err := prepare(p)
		if err != nil {
			return err
		}
		all = append(all, r)
		if err := r.fetch(ctx, rel.Tag, assets[i], sums[assets[i].Name], func(got, _ int64) {
			if progress != nil {
				progress(before+got, total)
			}
		}); err != nil {
			return fmt.Errorf("%s: %w", p.Name(), err)
		}
		before += assets[i].Size
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	for i, r := range all {
		if err := r.swap(); err != nil {
			err = fmt.Errorf("%s не заменить: %w", r.Name(), err)
			if i > 0 {
				err = fmt.Errorf("%s уже %s, а %w", all[0].Name(), rel.Tag, err)
			}
			return err
		}
	}
	return nil
}

// prepare: место под новое в той же папке - переименование между дисками не сработало бы.
func prepare(p Program) (*ready, error) {
	if strings.Contains(p.Path, translocated) {
		return nil, errors.New("macOS запустила окно из временной копии: перенеси tim.app в Программы и открой оттуда")
	}
	at := filepath.Dir(p.Path)
	sweep(at)
	dir, err := os.MkdirTemp(at, stageName)
	if errors.Is(err, fs.ErrPermission) {
		return nil, fmt.Errorf("нет прав менять %s", paths.Show(at))
	}
	if err != nil {
		return nil, err
	}
	return &ready{Program: p, dir: dir}, nil
}

// sweep убирает то, что осталось от прерванной загрузки. Папку с отошедшей прежней программой не трогает.
func sweep(at string) {
	left, _ := filepath.Glob(filepath.Join(at, stageName+"*"))
	for _, dir := range left {
		st, err := os.Lstat(dir)
		if err != nil || !st.IsDir() || time.Since(st.ModTime()) < stageOld {
			continue
		}
		if _, err := os.Lstat(filepath.Join(dir, "old")); errors.Is(err, fs.ErrNotExist) {
			_ = os.RemoveAll(dir)
		}
	}
}

func (r *ready) fetch(ctx context.Context, tag string, a release.Asset, sum string, progress func(got, total int64)) error {
	archive := filepath.Join(r.dir, "archive")
	if _, err := fetch.File(ctx, a.URL, archive, fetch.Options{SHA256: sum, MaxBytes: archiveLimit, Progress: progress}); err != nil {
		return err
	}
	f, err := os.Open(archive)
	if err != nil {
		return err
	}
	defer func() { _ = f.Close() }()
	out := filepath.Join(r.dir, "new")
	if err := os.Mkdir(out, 0o755); err != nil {
		return err
	}
	if err := release.Extract(f, out); err != nil {
		return fmt.Errorf("архив не распаковать: %w", err)
	}
	return r.try(out, tag)
}

// try запускает новую программу: битая, чужая или не для этой машины до замены не доходит.
func (r *ready) try(out, tag string) error {
	if !r.Window {
		r.fresh = filepath.Join(out, "tim")
		got, err := versionOf(r.fresh)
		if err == nil && got != tag {
			err = fmt.Errorf("в архиве %s, а не %s", got, tag)
		}
		if err != nil {
			return fmt.Errorf("новая программа не прошла проверку: %w", err)
		}
		return nil
	}
	r.fresh = filepath.Join(out, "tim.app")
	if p, ok := Window(r.fresh); !ok || p.Version != tag {
		return fmt.Errorf("новая программа не прошла проверку: %w", errNotTim)
	}
	if _, err := runner.OutputWithin(startLimit, "codesign", "--verify", "--strict", r.fresh); err != nil {
		return fmt.Errorf("подпись новой программы не сошлась: %w", err)
	}
	if err := windowStarts(r.fresh, tag); err != nil {
		return fmt.Errorf("новая программа не прошла проверку: %w", err)
	}
	return nil
}

// manual обновляет страницы man, если их ставили вместе с программой. Без них она работает, поэтому сбой не считается.
func (r *ready) manual() {
	at := filepath.Join(filepath.Dir(filepath.Dir(r.Path)), "share", "man", "man1")
	if _, err := os.Stat(filepath.Join(at, "tim.1")); err != nil {
		return
	}
	pages, _ := filepath.Glob(filepath.Join(filepath.Dir(r.fresh), "man", "*.1"))
	for _, page := range pages {
		_ = os.Rename(page, filepath.Join(at, filepath.Base(page)))
	}
}

// swap: файл переименование меняет сразу, а папку поверх папки не положить - прежняя отходит в сторону и
// возвращается, если новая не встала.
func (r *ready) swap() error {
	if !r.Window {
		if err := os.Rename(r.fresh, r.Path); err != nil {
			return err
		}
		r.manual()
		return nil
	}
	old := filepath.Join(r.dir, "old")
	if err := os.Rename(r.Path, old); err != nil {
		return err
	}
	err := os.Rename(r.fresh, r.Path)
	if err == nil {
		return nil
	}
	if back := os.Rename(old, r.Path); back != nil {
		kept := old
		r.dir = "" // прежняя программа осталась там, эту папку не убираем
		return ui.Errorf("%v; прежняя программа лежит в %s", err, kept)
	}
	return err
}
