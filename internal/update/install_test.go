package update

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"

	"github.com/TimurTurdyev/tim/internal/release"
)

const tag = "v0.2.0"

func script(version string) string { return "#!/bin/sh\necho \"tim " + version + " (go1.27 x/y)\"\n" }

func plist(version string) string {
	return "<plist><dict>\n<key>CFBundleExecutable</key><string>tim-desktop</string>\n<key>CFBundleIdentifier</key><string>" + windowID +
		"</string>\n<key>CFBundleShortVersionString</key><string>" + version + "</string>\n</dict></plist>"
}

func write(t *testing.T, path, text string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(text), 0o755); err != nil {
		t.Fatal(err)
	}
}

// app: папка окна, подписанная для себя, как в настоящей сборке.
func app(t *testing.T, path, version string) {
	t.Helper()
	write(t, filepath.Join(path, "Contents", "Info.plist"), plist(version))
	write(t, filepath.Join(path, "Contents", "MacOS", "tim-desktop"), "#!/bin/sh\necho '{\"text\":\"tim  "+version+"  go\"}'\n")
	if out, err := exec.Command("codesign", "--force", "--sign", "-", path).CombinedOutput(); err != nil {
		t.Fatalf("%v: %s", err, out)
	}
}

func pack(t *testing.T, dir string) []byte {
	t.Helper()
	var b bytes.Buffer
	gz := gzip.NewWriter(&b)
	tw := tar.NewWriter(gz)
	if err := tw.AddFS(os.DirFS(dir)); err != nil {
		t.Fatal(err)
	}
	_, _ = tw.Close(), gz.Close()
	return b.Bytes()
}

// published: релиз на своем сервере. files - архивы по именам, broken - у какого сумма чужая.
func published(t *testing.T, files map[string][]byte, broken string) release.Release {
	t.Helper()
	sums := ""
	for name, data := range files {
		if name == broken {
			data = []byte("другое")
		}
		sum := sha256.Sum256(data)
		sums += hex.EncodeToString(sum[:]) + "  " + name + "\n"
	}
	all := map[string][]byte{"checksums.txt": []byte(sums)}
	for name, data := range files {
		all[name] = data
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write(all[strings.TrimPrefix(r.URL.Path, "/")])
	}))
	t.Cleanup(srv.Close)
	rel := release.Release{Tag: tag}
	for name, data := range all {
		rel.Assets = append(rel.Assets, release.Asset{Name: name, URL: srv.URL + "/" + name, Size: int64(len(data))})
	}
	return rel
}

func cliName() string { return fmt.Sprintf("tim_0.2.0_%s_%s.tar.gz", runtime.GOOS, runtime.GOARCH) }

func packCLI(t *testing.T, text string) []byte {
	t.Helper()
	dir := t.TempDir()
	write(t, filepath.Join(dir, "tim"), text)
	return pack(t, dir)
}

// clean: рядом с программой не осталось ничего, кроме нее самой.
func clean(t *testing.T, name, dir string) {
	t.Helper()
	if left, _ := os.ReadDir(dir); len(left) != 1 {
		t.Errorf("%s: рядом осталось лишнее: %v", name, left)
	}
}

// Что бы ни случилось до замены, прежний tim остается на месте целым.
func TestInstallCommand(t *testing.T) {
	good := packCLI(t, script(tag))
	for name, c := range map[string]struct {
		files  map[string][]byte
		broken string
		want   string // пусто - обновился
	}{
		"обновление":            {map[string][]byte{cliName(): good}, "", ""},
		"сумма не та":           {map[string][]byte{cliName(): good}, cliName(), "сумма sha256 не сошлась"},
		"не запускается":        {map[string][]byte{cliName(): packCLI(t, "#!/bin/sh\nexit 3\n")}, "", "не прошла проверку"},
		"в архиве не та версия": {map[string][]byte{cliName(): packCLI(t, script("v0.1.9"))}, "", "в архиве v0.1.9"},
		"архива нет":            {map[string][]byte{"tim_0.2.0_plan9_mips.tar.gz": good}, "", "нет архива"},
		"не архив":              {map[string][]byte{cliName(): []byte("<html>")}, "", "не распаковать"},
	} {
		dir := t.TempDir()
		p := Program{Path: filepath.Join(dir, "tim"), Version: "v0.1.0"}
		write(t, p.Path, script("v0.1.0"))
		err := Install(context.Background(), published(t, c.files, c.broken), []Program{p}, nil)
		got, _ := versionOf(p.Path)
		if c.want == "" && (err != nil || got != tag) || c.want != "" && (err == nil || !strings.Contains(err.Error(), c.want) || got != "v0.1.0") {
			t.Errorf("%s: на месте %s, ошибка %v", name, got, err)
		}
		clean(t, name, dir)
	}
}

