// Package update: tim и окно меняются на последний релиз. Новое сначала скачивается, сверяется и запускается,
// и только потом встает на место прежнего.
package update

import (
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strings"
	"time"

	"golang.org/x/sys/unix"

	"github.com/TimurTurdyev/tim/internal/paths"
	"github.com/TimurTurdyev/tim/internal/release"
	"github.com/TimurTurdyev/tim/internal/runner"
)

const (
	windowID = "dev.tim.desktop"
	// startLimit: первый запуск нового файла macOS проверяет, это бывает долго.
	startLimit = 30 * time.Second
)

var plistString = regexp.MustCompile(`<key>(\w+)</key>\s*<string>([^<]*)</string>`)

// Program: то, что обновляется, - файл tim или папка tim.app.
type Program struct {
	Path    string
	Version string
	Window  bool
}

func (p Program) Name() string {
	if p.Window {
		return "окно"
	}
	return "tim"
}

// Command: tim из PATH; ok=false - его нет или это другая программа с тем же именем.
func Command() (Program, bool) {
	path, err := runner.LookPath("tim")
	if err != nil {
		return Program{}, false
	}
	if path, err = filepath.EvalSymlinks(path); err != nil {
		return Program{}, false
	}
	v, err := versionOf(path)
	return Program{Path: path, Version: v}, err == nil
}

// Window: окно в папке bundle; ok=false - там его нет.
func Window(bundle string) (Program, bool) {
	data, err := os.ReadFile(filepath.Join(bundle, "Contents", "Info.plist"))
	if err != nil {
		return Program{}, false
	}
	about := map[string]string{}
	for _, m := range plistString.FindAllStringSubmatch(string(data), -1) {
		about[m[1]] = m[2]
	}
	return Program{Path: bundle, Version: about["CFBundleShortVersionString"], Window: true}, about["CFBundleIdentifier"] == windowID
}

// Windows: окна, стоящие на этом Mac.
func Windows() []Program {
	if runtime.GOOS != "darwin" {
		return nil
	}
	var out []Program
	for _, dir := range []string{paths.Home() + "/Applications", "/Applications"} {
		if p, ok := Window(filepath.Join(dir, "tim.app")); ok {
			out = append(out, p)
		}
	}
	return out
}

// Bundle: папка tim.app, из которой запущен файл exe; пусто - окно запущено не из нее.
func Bundle(exe string) string {
	dir := filepath.Dir(filepath.Dir(filepath.Dir(exe)))
	if filepath.Ext(dir) != ".app" {
		return ""
	}
	return dir
}

// Stale: кому из list релиз tag новее.
func Stale(list []Program, tag string) []Program {
	return slices.DeleteFunc(slices.Clone(list), func(p Program) bool { return !release.Newer(tag, p.Version) })
}

// Allowed делит list на тех, кого есть права заменить, и остальных. Папку окна двигают целиком, поэтому нужны права и
// на нее саму.
func Allowed(list []Program) (open, locked []Program) {
	for _, p := range list {
		if unix.Access(filepath.Dir(p.Path), unix.W_OK) != nil || p.Window && unix.Access(p.Path, unix.W_OK) != nil {
			locked = append(locked, p)
		} else {
			open = append(open, p)
		}
	}
	return open, locked
}

// versionOf спрашивает версию у самого файла: так видно и то, что он вообще запускается.
func versionOf(path string) (string, error) {
	out, err := runner.OutputWithin(startLimit, path, "version")
	if err != nil {
		return "", err
	}
	if f := strings.Fields(out); len(f) > 2 && f[0] == "tim" && strings.HasPrefix(f[2], "(go") {
		return f[1], nil
	}
	return "", errNotTim
}

// windowStarts: то же у программы окна - она отвечает на команды tim, не показывая окна.
func windowStarts(bundle, tag string) error {
	out, err := runner.OutputWithin(startLimit, filepath.Join(bundle, "Contents", "MacOS", "tim-desktop"), "report", "version")
	if err != nil {
		return err
	}
	var said struct{ Text string }
	if json.Unmarshal([]byte(out), &said) != nil || !slices.Contains(strings.Fields(said.Text), tag) {
		return errNotTim
	}
	return nil
}
