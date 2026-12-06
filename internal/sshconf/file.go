package sshconf

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"

	"golang.org/x/sys/unix"
)

// maxFile: конфиг больше этого - не конфиг.
const maxFile = 1 << 20

// file: снимок основного файла. hand - почему его не стоит заменять отсюда, пусто - можно.
type file struct {
	path string
	data []byte
	stat unix.Stat_t
	hand string
}

func read() (file, error) {
	path := Path()
	// O_NONBLOCK - чтобы не повиснуть на именованном канале.
	in, err := os.OpenFile(path, os.O_RDONLY|unix.O_NONBLOCK, 0)
	if err != nil {
		return file{}, err
	}
	defer func() { _ = in.Close() }()
	f, err := snapshot(in)
	f.path = path
	if err != nil {
		return f, err
	}
	f.hand = f.guard()
	return f, nil
}

func snapshot(in *os.File) (file, error) {
	var f file
	if err := unix.Fstat(int(in.Fd()), &f.stat); err != nil {
		return f, err
	}
	if f.stat.Mode&unix.S_IFMT != unix.S_IFREG {
		return f, errors.New("~/.ssh/config - не обычный файл")
	}
	data, err := io.ReadAll(io.LimitReader(in, maxFile+1))
	if err != nil {
		return f, err
	}
	if len(data) > maxFile {
		return f, fmt.Errorf("~/.ssh/config больше %d КБ, tim его не разбирает", maxFile>>10)
	}
	f.data = data
	return f, nil
}

func (f file) guard() string {
	var dir, own unix.Stat_t
	switch {
	case unix.Lstat(filepath.Dir(f.path), &dir) != nil || unix.Lstat(f.path, &own) != nil:
		return "~/.ssh не читается"
	case dir.Mode&unix.S_IFMT == unix.S_IFLNK:
		return "~/.ssh - ссылка на другую папку"
	case own.Mode&unix.S_IFMT == unix.S_IFLNK:
		return "~/.ssh/config - ссылка на другой файл"
	case f.stat.Nlink > 1:
		return "у ~/.ssh/config есть жесткая ссылка"
	case int(f.stat.Uid) != os.Geteuid():
		return "~/.ssh/config принадлежит другому пользователю"
	case f.stat.Mode&0o200 == 0:
		return "~/.ssh/config закрыт от записи"
	case bytes.IndexByte(f.data, 0) >= 0:
		return "в ~/.ssh/config есть нулевые байты"
	}
	return ""
}

// same: тот же файл с тем же содержимым. Одних даты и размера мало: их можно сохранить и при подмене.
func (f file) same(o file) bool {
	return f.stat.Dev == o.stat.Dev && f.stat.Ino == o.stat.Ino && bytes.Equal(f.data, o.data)
}
