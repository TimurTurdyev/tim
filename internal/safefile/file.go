// Package safefile: правка файла настроек, который пишут и руками: копия прежнего, замена целиком и отказ, если файл
// успели поменять. Чужой редактор замков не ждет: его правку, пришедшую в сам миг замены, tim вернет на место, но
// редактор, открывший файл раньше, сохранит свое поверх.
package safefile

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"

	"golang.org/x/sys/unix"
)

// maxFile: файл настроек больше этого - не файл настроек.
const maxFile = 1 << 20

// ErrChanged: файл уже не тот, для которого показана разница.
var ErrChanged = errors.New("файл изменился после показа, посмотри разницу заново")

// Place: какой файл правится. Name - как назвать его человеку, Store - папка копий внутри состояния tim.
type Place struct{ Path, Name, Store string }

// File: снимок файла. Hand - почему его не стоит заменять отсюда, пусто - можно.
type File struct {
	Data []byte
	Hand string

	place  Place
	stat   unix.Stat_t
	absent bool
}

func (p Place) Read() (File, error) {
	// O_NONBLOCK - чтобы не повиснуть на именованном канале.
	in, err := os.OpenFile(p.Path, os.O_RDONLY|unix.O_NONBLOCK, 0)
	if err != nil {
		return File{place: p}, err
	}
	defer func() { _ = in.Close() }()
	f, err := p.snapshot(in)
	if err != nil {
		return f, err
	}
	f.Hand = f.guard()
	return f, nil
}

// ReadOrNone как Read, но файла может еще не быть: тогда правка его создаст.
func (p Place) ReadOrNone() (File, error) {
	f, err := p.Read()
	if !errors.Is(err, os.ErrNotExist) {
		return f, err
	}
	// Ссылка в никуда - не то же, что пустое место.
	if _, err := os.Lstat(p.Path); !errors.Is(err, os.ErrNotExist) {
		return f, errors.New(p.Name + " - ссылка на файл, которого нет")
	}
	f = File{place: p, absent: true}
	var dir unix.Stat_t
	if unix.Lstat(filepath.Dir(p.Path), &dir) == nil && dir.Mode&unix.S_IFMT == unix.S_IFLNK {
		f.Hand = filepath.Dir(p.Name) + " - ссылка на другую папку"
	}
	return f, nil
}

func (p Place) snapshot(in *os.File) (File, error) {
	f := File{place: p}
	if err := unix.Fstat(int(in.Fd()), &f.stat); err != nil {
		return f, err
	}
	if f.stat.Mode&unix.S_IFMT != unix.S_IFREG {
		return f, errors.New(p.Name + " - не обычный файл")
	}
	data, err := io.ReadAll(io.LimitReader(in, maxFile+1))
	if err != nil {
		return f, err
	}
	if len(data) > maxFile {
		return f, fmt.Errorf("%s больше %d КБ, tim его не разбирает", p.Name, maxFile>>10)
	}
	f.Data = data
	return f, nil
}

func (f File) guard() string {
	var dir, own unix.Stat_t
	name, home := f.place.Name, filepath.Dir(f.place.Name)
	switch {
	case unix.Lstat(filepath.Dir(f.place.Path), &dir) != nil || unix.Lstat(f.place.Path, &own) != nil:
		return home + " не читается"
	case dir.Mode&unix.S_IFMT == unix.S_IFLNK:
		return home + " - ссылка на другую папку"
	case own.Mode&unix.S_IFMT == unix.S_IFLNK:
		return name + " - ссылка на другой файл"
	case f.stat.Nlink > 1:
		return "у " + name + " есть жесткая ссылка"
	case int(f.stat.Uid) != os.Geteuid():
		return name + " принадлежит другому пользователю"
	case f.stat.Mode&0o200 == 0:
		return name + " закрыт от записи"
	case bytes.IndexByte(f.Data, 0) >= 0:
		return "в " + name + " есть нулевые байты"
	}
	return ""
}

// Absent: файла еще нет.
func (f File) Absent() bool { return f.absent }

// Code подходит только к этой правке этого файла и годится один раз.
func (f File) Code(next []byte) string {
	h, s := sha256.New(), f.stat
	_, _ = fmt.Fprintf(h, "%s\n%d %d %v %v\n%d %v\n", f.place.Path, s.Dev, s.Ino, s.Mtim, s.Ctim, len(f.Data), f.absent)
	_, _ = h.Write(f.Data)
	_, _ = h.Write(next)
	return hex.EncodeToString(h.Sum(nil))[:12]
}

// same: тот же файл с тем же содержимым. Одних даты и размера мало: их можно сохранить и при подмене.
func (f File) same(o File) bool {
	return f.stat.Dev == o.stat.Dev && f.stat.Ino == o.stat.Ino && bytes.Equal(f.Data, o.Data)
}
