package reqbook

import (
	"bytes"
	"crypto/rand"
	"errors"
	"io"
	"os"
	"path/filepath"
	"time"

	"golang.org/x/sys/unix"

	"github.com/TimurTurdyev/tim/internal/paths"
	"github.com/TimurTurdyev/tim/internal/runner"
)

const holdFor = 5 * time.Second

var (
	errRoot = errors.New("под sudo запросы не меняются: файлы достались бы root")
	errDry  = errors.New("dry-run: ничего не записано")
	errMid  = errors.New("файл запросов поменялся во время записи: повтори")
)

// dir: открытый каталог клиента. Все внутри - через него, а не по пути: путь могли подменить ссылкой.
type dir struct {
	fd   int
	path string
}

// openDir открывает каталог; create - завести, если нет. Чужой, со ссылкой или открытый другим не принимается.
func openDir(path string, create bool) (dir, error) {
	none := dir{fd: -1}
	if create {
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			return none, errors.New("папку настроек не создать")
		}
		if err := unix.Mkdir(path, 0o700); err != nil && !errors.Is(err, unix.EEXIST) {
			return none, errors.New(paths.Show(path) + " не создать: нет прав")
		}
	}
	fd, err := unix.Open(path, unix.O_RDONLY|unix.O_DIRECTORY|unix.O_NOFOLLOW|unix.O_CLOEXEC, 0)
	if errors.Is(err, unix.ENOENT) {
		return none, os.ErrNotExist
	}
	if err != nil {
		return none, errors.New(paths.Show(path) + " - ссылка, не папка или нет прав: tim ее не открывает")
	}
	d := dir{fd, path}
	if err := d.sound(); err != nil {
		d.close()
		return none, err
	}
	return d, nil
}

func (d dir) close() { _ = unix.Close(d.fd) }

// sound: каталог свой, закрыт от других и все еще стоит на своем месте.
func (d dir) sound() error {
	var open, now unix.Stat_t
	if err := unix.Fstat(d.fd, &open); err != nil {
		return err
	}
	switch {
	case int(open.Uid) != os.Geteuid():
		return errors.New(paths.Show(d.path) + " принадлежит другому пользователю")
	case open.Mode&0o077 != 0:
		return errors.New(paths.Show(d.path) + " открыта другим. Закрыть: chmod 700 " + paths.Show(d.path))
	case unix.Lstat(d.path, &now) != nil || now.Ino != open.Ino || now.Dev != open.Dev:
		return errors.New(paths.Show(d.path) + " подменили, пока tim ее открывал: повтори")
	}
	return nil
}

// lock: пока не закрыт каталог, пишет один tim. Замок - сам каталог, отдельного файла рядом нет.
func (d dir) lock() error {
	for end := time.Now().Add(holdFor); ; time.Sleep(20 * time.Millisecond) {
		err := unix.Flock(d.fd, unix.LOCK_EX|unix.LOCK_NB)
		switch {
		case err == nil:
			return d.sound()
		case !errors.Is(err, unix.EWOULDBLOCK) && !errors.Is(err, unix.EINTR):
			return errors.New("файлы запросов не занять")
		case time.Now().After(end):
			return errors.New("файлы запросов занял другой tim: повтори")
		}
	}
}

// read: содержимое файла; nil - файла нет.
func (d dir) read(name string, limit int) ([]byte, error) {
	shown := paths.Show(filepath.Join(d.path, name))
	fd, err := unix.Openat(d.fd, name, unix.O_RDONLY|unix.O_NOFOLLOW|unix.O_NONBLOCK|unix.O_CLOEXEC, 0)
	if errors.Is(err, unix.ENOENT) {
		return nil, nil
	}
	if err != nil {
		return nil, errors.New(shown + " - ссылка или нет прав: tim его не открывает")
	}
	f := os.NewFile(uintptr(fd), name)
	defer func() { _ = f.Close() }()
	var st unix.Stat_t
	if err := unix.Fstat(fd, &st); err != nil {
		return nil, err
	}
	switch {
	case st.Mode&unix.S_IFMT != unix.S_IFREG:
		return nil, errors.New(shown + " - не файл")
	case int(st.Uid) != os.Geteuid():
		return nil, errors.New(shown + " принадлежит другому пользователю")
	case st.Mode&0o077 != 0:
		return nil, errors.New(shown + " открыт другим. Закрыть: chmod 600 " + shown)
	case st.Nlink > 1:
		return nil, errors.New(shown + " доступен и под другим именем: оставь одно")
	}
	b, err := io.ReadAll(io.LimitReader(f, int64(limit)+1))
	if err != nil || len(b) > limit {
		return nil, errors.New(shown + " слишком большой или не читается")
	}
	if b == nil {
		b = []byte{}
	}
	return b, nil
}

// write заменяет файл целиком. was - то, что прочитано под этим же замком: иное значит чужую правку мимо замка.
func (d dir) write(name string, was, data []byte, limit int) error {
	tmp := "." + name + "-" + rand.Text()[:10]
	fd, err := unix.Openat(d.fd, tmp, unix.O_CREAT|unix.O_EXCL|unix.O_WRONLY|unix.O_NOFOLLOW|unix.O_CLOEXEC, 0o600)
	if err != nil {
		return errors.New("запись не началась, прежний файл цел")
	}
	f := os.NewFile(uintptr(fd), tmp)
	_, err = f.Write(data)
	if err = errors.Join(err, f.Sync(), f.Close()); err == nil {
		var now []byte
		if now, err = d.read(name, limit); err == nil && ((now == nil) != (was == nil) || !bytes.Equal(now, was)) {
			err = errMid
		}
		if err == nil {
			err = d.sound()
		}
		if err == nil {
			err = unix.Renameat(d.fd, tmp, d.fd, name)
		}
	}
	if err != nil {
		_ = unix.Unlinkat(d.fd, tmp, 0)
		if errors.Is(err, errMid) {
			return err
		}
		return errors.New("не записано, прежний файл цел")
	}
	_ = unix.Fsync(d.fd)
	return nil
}

// load читает файл без замка: замена целиком, поэтому половины не увидеть.
func load(path string, limit int) ([]byte, error) {
	d, err := openDir(filepath.Dir(path), false)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	defer d.close()
	return d.read(filepath.Base(path), limit)
}

// change читает, правит и пишет под замком. edit вернул nil - писать нечего.
func change(path string, limit int, edit func(was []byte) ([]byte, error)) error {
	if runner.DryRun {
		return errDry
	}
	if os.Geteuid() == 0 && os.Getenv("SUDO_USER") != "" {
		return errRoot
	}
	d, err := openDir(filepath.Dir(path), true)
	if err != nil {
		return err
	}
	defer d.close()
	if err := d.lock(); err != nil {
		return err
	}
	name := filepath.Base(path)
	was, err := d.read(name, limit)
	if err != nil {
		return err
	}
	data, err := edit(was)
	if err != nil || data == nil {
		return err
	}
	if len(data) > limit {
		return errors.New("файл запросов стал бы слишком большим: убери лишнее")
	}
	return d.write(name, was, data, limit)
}
