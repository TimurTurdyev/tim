package sshconf

import (
	"bytes"
	"crypto/rand"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"golang.org/x/sys/unix"

	"github.com/TimurTurdyev/tim/internal/cache"
	"github.com/TimurTurdyev/tim/internal/paths"
	"github.com/TimurTurdyev/tim/internal/runner"
	"github.com/TimurTurdyev/tim/internal/shellq"
)

// beforeSwap: место, где проверка подменяет файл под рукой.
var beforeSwap = func() {}

// Done: где копия прежнего файла и команда, которая ее вернет.
type Done struct {
	Backup  string `json:"backup"`
	Restore string `json:"restore"`
}

// Apply записывает правку, если файл все еще тот, для которого показан code. again строит ее заново по файлу на диске.
func Apply(code string, again func() (Plan, error)) (Done, error) {
	dir := paths.State("ssh-backup")
	if runner.DryRun {
		_, err := confirm(code, again)
		return Done{}, err
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return Done{}, fmt.Errorf("копию положить некуда, файл не тронут: %w", err)
	}
	defer cache.Lock(dir)()
	p, err := confirm(code, again)
	if err != nil {
		return Done{}, err
	}
	copied, err := backup(dir, p.old.data)
	if err != nil {
		return Done{}, fmt.Errorf("копия не записалась, файл не тронут: %w", err)
	}
	done := Done{Backup: copied, Restore: "cp " + shellq.Quote(copied) + " " + shellq.Quote(p.old.path)}
	return done, p.write()
}

func confirm(code string, again func() (Plan, error)) (Plan, error) {
	p, err := again()
	if err == nil && (code == "" || p.Code != code) {
		err = ErrChanged
	}
	return p, err
}

func backup(dir string, data []byte) (string, error) {
	if err := os.Chmod(dir, 0o700); err != nil {
		return "", err
	}
	path := filepath.Join(dir, "config-"+time.Now().Format("20060102-150405")+"-"+rand.Text()[:6])
	out, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if err != nil {
		return "", err
	}
	if err = fill(out, data); err != nil {
		return "", err
	}
	if back, err := os.ReadFile(path); err != nil || !bytes.Equal(back, data) {
		return "", errors.New("копия читается не так, как записана")
	}
	return path, nil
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
func (p Plan) write() error {
	dir, err := unix.Open(filepath.Dir(p.old.path), unix.O_RDONLY|unix.O_DIRECTORY|unix.O_NOFOLLOW|unix.O_CLOEXEC, 0)
	if err != nil {
		return err
	}
	defer func() { _ = unix.Close(dir) }()
	base := filepath.Base(p.old.path)
	now, err := at(dir, base)
	if err != nil {
		return err
	}
	if !now.same(p.old) {
		return ErrChanged
	}
	tmp := ".config-tim-" + rand.Text()[:10]
	if err := p.twin(dir, base, tmp); err != nil {
		_ = unix.Unlinkat(dir, tmp, 0)
		return fmt.Errorf("~/.ssh/config не тронут: %w", err)
	}
	beforeSwap()
	if err := swap(dir, tmp, base); err != nil {
		_ = unix.Unlinkat(dir, tmp, 0)
		return fmt.Errorf("~/.ssh/config не тронут, этот диск не меняет файлы местами, правь руками: %w", err)
	}
	out, err := at(dir, tmp)
	if err != nil || !out.same(p.old) {
		if err := swap(dir, tmp, base); err != nil {
			return fmt.Errorf("файл изменился во время записи, чужая версия осталась в ~/.ssh/%s: %w", tmp, err)
		}
		if mine, err := at(dir, tmp); err == nil && bytes.Equal(mine.data, p.next) {
			_ = unix.Unlinkat(dir, tmp, 0)
		}
		return ErrChanged
	}
	_ = unix.Unlinkat(dir, tmp, 0)
	_ = unix.Fsync(dir)
	return nil
}

// twin: рядом лежит новое содержимое с правами и атрибутами прежнего файла.
func (p Plan) twin(dir int, base, tmp string) error {
	src, err := unix.Openat(dir, base, unix.O_RDONLY|unix.O_NOFOLLOW|unix.O_NONBLOCK|unix.O_CLOEXEC, 0)
	if err != nil {
		return err
	}
	defer func() { _ = unix.Close(src) }()
	out, err := empty(src, dir, tmp)
	if err != nil {
		return err
	}
	if err := fill(os.NewFile(uintptr(out), tmp), p.next); err != nil {
		return err
	}
	made, err := at(dir, tmp)
	switch {
	case err != nil:
		return err
	case !bytes.Equal(made.data, p.next):
		return errors.New("новый файл читается не так, как записан")
	case made.stat.Mode != p.old.stat.Mode || made.stat.Uid != p.old.stat.Uid || made.stat.Gid != p.old.stat.Gid:
		return errors.New("права файла не удалось повторить")
	}
	return nil
}

func at(dir int, name string) (file, error) {
	fd, err := unix.Openat(dir, name, unix.O_RDONLY|unix.O_NOFOLLOW|unix.O_NONBLOCK|unix.O_CLOEXEC, 0)
	if err != nil {
		return file{}, err
	}
	in := os.NewFile(uintptr(fd), name)
	defer func() { _ = in.Close() }()
	return snapshot(in)
}
