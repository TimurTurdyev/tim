// Package release: последний релиз tim на GitHub, выбор архива, суммы, распаковка.
package release

import (
	"archive/tar"
	"bufio"
	"compress/gzip"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

const (
	windowPrefix = "tim_window_"
	// unpackLimit: больше этого в архиве быть не может, дальше - не наш файл.
	unpackLimit = 400 << 20
)

type Asset struct {
	Name string `json:"name"`
	URL  string `json:"browser_download_url"`
	Size int64  `json:"size"`
}

type Release struct {
	Tag    string  `json:"tag_name"`
	Page   string  `json:"html_url"`
	Assets []Asset `json:"assets"`
}

// WindowAsset: архив окна для Mac. Слова darwin в его имени нет: иначе прежние tim взяли бы его вместо своего.
func WindowAsset(assets []Asset) (Asset, bool) {
	for _, a := range assets {
		if strings.HasPrefix(a.Name, windowPrefix) && strings.HasSuffix(a.Name, "_mac.tar.gz") {
			return a, true
		}
	}
	return Asset{}, false
}

// PickAsset: архив под систему; universal-сборка для darwin подходит любой архитектуре.
func PickAsset(assets []Asset, goos, goarch string) (Asset, bool) {
	var fallback Asset
	found := false
	for _, a := range assets {
		n := strings.ToLower(a.Name)
		if !strings.HasSuffix(n, ".tar.gz") || !strings.Contains(n, goos) || strings.HasPrefix(n, windowPrefix) {
			continue
		}
		if strings.Contains(n, "_"+goarch+".") || strings.Contains(n, "_"+goarch+"_") {
			return a, true
		}
		if strings.Contains(n, "_all.") {
			fallback, found = a, true
		}
	}
	return fallback, found
}

// ParseChecksums: файл вида "<sha256>  <имя>" в карту имя -> сумма.
func ParseChecksums(r io.Reader) map[string]string {
	m := map[string]string{}
	sc := bufio.NewScanner(r)
	for sc.Scan() {
		f := strings.Fields(sc.Text())
		if len(f) == 2 && len(f[0]) == 64 {
			m[strings.TrimPrefix(f[1], "*")] = strings.ToLower(f[0])
		}
	}
	return m
}

// Newer: тег latest новее current; dev, пустая версия и сборка по коммиту считаются старее любой.
func Newer(latest, current string) bool {
	l, c := nums(latest), nums(current)
	if len(c) == 0 {
		return len(l) > 0
	}
	for i := range max(len(l), len(c)) {
		var x, y int
		if i < len(l) {
			x = l[i]
		}
		if i < len(c) {
			y = c[i]
		}
		if x != y {
			return x > y
		}
	}
	return false
}

func nums(v string) []int {
	v = strings.TrimPrefix(strings.TrimSpace(v), "v")
	v, _, _ = strings.Cut(v, "-")
	if !strings.Contains(v, ".") {
		return nil // коммит вида 1234567 - не номер версии
	}
	var out []int
	for _, p := range strings.Split(v, ".") {
		n, err := strconv.Atoi(p)
		if err != nil {
			return out
		}
		out = append(out, n)
	}
	return out
}

// Extract раскладывает tar.gz в папку dir. Пишет только обычные файлы и папки и только внутри dir.
func Extract(r io.Reader, dir string) error {
	root, err := os.OpenRoot(dir)
	if err != nil {
		return err
	}
	defer func() { _ = root.Close() }()
	gz, err := gzip.NewReader(r)
	if err != nil {
		return err
	}
	defer func() { _ = gz.Close() }()
	tr, left := tar.NewReader(gz), int64(unpackLimit)
	for {
		h, err := tr.Next()
		if errors.Is(err, io.EOF) {
			return nil
		}
		if err != nil {
			return err
		}
		if left -= h.Size; left < 0 {
			return errors.New("в архиве слишком много данных")
		}
		name := filepath.Clean(filepath.FromSlash(h.Name))
		switch {
		case !filepath.IsLocal(name):
			return errors.New("в архиве путь наружу: " + h.Name)
		case h.Typeflag == tar.TypeDir:
			err = root.MkdirAll(name, 0o755)
		case h.Typeflag == tar.TypeReg:
			err = extractFile(root, name, tr, 0o644|os.FileMode(h.Mode)&0o111)
		default:
			return errors.New("в архиве не файл и не папка: " + h.Name)
		}
		if err != nil {
			return err
		}
	}
}

func extractFile(root *os.Root, name string, r io.Reader, mode os.FileMode) error {
	if err := root.MkdirAll(filepath.Dir(name), 0o755); err != nil {
		return err
	}
	f, err := root.OpenFile(name, os.O_CREATE|os.O_EXCL|os.O_WRONLY, mode)
	if err != nil {
		return err
	}
	_, err = io.Copy(f, r)
	return errors.Join(err, f.Close())
}
