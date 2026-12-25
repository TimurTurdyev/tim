package update

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"github.com/TimurTurdyev/tim/internal/paths"
	"github.com/TimurTurdyev/tim/internal/trash"
	"github.com/TimurTurdyev/tim/internal/ui"
)

// Do оставляет одно окно. Пока остающееся не проверено запуском, остальные не тронуты; прежние уходят в Корзину.
func (t Tidy) Do() error {
	at := filepath.Dir(t.To)
	if err := os.MkdirAll(at, 0o755); err != nil {
		return err
	}
	r, err := prepare(Program{Path: t.To, Window: true})
	if err != nil {
		return err
	}
	defer func() { _ = os.RemoveAll(r.dir) }()
	out := at
	if t.Keep.Path != t.To {
		// Копия, а не переименование: метка "скачано из интернета" в новые файлы не переходит.
		out = filepath.Join(r.dir, "new")
		if err := os.CopyFS(filepath.Join(out, windowName), os.DirFS(t.Keep.Path)); err != nil {
			return fmt.Errorf("окно не скопировать: %w", err)
		}
	}
	if err := r.try(out, t.Keep.Version); err != nil {
		return fmt.Errorf("%s: %w; ничего не тронуто", paths.Show(t.Keep.Path), err)
	}
	var fails []error
	for _, c := range t.Drop {
		if err := discard(c.Path); err != nil {
			fails = append(fails, err)
		}
	}
	if t.Keep.Path != t.To {
		if exists(t.To) {
			return errors.Join(append(fails, fmt.Errorf("место %s занято, окно осталось в %s", paths.Show(t.To), paths.Show(t.Keep.Path)))...)
		}
		if err := os.Rename(r.fresh, t.To); err != nil {
			return errors.Join(append(fails, err)...)
		}
		if !t.Keep.Temporary() {
			if err := discard(t.Keep.Path); err != nil {
				fails = append(fails, err)
			}
		}
	}
	return errors.Join(fails...)
}

// discard уносит в Корзину только окно tim: с тех пор, как его нашли, на том же месте могло встать другое.
func discard(path string) error {
	if !exists(path) {
		return nil
	}
	if _, ok := Window(path); !ok {
		return fmt.Errorf("%s - уже не tim, не трогаю", paths.Show(path))
	}
	if err := trash.Move(path); err != nil {
		return fmt.Errorf("%s не убрать, сделай это в Finder: %w", paths.Show(path), err)
	}
	return nil
}

// Question: что будет, одним вопросом.
func (t Tidy) Question() string {
	if len(t.Drop) == 0 {
		return "Перенести tim " + t.Keep.Version + " в Программы" + t.home() + "?"
	}
	return "Оставить tim " + t.Keep.Version + " в Программах" + t.home() + ", а " + ui.Count(len(t.Drop), "копию", "копии", "копий") + " убрать в Корзину?"
}

// Outcome: то же утверждением, для окна.
func (t Tidy) Outcome() string {
	if len(t.Drop) == 0 {
		return "tim " + t.Keep.Version + " переедет в Программы" + t.home()
	}
	return "Останется tim " + t.Keep.Version + " в Программах" + t.home() + ", в Корзину: " + ui.Count(len(t.Drop), "копия", "копии", "копий")
}

// Asks: macOS может спросить доступ к папке, из которой уйдет копия.
func (t Tidy) Asks() string {
	for _, c := range append([]Copy{t.Keep}, t.Drop...) {
		if word, _ := guarded(filepath.Dir(c.Path)); word != "" {
			return "macOS может спросить доступ к папке \"" + word + "\": разреши, иначе копия останется там"
		}
	}
	return ""
}

func (t Tidy) home() string {
	if filepath.Dir(t.To) == shared {
		return ""
	}
	return inHome
}
