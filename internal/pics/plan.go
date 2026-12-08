// Package pics сжимает много картинок подряд: план с именами, очередь по одной и запись в отдельную папку, где ничего
// чужого не перезаписывается.
package pics

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	"golang.org/x/sys/unix"
	"golang.org/x/text/unicode/norm"

	"github.com/TimurTurdyev/tim/internal/kit"
)

const (
	// Most: сколько картинок в одной очереди.
	Most     = 500
	seenMost = 100_000 // сколько имен просматривается, чтобы их найти
	suffix   = "-сжато"
	longName = 200 // байт: у имени до 255, нужно место для номера и расширения
)

var (
	// readable: что читает kit; unread - картинки, которые он не читает, и об этом надо сказать.
	readable = []string{".png", ".jpg", ".jpeg", ".webp", ".gif", ".bmp", ".tif", ".tiff"}
	unread   = []string{".heic", ".heif", ".avif", ".jxl", ".svg", ".psd", ".dng", ".cr2", ".cr3", ".nef", ".arw"}

	errStopped = errors.New("остановлено")
)

type State string

const (
	Wait   State = "wait"
	Work   State = "work"
	Done   State = "done"
	Failed State = "failed"
)

// Picture: одна картинка очереди.
type Picture struct {
	Show   string   `json:"show"` // путь от выбранной папки или имя файла
	Name   string   `json:"name"` // имя результата
	Before int64    `json:"before"`
	After  int64    `json:"after,omitempty"`
	Width  int      `json:"width,omitempty"`
	Height int      `json:"height,omitempty"`
	State  State    `json:"state"`
	Error  string   `json:"error,omitempty"`
	Notes  []string `json:"notes,omitempty"`

	path string
	info fs.FileInfo
	base string // имя результата без номера и расширения
	kind string
}

// Plan: что будет сжато и куда ляжет. Составление плана на диск ничего не пишет.
type Plan struct {
	Pictures []Picture `json:"pictures"`
	Out      string    `json:"out"`
	Links    int       `json:"links,omitempty"`  // ссылки: по ним tim не ходит
	Old      []string  `json:"old,omitempty"`    // папки прежних результатов, пропущены
	Closed   int       `json:"closed,omitempty"` // папки, которые не прочитались

	auto   string // имя папки результата, которое придумал tim: занятое получает номер
	seen   int
	known  map[string]bool // уже взятые пути
	chosen []fs.FileInfo   // папки, где лежит выбранное: результат туда не кладется
	up     fs.FileInfo     // папка, где лежит папка результата
	out    fs.FileInfo     // папка результата, если она уже есть
	names  map[string]bool // занятые имена результата, без учета регистра
}

// New раскладывает файлы и папки в очередь. out - папка результата, пусто - новая рядом с выбранным.
func New(ctx context.Context, from []string, out, to string) (*Plan, error) {
	if len(from) == 0 {
		return nil, errors.New("нужна папка или файлы")
	}
	p := &Plan{known: map[string]bool{}, names: map[string]bool{}}
	paths := make([]string, len(from))
	for i, v := range from {
		full, err := filepath.Abs(v)
		if err != nil {
			return nil, errors.New("путь не понять: нет текущей папки")
		}
		paths[i] = full
	}
	if err := p.place(paths[0], out); err != nil {
		return nil, err
	}
	for _, path := range paths {
		if err := p.take(ctx, path); err != nil {
			return nil, err
		}
	}
	if p.out != nil && slices.ContainsFunc(p.chosen, func(dir fs.FileInfo) bool { return os.SameFile(dir, p.out) }) {
		return nil, errors.New("результат кладется в отдельную папку, а не туда, где лежат исходные")
	}
	if len(p.Pictures) == 0 {
		return nil, errors.New("картинок здесь нет: подходят PNG, JPEG, WebP, GIF, BMP и TIFF")
	}
	p.Rename(to)
	return p, nil
}

