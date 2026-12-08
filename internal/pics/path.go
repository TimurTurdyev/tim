package pics

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"strings"
)

// straight: полный путь без ссылок по дороге. Названная ссылка - отказ, а если ссылка сама цель, о ней скажет вызвавший.
// Текущая папка человеком не названа, поэтому берется настоящая.
func straight(path string) (string, error) {
	if !filepath.IsAbs(path) {
		dir, err := os.Getwd()
		if err == nil {
			dir, err = filepath.EvalSymlinks(dir)
		}
		if err != nil {
			return "", errors.New("путь не понять: нет текущей папки")
		}
		// Части текущей папки ссылок уже не содержат.
		path = filepath.Join(dir, path)
	}
	path = systemPath(filepath.Clean(path))
	for i, c := range path {
		if c != filepath.Separator || i == 0 {
			continue
		}
		st, err := os.Lstat(path[:i])
		if err != nil {
			break // чего нет или куда не пускают, скажет открытие
		}
		if st.Mode()&fs.ModeSymlink != 0 {
			return "", fmt.Errorf("в пути есть ссылка %q: назови настоящую папку", filepath.Base(path[:i]))
		}
	}
	return path, nil
}

// systemPath: /tmp, /var и /etc на Mac - ссылки самой системы в /private.
func systemPath(path string) string {
	if runtime.GOOS != "darwin" {
		return path
	}
	first, rest, _ := strings.Cut(strings.TrimPrefix(path, "/"), "/")
	switch name := strings.ToLower(first); name {
	case "tmp", "var", "etc":
		if real, err := filepath.EvalSymlinks("/" + first); err == nil && real == "/private/"+name {
			return filepath.Join(real, rest)
		}
	}
	return path
}

// Picked: путь из системного окна выбора. Через ссылки там прошел сам человек, поэтому они раскрываются, кроме последней.
func Picked(path string) string {
	if dir, err := filepath.EvalSymlinks(filepath.Dir(path)); err == nil {
		return filepath.Join(dir, filepath.Base(path))
	}
	return path
}
