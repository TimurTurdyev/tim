package safefile

import (
	"bytes"
	"crypto/rand"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"

	"golang.org/x/sys/unix"

	"github.com/TimurTurdyev/tim/internal/paths"
	"github.com/TimurTurdyev/tim/internal/runner"
	"github.com/TimurTurdyev/tim/internal/shellq"
)

// plainPath: путь, который оболочка поймет без кавычек.
var plainPath = regexp.MustCompile(`^[A-Za-z0-9~/._-]+$`)

// BeforeSwap: место, где проверка подменяет файл под рукой.
var BeforeSwap = func() {}

// Done: где копия прежнего файла и команда, которая ее вернет. Пусто, если запись не состоялась: возвращать нечего, а
// команда затерла бы чужую правку.
type Done struct {
	Backup  string `json:"backup"`
	Restore string `json:"restore"`
}

// Change: что записать вместо прежнего. Code - от File.Code.
type Change struct {
	Old  File
	Next []byte
	Code string
}

// Apply записывает правку, если файл все еще тот, для которого показан code. again строит ее заново по файлу на диске.
func (p Place) Apply(code string, again func() (Change, error)) (Done, error) {
	if runner.DryRun {
		_, err := confirm(code, again)
		return Done{}, err
	}
	release, err := p.Hold()
	if errors.Is(err, os.ErrNotExist) {
		if err = os.MkdirAll(filepath.Dir(p.Path), 0o755); err == nil {
			release, err = p.Hold()
		}
	}
	if err != nil {
		return Done{}, err
	}
	defer release()
	c, err := confirm(code, again)
	if err != nil {
		return Done{}, err
	}
	if c.Old.absent {
		if err := p.create(c.Next); err != nil {
			return Done{}, err
		}
		return Done{Restore: "rm " + short(p.Path)}, nil
	}
	dir, err := openStore(p.Store)
	if err != nil {
		return Done{}, fmt.Errorf("копию положить некуда, файл не тронут: %w", err)
	}
	defer dir.close()
	copied, err := dir.backup(c.Old)
	if err != nil {
		return Done{}, fmt.Errorf("копия не записалась, файл не тронут: %w", err)
	}
	if err := c.write(); err != nil {
		return Done{}, err
	}
	return Done{Backup: copied, Restore: "cp " + short(copied) + " " + short(p.Path)}, nil
}

// short: путь для терминала через ~, если его не надо брать в кавычки.
func short(path string) string {
	if s := paths.Show(path); plainPath.MatchString(s) {
		return s
	}
	return shellq.Quote(path)
}

func confirm(code string, again func() (Change, error)) (Change, error) {
	c, err := again()
	if err == nil && (code == "" || c.Code != code) {
		err = ErrChanged
	}
	return c, err
}

func fill(out *os.File, data []byte) error {
	_, err := out.Write(data)
	if err == nil {
		err = out.Sync()
	}
	return errors.Join(err, out.Close())
}

// write меняет новый файл местами со старым и смотрит, что именно вытеснил: чужая правка, успевшая между проверкой и
// записью, возвращается на место.
func (c Change) write() error {
	p := c.Old.place
	dir, err := unix.Open(filepath.Dir(p.Path), unix.O_RDONLY|unix.O_DIRECTORY|unix.O_NOFOLLOW|unix.O_CLOEXEC, 0)
	if err != nil {
		return err
	}
	defer func() { _ = unix.Close(dir) }()
	base := filepath.Base(p.Path)
	now, err := p.at(dir, base)
	if err != nil {
		return err
	}
	if !now.same(c.Old) {
		return ErrChanged
	}
	tmp := "." + base + "-tim-" + rand.Text()[:10]
	if err := c.twin(dir, base, tmp); err != nil {
		return fmt.Errorf("%s не тронут: %w", p.Name, err)
	}
	BeforeSwap()
	if err := swap(dir, tmp, base); err != nil {
		_ = unix.Unlinkat(dir, tmp, 0)
		return fmt.Errorf("%s не тронут, этот диск не меняет файлы местами, правь руками: %w", p.Name, err)
	}
	out, err := p.at(dir, tmp)
	if err != nil || !out.same(c.Old) {
		if err := swap(dir, tmp, base); err != nil {
			return fmt.Errorf("файл изменился во время записи, чужая версия осталась в %s: %w", filepath.Join(filepath.Dir(p.Name), tmp), err)
		}
		if mine, err := p.at(dir, tmp); err == nil && bytes.Equal(mine.Data, c.Next) {
			_ = unix.Unlinkat(dir, tmp, 0)
		}
		return ErrChanged
	}
	_ = unix.Unlinkat(dir, tmp, 0)
	_ = unix.Fsync(dir)
	return nil
}

// twin: рядом лежит новое содержимое с правами и атрибутами прежнего файла. Не вышло - убирает только созданное собой.
func (c Change) twin(dir int, base, tmp string) (err error) {
	src, err := unix.Openat(dir, base, unix.O_RDONLY|unix.O_NOFOLLOW|unix.O_NONBLOCK|unix.O_CLOEXEC, 0)
	if err != nil {
		return err
	}
	defer func() { _ = unix.Close(src) }()
	out, err := empty(src, dir, tmp)
	if err != nil {
		return err
	}
	defer func() {
		if err != nil {
			_ = unix.Unlinkat(dir, tmp, 0)
		}
	}()
	if err := fill(os.NewFile(uintptr(out), tmp), c.Next); err != nil {
		return err
	}
	made, err := c.Old.place.at(dir, tmp)
	switch {
	case err != nil:
		return err
	case !bytes.Equal(made.Data, c.Next):
		return errors.New("новый файл читается не так, как записан")
	case made.stat.Mode != c.Old.stat.Mode || made.stat.Uid != c.Old.stat.Uid || made.stat.Gid != c.Old.stat.Gid:
		return errors.New("права файла не удалось повторить")
	}
	return nil
}

func (p Place) at(dir int, name string) (File, error) {
	fd, err := unix.Openat(dir, name, unix.O_RDONLY|unix.O_NOFOLLOW|unix.O_NONBLOCK|unix.O_CLOEXEC, 0)
	if err != nil {
		return File{place: p}, err
	}
	in := os.NewFile(uintptr(fd), name)
	defer func() { _ = in.Close() }()
	return p.snapshot(in)
}

// create: файла не было. Появился, пока показывали разницу - он чужой, его не трогаем.
func (p Place) create(data []byte) error {
	dir, err := unix.Open(filepath.Dir(p.Path), unix.O_RDONLY|unix.O_DIRECTORY|unix.O_NOFOLLOW|unix.O_CLOEXEC, 0)
	if err != nil {
		return err
	}
	defer func() { _ = unix.Close(dir) }()
	base := filepath.Base(p.Path)
	tmp := "." + base + "-tim-" + rand.Text()[:10]
	out, err := unix.Openat(dir, tmp, unix.O_WRONLY|unix.O_CREAT|unix.O_EXCL|unix.O_NOFOLLOW|unix.O_CLOEXEC, 0o600)
	if err != nil {
		return err
	}
	defer func() { _ = unix.Unlinkat(dir, tmp, 0) }()
	if err := fill(os.NewFile(uintptr(out), tmp), data); err != nil {
		return err
	}
	if err := unix.Linkat(dir, tmp, dir, base, 0); errors.Is(err, os.ErrExist) {
		return ErrChanged
	} else if err != nil {
		return err
	}
	_ = unix.Fsync(dir)
	return nil
}