// place выбирает папку результата и читает имена, которые в ней уже есть.
func (p *Plan) place(first, out string) error {
	if out == "" {
		st, err := os.Lstat(first)
		if err != nil {
			return missing(first, err)
		}
		if filepath.Dir(first) == first {
			return errors.New("весь диск сразу не берется: выбери папку")
		}
		base := filepath.Join(filepath.Dir(first), "картинки"+suffix)
		if st.IsDir() {
			base = first + suffix
		}
		base, err = p.settle(base)
		if err != nil {
			return err
		}
		p.auto, p.Out = base, base
		for n := 2; ; n++ {
			if _, err := os.Lstat(p.Out); errors.Is(err, fs.ErrNotExist) || n > Most {
				return nil
			}
			p.Out = numbered(base, n)
		}
	}
	full, err := filepath.Abs(out)
	if err != nil {
		return errors.New("путь не понять: нет текущей папки")
	}
	if full, err = p.settle(full); err != nil {
		return err
	}
	p.Out = full
	st, err := os.Lstat(full)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return nil
	case err != nil:
		return errors.New("папка результата не открывается: " + reason(err))
	case st.Mode()&fs.ModeSymlink != 0:
		return errors.New("папка результата - ссылка: назови настоящую папку")
	case !st.IsDir():
		return errors.New("на месте папки результата лежит файл")
	}
	p.out = st
	list, err := os.ReadDir(full)
	if err != nil {
		return errors.New("папка результата не читается: " + reason(err))
	}
	for _, e := range list {
		p.names[fold(e.Name())] = true
	}
	return nil
}

// settle разворачивает ссылки на пути к папке результата: в плане стоит настоящее место, и дальше подменить его нельзя.
func (p *Plan) settle(path string) (string, error) {
	dir, err := filepath.EvalSymlinks(filepath.Dir(path))
	if err == nil {
		p.up, err = os.Stat(dir)
	}
	if err != nil || !p.up.IsDir() {
		return "", errors.New("папку результата негде создать: нет папки, в которой она должна лежать")
	}
	return filepath.Join(dir, filepath.Base(path)), nil
}

func (p *Plan) take(ctx context.Context, path string) error {
	st, err := os.Lstat(path)
	if err != nil {
		return missing(path, err)
	}
	if st.Mode()&fs.ModeSymlink != 0 {
		return fmt.Errorf("%q - ссылка: назови сам файл или папку", filepath.Base(path))
	}
	if !st.IsDir() {
		if dir, err := os.Stat(filepath.Dir(path)); err == nil {
			p.chosen = append(p.chosen, dir)
		}
		return p.add(path, filepath.Base(path), st)
	}
	p.chosen = append(p.chosen, st)
	return filepath.WalkDir(path, func(at string, e fs.DirEntry, err error) error {
		if ctx.Err() != nil {
			return errStopped
		}
		if p.seen++; p.seen > seenMost {
			return errors.New("в папке слишком много файлов: выбери папку поменьше")
		}
		if err != nil {
			if at == path {
				return errors.New("папка не читается: " + reason(err))
			}
			p.Closed++
			return nil
		}
		return p.meet(path, at, e)
	})
}

// meet: что делать с тем, что встретилось внутри папки.
func (p *Plan) meet(root, at string, e fs.DirEntry) error {
	name, ext := e.Name(), strings.ToLower(filepath.Ext(e.Name()))
	picture := slices.Contains(readable, ext)
	switch {
	case at == root:
		return nil
	case e.IsDir():
		if strings.HasPrefix(name, ".") {
			return fs.SkipDir
		}
		st, err := e.Info()
		if err != nil {
			p.Closed++
			return fs.SkipDir
		}
		if p.out != nil && os.SameFile(st, p.out) || ours(name) {
			p.Old = append(p.Old, relative(root, at))
			return fs.SkipDir
		}
		return nil
	case strings.HasPrefix(name, "."):
		return nil
	case e.Type()&fs.ModeSymlink != 0:
		if picture || slices.Contains(unread, ext) || ext == "" {
			p.Links++
		}
		return nil
	case !picture && !slices.Contains(unread, ext):
		return nil
	}
	st, err := e.Info()
	if err != nil {
		return nil // файл убрали, пока папка читалась
	}
	return p.add(at, relative(root, at), st)
}

