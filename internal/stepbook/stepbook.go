// Package stepbook: сохраненные цепочки инструментов. Файл один у окна и терминала, лежит рядом с config.toml.
package stepbook

import (
	"crypto/rand"
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"unicode"
	"unicode/utf8"

	"github.com/TimurTurdyev/tim/internal/config"
	"github.com/TimurTurdyev/tim/internal/kit"
	"github.com/TimurTurdyev/tim/internal/runner"
)

const (
	schema  = "tim.tool-recipes/1"
	maxFile = 4 << 20
	most    = 200
	maxName = 60
)

var (
	// ErrStale: рецепт за это время изменили, удалили или создали заново.
	ErrStale = errors.New("рецепт уже изменен или удален в другом месте: открой его заново")
	ErrBusy  = errors.New("рецепт с таким именем уже есть")
	ErrNone  = errors.New("такого рецепта нет")

	errFile = errors.New("файл рецептов не разобрать, он оставлен как есть: проверь tool-recipes.json рядом с config.toml")
	errRoot = errors.New("под sudo рецепты не меняются: файл достался бы root")
)

// Recipe: имя и шаги. Rev новая при каждой записи, поэтому старая копия не совпадет и с заново созданным рецептом.
type Recipe struct {
	Name   string     `json:"name"`
	Rev    string     `json:"rev"`
	Steps  []kit.Step `json:"steps"`
	Broken string     `json:"broken,omitempty"` // почему его не выполнить; в файл не пишется

	raw json.RawMessage
}

type file struct {
	Schema  string            `json:"schema"`
	Recipes []json.RawMessage `json:"recipes"`
}

// Path: где лежат рецепты.
func Path() string { return filepath.Join(filepath.Dir(config.Path()), "tool-recipes.json") }

// List: рецепты по алфавиту.
func List() ([]Recipe, error) {
	list, err := load()
	slices.SortStableFunc(list, func(a, b Recipe) int { return strings.Compare(strings.ToLower(a.Name), strings.ToLower(b.Name)) })
	return list, err
}

// Find: рецепт по имени, регистр не важен.
func Find(name string) (Recipe, error) {
	list, err := load()
	if err != nil {
		return Recipe{}, err
	}
	if i := index(list, name); i >= 0 {
		return list[i], nil
	}
	return Recipe{}, ErrNone
}

// Save записывает рецепт. rev пустая - только новый; иначе заменяется именно та версия.
func Save(name string, steps []kit.Step, rev string) (Recipe, error) {
	name = strings.TrimSpace(name)
	if err := checkName(name); err != nil {
		return Recipe{}, err
	}
	steps, err := kit.CheckSteps(steps)
	if err != nil {
		return Recipe{}, err
	}
	r := Recipe{Name: name, Rev: rand.Text(), Steps: steps}
	if r.raw, err = json.Marshal(r); err != nil {
		return Recipe{}, err
	}
	if len(r.raw) > kit.MaxStepsBytes {
		return Recipe{}, errors.New("рецепт больше 64 КБ")
	}
	return r, change(func(list []Recipe) ([]Recipe, error) {
		i := index(list, name)
		switch {
		case i < 0 && rev != "":
			return nil, ErrStale
		case i < 0 && len(list) >= most:
			return nil, errors.New("рецептов уже 200: убери лишние")
		case i < 0:
			return append(list, r), nil
		case rev == "":
			return nil, ErrBusy
		case list[i].Rev != rev:
			return nil, ErrStale
		}
		list[i] = r
		return list, nil
	})
}

// Check: пройдет ли Save с этой версией, без записи.
func Check(name, rev string) error {
	r, err := Find(name)
	switch {
	case errors.Is(err, ErrNone) && rev == "":
		return nil
	case errors.Is(err, ErrNone) || err == nil && rev != "" && r.Rev != rev:
		return ErrStale
	case err == nil && rev == "":
		return ErrBusy
	}
	return err
}

