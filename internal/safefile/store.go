package safefile

import (
	"bytes"
	"crypto/rand"
	"errors"
	"os"
	"path/filepath"
	"time"

	"golang.org/x/sys/unix"

	"github.com/TimurTurdyev/tim/internal/paths"
)

// store: открытая папка копий. Все внутри - через нее, а не по пути: путь могли подменить ссылкой.
type store struct {
	fd   int
	name string
}

func openStore(name string) (store, error) {
	none := store{fd: -1}
	if err := os.MkdirAll(paths.State(), 0o755); err != nil {
		return none, err
	}
	top, err := unix.Open(paths.State(), unix.O_RDONLY|unix.O_DIRECTORY|unix.O_CLOEXEC, 0)
	if err != nil {
		return none, err
	}
	defer func() { _ = unix.Close(top) }()
	if err := unix.Mkdirat(top, name, 0o700); err != nil && !errors.Is(err, unix.EEXIST) {
		return none, err
	}
	dir, err := unix.Openat(top, name, unix.O_RDONLY|unix.O_DIRECTORY|unix.O_NOFOLLOW|unix.O_CLOEXEC, 0)
	if err != nil {
		return none, errors.New(paths.Show(paths.State(name)) + " - ссылка или не папка")
	}
	var st unix.Stat_t
	if err = unix.Fstat(dir, &st); err == nil && int(st.Uid) != os.Geteuid() {
		err = errors.New(paths.Show(paths.State(name)) + " принадлежит другому пользователю")
	}
	if err == nil {
		err = unix.Fchmod(dir, 0o700)
	}
	if err != nil {
		_ = unix.Close(dir)
		return none, err
	}
	return store{dir, name}, nil
}

func (s store) close() { _ = unix.Close(s.fd) }

func (s store) backup(f File) (string, error) {
	base := filepath.Base(f.place.Path)
	name := base + "-" + time.Now().Format("20060102-150405") + "-" + rand.Text()[:6]
	fd, err := unix.Openat(s.fd, name, unix.O_CREAT|unix.O_EXCL|unix.O_WRONLY|unix.O_NOFOLLOW|unix.O_CLOEXEC, 0o600)
	if err != nil {
		return "", err
	}
	if err := fill(os.NewFile(uintptr(fd), name), f.Data); err != nil {
		return "", err
	}
	back, err := f.place.at(s.fd, name)
	if err != nil || !bytes.Equal(back.Data, f.Data) {
		return "", errors.New("копия читается не так, как записана")
	}
	_ = unix.Fsync(s.fd)
	return filepath.Join(paths.State(s.name), name), nil
}
