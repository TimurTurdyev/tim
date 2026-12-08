package pics

import (
	"context"
	"crypto/rand"
	"errors"
	"io"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"time"

	"golang.org/x/sys/unix"

	"github.com/TimurTurdyev/tim/internal/kit"
)

const (
	oneTime = 30 * time.Second
	tries   = 1000
)

// Total: чем кончилась очередь. Before и After - только по готовым.
type Total struct {
	Done   int   `json:"done"`
	Failed int   `json:"failed"`
	Left   int   `json:"left"` // не дошла очередь
	Before int64 `json:"before"`
	After  int64 `json:"after"`
}

// folder: открытая папка результата. Все пишется через нее, а не по пути: подмена пути записи не уведет.
type folder struct {
	up   *os.Root // папка, где она лежит
	root *os.Root
	dir  *os.File
	made bool
}

// fatal: дальше писать некуда, очередь кончается.
type fatal struct{ error }

// Stopped: очередь остановил человек.
func Stopped(err error) bool { return errors.Is(err, errStopped) }

// Run сжимает картинки по одной. tell узнает о каждой перемене; готовые файлы остаются и после отмены.
func (p *Plan) Run(ctx context.Context, opt map[string]string, tell func(i int, one Picture)) error {
	if ctx.Err() != nil {
		return errStopped
	}
	p.Rename(opt["to"])
	out, err := p.openOut()
	if err != nil {
		return err
	}
	defer func() {
		if out.made && p.Total().Done == 0 && out.drop(filepath.Base(p.Out), p.out) == nil {
			p.out = nil
		}
		out.close()
	}()
	taken := maps.Clone(p.names)
	for i := range p.Pictures {
		taken[fold(p.Pictures[i].Name)] = true
	}
	for i := range p.Pictures {
		one := &p.Pictures[i]
		if one.State != Wait {
			continue
		}
		one.State = Work
		tell(i, *one)
		err := one.squeeze(ctx, opt, out, taken)
		stop, end := errors.AsType[fatal](err)
		switch {
		case errors.Is(err, errStopped):
			one.State = Wait
		case err != nil:
			one.State, one.Error, one.Name = Failed, err.Error(), ""
		default:
			one.State = Done
		}
		tell(i, *one)
		if errors.Is(err, errStopped) {
			return errStopped
		}
		if end {
			return stop.error
		}
	}
	return nil
}

func (p *Plan) Total() Total {
	var t Total
	for _, one := range p.Pictures {
		switch one.State {
		case Done:
			t.Done++
			t.Before += one.Before
			t.After += one.After
		case Failed:
			t.Failed++
		default:
			t.Left++
		}
	}
	return t
}

func (p *Plan) openOut() (*folder, error) {
	lost := func(err error) error {
		return errors.New("папка результата не открывается: " + reason(err))
	}
	swapped := errors.New("папку результата подменили: выбери ее заново")
	up, err := os.OpenRoot(filepath.Dir(p.Out))
	if err != nil {
		return nil, lost(err)
	}
	f := &folder{up: up}
	fail := func(err error) (*folder, error) { f.close(); return nil, err }
	if now, err := up.Stat("."); err != nil || !os.SameFile(now, p.up) {
		return fail(swapped)
	}
	if p.out == nil {
		err := up.Mkdir(filepath.Base(p.Out), 0o755)
		for n := 2; p.auto != "" && errors.Is(err, fs.ErrExist) && n < tries; n++ {
			next := numbered(p.auto, n)
			if err = up.Mkdir(filepath.Base(next), 0o755); err == nil {
				p.Out = next
			}
		}
		if err != nil {
			return fail(errors.New("папка результата не создается: " + reason(err)))
		}
		f.made = true
	}
	name := filepath.Base(p.Out)
	st, err := up.Lstat(name)
	if err != nil {
		return fail(lost(err))
	}
	if !st.IsDir() || p.out != nil && !os.SameFile(st, p.out) {
		return fail(swapped)
	}
	if f.root, err = up.OpenRoot(name); err != nil {
		return fail(lost(err))
	}
	if f.dir, err = f.root.Open("."); err != nil {
		return fail(lost(err))
	}
	if now, err := f.dir.Stat(); err != nil || !os.SameFile(now, st) {
		return fail(swapped)
	}
	p.out = st
	return f, nil
}