// Delete убирает именно ту версию, которую видели.
func Delete(name, rev string) error {
	return change(func(list []Recipe) ([]Recipe, error) {
		i := index(list, name)
		if i < 0 || list[i].Rev != rev {
			return nil, ErrStale
		}
		return slices.Delete(list, i, i+1), nil
	})
}

func index(list []Recipe, name string) int {
	name = strings.TrimSpace(name)
	return slices.IndexFunc(list, func(r Recipe) bool { return strings.EqualFold(r.Name, name) })
}

func checkName(s string) error {
	if s == "" {
		return errors.New("у рецепта нет имени")
	}
	if utf8.RuneCountInString(s) > maxName {
		return errors.New("имя рецепта длиннее 60 символов")
	}
	for i, r := range s {
		if !unicode.IsLetter(r) && !unicode.IsDigit(r) && (i == 0 || !strings.ContainsRune(" -_.", r)) {
			return errors.New("в имени рецепта - буквы, цифры, пробел, точка, - и _, первой буква или цифра")
		}
	}
	return nil
}

func load() ([]Recipe, error) {
	st, err := os.Stat(Path())
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil || !st.Mode().IsRegular() || st.Size() > maxFile {
		return nil, errFile
	}
	data, err := os.ReadFile(Path())
	if err != nil {
		return nil, errFile
	}
	var f file
	if kit.StrictJSON(data, &f) != nil || f.Schema != schema {
		return nil, errFile
	}
	list := make([]Recipe, len(f.Recipes))
	for i, raw := range f.Recipes {
		one, err := read(raw)
		if err != nil || index(list[:i], one.Name) >= 0 {
			return nil, errFile // при двух одинаковых именах непонятно, какой рецепт править
		}
		list[i] = one
	}
	return list, nil
}

// read: рецепт с незнакомым шагом или полем виден, но не выполняется, а в файле остается как был.
func read(raw json.RawMessage) (Recipe, error) {
	var head struct{ Name, Rev string }
	if json.Unmarshal(raw, &head) != nil || checkName(head.Name) != nil || head.Rev == "" {
		return Recipe{}, errFile
	}
	r := Recipe{}
	bad := kit.StrictJSON(raw, &r)
	if bad == nil {
		r.Steps, bad = kit.CheckSteps(r.Steps)
	}
	if bad != nil || r.Broken != "" || len(raw) > kit.MaxStepsBytes {
		return Recipe{Name: head.Name, Rev: head.Rev, Broken: "рецепт записан другой версией tim или поврежден", raw: raw}, nil
	}
	r.raw = raw
	return r, nil
}

// change читает, правит и пишет под замком: независимые правки двух программ не теряются.
func change(edit func([]Recipe) ([]Recipe, error)) error {
	if os.Geteuid() == 0 && os.Getenv("SUDO_USER") != "" {
		return errRoot
	}
	path := Path()
	if real, err := filepath.EvalSymlinks(path); err == nil {
		path = real // файл настроек часто ссылка в папку с dotfiles
	}
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return errors.New("папку настроек не создать")
	}
	lock, err := os.OpenFile(filepath.Join(dir, ".tool-recipes.lock"), os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return errors.New("файл рецептов не занять: нет прав на папку настроек")
	}
	defer func() { _ = lock.Close() }()
	if err := syscall.Flock(int(lock.Fd()), syscall.LOCK_EX); err != nil {
		return errors.New("файл рецептов не занять")
	}
	list, err := load()
	if err != nil {
		return err
	}
	if list, err = edit(list); err != nil {
		return err
	}
	f := file{Schema: schema, Recipes: make([]json.RawMessage, len(list))}
	for i, r := range list {
		f.Recipes[i] = r.raw
	}
	data, err := json.MarshalIndent(f, "", "  ")
	if err != nil {
		return err
	}
	data = append(data, '\n')
	if len(data) > maxFile {
		return errors.New("файл рецептов больше 4 МБ: убери лишние")
	}
	if err := runner.WriteAtomic(path, data, 0o600); err != nil {
		return errors.New("рецепты не записаны, прежний файл цел")
	}
	return nil
}