// Окно и tim меняются вместе: пока не готовы оба, прежние целы, а не вставшее на место возвращается.
func TestInstallBoth(t *testing.T) {
	if runtime.GOOS != "darwin" {
		t.Skip("окно в релизе только для Mac")
	}
	const windowName = "tim_window_0.2.0_mac.tar.gz"
	box := t.TempDir()
	app(t, filepath.Join(box, "tim.app"), tag)
	window, cli := pack(t, box), packCLI(t, script(tag))
	for name, c := range map[string]struct {
		cli        []byte
		broken     string
		window     string
		cliVersion string
		fail       string
	}{
		"оба":          {cli, "", tag, tag, ""},
		"tim не готов": {packCLI(t, "#!/bin/sh\nexit 3\n"), "", "v0.1.0", "v0.1.0", "не прошла проверку"},
		"окно битое":   {cli, windowName, "v0.1.0", "v0.1.0", "сумма sha256 не сошлась"},
	} {
		apps, bin := t.TempDir(), t.TempDir()
		w := Program{Path: filepath.Join(apps, "tim.app"), Version: "v0.1.0", Window: true}
		p := Program{Path: filepath.Join(bin, "tim"), Version: "v0.1.0"}
		app(t, w.Path, "v0.1.0")
		write(t, p.Path, script("v0.1.0"))
		last := int64(0)
		err := Install(context.Background(), published(t, map[string][]byte{windowName: window, cliName(): c.cli}, c.broken), []Program{w, p}, func(done, total int64) {
			if done < last || done > total {
				t.Errorf("%s: ход %d после %d из %d", name, done, last, total)
			}
			last = done
		})
		now, _ := Window(w.Path)
		got, _ := versionOf(p.Path)
		if now.Version != c.window || got != c.cliVersion || (err == nil) != (c.fail == "") || err != nil && !strings.Contains(err.Error(), c.fail) {
			t.Errorf("%s: окно %s, tim %s, ошибка %v", name, now.Version, got, err)
		}
		clean(t, name, apps)
		clean(t, name, bin)
	}
}

// Программу, на которую нет прав, пропускаем, остальные обновляются без нее.
func TestAllowed(t *testing.T) {
	if os.Getuid() == 0 {
		t.Skip("root может все")
	}
	mine, shut := t.TempDir(), t.TempDir()
	foreign := Program{Path: filepath.Join(mine, "tim.app"), Window: true} // sudo cp: папка своя, а программа нет
	write(t, filepath.Join(foreign.Path, "x"), "")
	cli, closed := Program{Path: filepath.Join(mine, "tim")}, Program{Path: filepath.Join(shut, "tim")}
	for _, dir := range []string{foreign.Path, shut} {
		if err := os.Chmod(dir, 0o555); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = os.Chmod(dir, 0o755) })
	}
	open, locked := Allowed([]Program{cli, foreign, closed})
	if !slices.Equal(open, []Program{cli}) || !slices.Equal(locked, []Program{foreign, closed}) {
		t.Errorf("можно %v, нельзя %v", open, locked)
	}
}

func TestSwapReturnsOld(t *testing.T) {
	apps := t.TempDir()
	r := ready{Program: Program{Path: filepath.Join(apps, "tim.app"), Window: true}, dir: filepath.Join(apps, stageName+"1")}
	write(t, filepath.Join(r.Path, "old.txt"), "прежнее")
	write(t, filepath.Join(r.dir, "archive"), "")
	r.fresh = filepath.Join(r.dir, "нет такого")
	if r.swap() == nil {
		t.Fatal("замена на пустое место удалась")
	}
	if b, _ := os.ReadFile(filepath.Join(r.Path, "old.txt")); string(b) != "прежнее" {
		t.Error("прежняя программа не вернулась")
	}
}