// drop убирает свою пустую папку. На ее месте уже может быть чужое, а файлы и непустую папку rmdir не трогает.
func (f *folder) drop(name string, mine fs.FileInfo) error {
	if st, err := f.up.Lstat(name); err != nil || !os.SameFile(st, mine) {
		return errors.New("на месте папки результата уже другое")
	}
	up, err := f.up.Open(".")
	if err != nil {
		return err
	}
	defer func() { _ = up.Close() }()
	return unix.Unlinkat(int(up.Fd()), name, unix.AT_REMOVEDIR)
}

func (f *folder) close() {
	if f.dir != nil {
		_ = f.dir.Close()
	}
	if f.root != nil {
		_ = f.root.Close()
	}
	_ = f.up.Close()
}

func (one *Picture) squeeze(ctx context.Context, opt map[string]string, out *folder, taken map[string]bool) error {
	data, err := one.read()
	if err != nil {
		return err
	}
	r := kit.Run(ctx, kit.Request{Tool: "image", Opt: opt, Name: one.base, File: data, Whole: true, Time: oneTime})
	switch {
	case ctx.Err() != nil:
		return errStopped
	case r.Fault != nil:
		return errors.New(r.Fault.Quiet())
	case r.File == nil || len(r.Shots) != 2:
		return errors.New("результата нет")
	}
	name, err := out.put(ctx, one, one.ext(opt["to"]), r.File.Data, taken)
	if err != nil {
		return err
	}
	for _, n := range r.Notes {
		one.Notes = append(one.Notes, n.Quiet())
	}
	one.Name, one.After, one.Width, one.Height = name, int64(len(r.File.Data)), r.Shots[1].Width, r.Shots[1].Height
	return nil
}

func (one *Picture) read() ([]byte, error) {
	f, err := one.open()
	if err != nil {
		return nil, err
	}
	defer func() { _ = f.Close() }()
	b, err := io.ReadAll(io.LimitReader(f, kit.MaxPhoto+1))
	if err != nil {
		return nil, errors.New("не прочиталась до конца: " + reason(err))
	}
	return b, nil
}

// put дописывает файл под временным именем и только потом дает ему настоящее, если оно свободно.
func (f *folder) put(ctx context.Context, one *Picture, ext string, data []byte, taken map[string]bool) (string, error) {
	temp := ".tim-" + rand.Text() + ".part"
	w, err := f.root.OpenFile(temp, os.O_WRONLY|os.O_CREATE|os.O_EXCL, one.info.Mode().Perm()&0o666|0o600)
	if err != nil {
		return "", fatal{errors.New("в папку результата не пишется: " + reason(err))}
	}
	defer func() { _ = f.root.Remove(temp) }() // после переименования такого имени уже нет
	_, err = w.Write(data)
	if err = errors.Join(err, w.Close()); err != nil {
		full := errors.Is(err, unix.ENOSPC) || errors.Is(err, unix.EDQUOT)
		err = errors.New("не записалась: " + reason(err))
		if full {
			return "", fatal{err}
		}
		return "", err
	}
	name := one.Name
	for range tries {
		if ctx.Err() != nil {
			return "", errStopped
		}
		err = f.name(temp, name)
		if !errors.Is(err, fs.ErrExist) {
			break
		}
		name = free(one.base, ext, taken)
	}
	if err != nil {
		return "", fatal{errors.New("файл не получил имени: " + reason(err))}
	}
	return name, nil
}

// name переименовывает, только если имя свободно. Где система так не умеет, то же дает жесткая ссылка.
func (f *folder) name(temp, name string) error {
	err := renameNew(int(f.dir.Fd()), temp, name)
	if errors.Is(err, unix.ENOTSUP) || errors.Is(err, unix.EINVAL) || errors.Is(err, unix.ENOSYS) {
		err = f.root.Link(temp, name)
	}
	return err
}

// reason: причина словами, без пути.
func reason(err error) string {
	switch {
	case errors.Is(err, fs.ErrPermission):
		return "нет прав"
	case errors.Is(err, unix.ENOSPC), errors.Is(err, unix.EDQUOT):
		return "кончилось место"
	case errors.Is(err, unix.EROFS):
		return "диск только для чтения"
	case errors.Is(err, fs.ErrNotExist):
		return "на прежнем месте ничего нет"
	case errors.Is(err, unix.ELOOP):
		return "на этом месте ссылка"
	case errors.Is(err, unix.ENOTSUP), errors.Is(err, unix.EPERM):
		return "диск не умеет создавать файлы без риска перезаписи"
	}
	if e, ok := errors.AsType[*fs.PathError](err); ok {
		return e.Err.Error()
	}
	return err.Error()
}

// Folder: последняя часть пути папки результата.
func (p *Plan) Folder() string { return filepath.Base(p.Out) }