func (p *Plan) add(path, show string, st fs.FileInfo) error {
	if p.known[path] {
		return nil
	}
	p.known[path] = true
	if len(p.Pictures) == Most {
		return fmt.Errorf("картинок больше %d: возьми папку поменьше или раздели на части", Most)
	}
	one := Picture{Show: show, Before: st.Size(), State: Wait, path: path, info: st}
	one.base = strings.TrimSuffix(filepath.Base(path), filepath.Ext(path))
	if one.base == "" {
		one.base = "image"
	}
	for len(one.base) > longName {
		_, n := utf8.DecodeLastRuneInString(one.base)
		one.base = one.base[:len(one.base)-n]
	}
	if err := one.look(); err != nil {
		one.State, one.Error = Failed, err.Error()
	}
	p.Pictures = append(p.Pictures, one)
	return nil
}

func (one *Picture) look() error {
	ext := strings.ToLower(filepath.Ext(one.path))
	if slices.Contains(unread, ext) {
		return errors.New(strings.ToUpper(ext[1:]) + " не читается, нужен JPEG или PNG")
	}
	f, err := one.open()
	if err != nil {
		return err
	}
	defer func() { _ = f.Close() }()
	one.kind, err = kit.Look(f, one.Before)
	return err
}

// open открывает ровно тот файл, что попал в план: ссылка или подмена на его месте - отказ.
func (one *Picture) open() (*os.File, error) {
	if !one.info.Mode().IsRegular() {
		return nil, errors.New("это не обычный файл")
	}
	f, err := os.OpenFile(one.path, os.O_RDONLY|unix.O_NOFOLLOW|unix.O_NONBLOCK, 0)
	if err != nil {
		return nil, errors.New("не открывается: " + reason(err))
	}
	if st, err := f.Stat(); err != nil || !os.SameFile(st, one.info) {
		_ = f.Close()
		return nil, errors.New("файл подменили, пока он ждал очереди")
	}
	return f, nil
}

// Rename заново раздает имена под формат to. Порядок картинок один и тот же, поэтому и номера повторяются.
func (p *Plan) Rename(to string) {
	taken := map[string]bool{}
	for k := range p.names {
		taken[k] = true
	}
	for _, one := range p.Pictures {
		if one.State == Done {
			taken[fold(one.Name)] = true
		}
	}
	for i := range p.Pictures {
		one := &p.Pictures[i]
		if one.State != Done {
			one.Name = ""
		}
		if one.State == Wait {
			one.Name = free(one.base, one.ext(to), taken)
		}
	}
}

func (one *Picture) ext(to string) string {
	if to == "" || to == "same" {
		to = one.kind
	}
	return "." + kit.Ext(to)
}

// free: первое свободное имя; найденное сразу считается занятым.
func free(base, ext string, taken map[string]bool) string {
	for n := 1; ; n++ {
		name := numbered(base, n) + ext
		if key := fold(name); !taken[key] {
			taken[key] = true
			return name
		}
	}
}

func numbered(base string, n int) string {
	if n < 2 {
		return base
	}
	return base + " " + strconv.Itoa(n)
}

// fold: на диске Mac "Фото.jpg" и "фото.jpg" - одно имя, как и две записи буквы "й".
func fold(name string) string { return strings.ToLower(norm.NFC.String(name)) }

// ours: папка, которую tim сам назвал в прошлый раз.
func ours(name string) bool {
	name = norm.NFC.String(name)
	if base, n, ok := cutLast(name, " "); ok {
		if _, err := strconv.Atoi(n); err == nil {
			name = base
		}
	}
	return strings.HasSuffix(name, suffix)
}

func cutLast(s, sep string) (string, string, bool) {
	i := strings.LastIndex(s, sep)
	if i < 0 {
		return s, "", false
	}
	return s[:i], s[i+len(sep):], true
}

func relative(root, path string) string {
	if rel, err := filepath.Rel(root, path); err == nil {
		return rel
	}
	return filepath.Base(path)
}

func missing(path string, err error) error {
	if errors.Is(err, fs.ErrNotExist) {
		return fmt.Errorf("%q нет на диске", filepath.Base(path))
	}
	return fmt.Errorf("%q не открывается: %s", filepath.Base(path), reason(err))
}
