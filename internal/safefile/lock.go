package safefile

import (
	"errors"
	"fmt"
	"path/filepath"
	"time"

	"golang.org/x/sys/unix"
)

// holdFor: сколько ждать, пока файл допишет другой tim.
var holdFor = 5 * time.Second

// Hold: пока не отпущен, файл правит только один tim. Замок - сама папка файла: своего файла рядом не появляется, и
// под sudo не остается чужого. Занят дольше срока или недоступен - ошибка, писать нельзя.
func (p Place) Hold() (release func(), err error) {
	dir, err := unix.Open(filepath.Dir(p.Path), unix.O_RDONLY|unix.O_DIRECTORY|unix.O_CLOEXEC, 0)
	if err != nil {
		return nil, fmt.Errorf("%s не тронут, папка не открылась: %w", p.Name, err)
	}
	for end := time.Now().Add(holdFor); ; time.Sleep(20 * time.Millisecond) {
		err = unix.Flock(dir, unix.LOCK_EX|unix.LOCK_NB)
		switch {
		case err == nil:
			return func() { _ = unix.Close(dir) }, nil
		case !errors.Is(err, unix.EWOULDBLOCK) && !errors.Is(err, unix.EINTR):
		case time.Now().Before(end):
			continue
		default:
			err = errors.New("его правит другой tim")
		}
		_ = unix.Close(dir)
		return nil, fmt.Errorf("%s не тронут: %w", p.Name, err)
	}
}
