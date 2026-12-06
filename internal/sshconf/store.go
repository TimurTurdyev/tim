package sshconf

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

// storeName: папка копий внутри состояния tim.
const storeName = "ssh-backup"

// store: открытая папка копий. Все внутри - через нее, а не по пути: путь могли подменить ссылкой.
type store struct{ dir, lock int }

// openStore открывает папку копий и ждет, пока правку закончит другой tim.
func openStore() (store, error) {
	none := store{-1, -1}
	if err := os.MkdirAll(paths.State(), 0o755); err != nil {
		return none, err
	}
	top, err := unix.Open(paths.State(), unix.O_RDONLY|unix.O_DIRECTORY|unix.O_CLOEXEC, 0)
	if err != nil {
		return none, err
	}
	defer func() { _ = unix.Close(top) }()
	if err := unix.Mkdirat(top, storeName, 0o700); err != nil && !errors.Is(err, unix.EEXIST) {
		return none, err
	}
	dir, err := unix.Openat(top, storeName, unix.O_RDONLY|unix.O_DIRECTORY|unix.O_NOFOLLOW|unix.O_CLOEXEC, 0)
	if err != nil {
		return none, errors.New(paths.Show(paths.State(storeName)) + " - ссылка или не папка")
	}
	s := store{dir, -1}
	var st unix.Stat_t
	if err = unix.Fstat(dir, &st); err == nil && int(st.Uid) != os.Geteuid() {
		err = errors.New(paths.Show(paths.State(storeName)) + " принадлежит другому пользователю")
	}
	if err == nil {
		s.lock, err = unix.Openat(dir, ".lock", unix.O_CREAT|unix.O_RDWR|unix.O_NOFOLLOW|unix.O_NONBLOCK|unix.O_CLOEXEC, 0o600)
	}
	if err == nil {
		err = unix.Fchmod(dir, 0o700)
	}
	for err == nil {
		if err = unix.Flock(s.lock, unix.LOCK_EX); !errors.Is(err, unix.EINTR) {
			break
		}
		err = nil
	}
	if err != nil {
		s.close()
		return none, err
	}
	return s, nil
}

func (s store) close() {
	for _, fd := range []int{s.lock, s.dir} {
		if fd >= 0 {
			_ = unix.Close(fd)
		}
	}
}

func (s store) backup(data []byte) (string, error) {
	name := "config-" + time.Now().Format("20060102-150405") + "-" + rand.Text()[:6]
	fd, err := unix.Openat(s.dir, name, unix.O_CREAT|unix.O_EXCL|unix.O_WRONLY|unix.O_NOFOLLOW|unix.O_CLOEXEC, 0o600)
	if err != nil {
		return "", err
	}
	if err := fill(os.NewFile(uintptr(fd), name), data); err != nil {
		return "", err
	}
	back, err := at(s.dir, name)
	if err != nil || !bytes.Equal(back.data, data) {
		return "", errors.New("копия читается не так, как записана")
	}
	_ = unix.Fsync(s.dir)
	return filepath.Join(paths.State(storeName), name), nil
}
