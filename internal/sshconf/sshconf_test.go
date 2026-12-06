package sshconf

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const sample = `# общие
IdentitiesOnly yes

# магазин
Host shop
    HostName 203.0.113.10
    User deploy

# старый вход
Host shop-root
	hostname = 203.0.113.10
	USER root # тут был пароль hunter2
	Port 2222

Host git "quoted" mask*
    HostName git.example.com
Host twice
    HostName 192.0.2.1
Host twice
    User other
Host key
    HostName 192.0.2.2
    IdentityFile ~/.ssh/secret-key
    TokenOfMine hunter2
Match exec "touch /tmp/never"
    User hidden
Host late
    HostName 192.0.2.3
Host *
    User common
`

func home(t *testing.T, text string) string {
	t.Helper()
	dir := t.TempDir()
	t.Setenv("HOME", dir)
	t.Setenv("TIM_STATE_DIR", filepath.Join(dir, "state"))
	if err := os.Mkdir(filepath.Join(dir, ".ssh"), 0o700); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, ".ssh", "config")
	put(t, path, text)
	return path
}

func put(t *testing.T, path, text string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}
}

func text(t *testing.T, path string) string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func TestList(t *testing.T) {
	home(t, sample)
	list, err := List()
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]Entry{}
	for _, e := range list {
		got[e.Alias] = e
	}
	if e := got["shop"]; e.Address() != "203.0.113.10:22" || e.User != "deploy" || e.Line != 5 || e.Unsure || e.Hand+e.HandDrop != "" {
		t.Errorf("shop: %+v", e)
	}
	if e := got["shop-root"]; e.Address() != "203.0.113.10:2222" || e.User != "root" || e.Hand != "" || e.HandDrop == "" {
		t.Errorf("shop-root: %+v", e)
	}
	for _, a := range []string{"git", "quoted", "twice", "key"} {
		if e := got[a]; e.Hand == "" || e.HandDrop == "" {
			t.Errorf("%s должна правиться руками: %+v", a, e)
		}
	}
	// Условие Match не выполняется, поэтому итог только вероятный.
	if e := got["late"]; e.User != "common" || !e.Unsure || len(e.Notes) == 0 {
		t.Errorf("late: %+v", e)
	}
	if _, ok := got["mask*"]; ok {
		t.Error("маска попала в записи")
	}
	if all, _ := json.Marshal(list); strings.Contains(string(all), "hunter2") || strings.Contains(string(all), "TokenOfMine") ||
		strings.Contains(string(all), "secret-key") {
		t.Errorf("наружу вышло лишнее: %s", all)
	}
}

func TestEdit(t *testing.T) {
	cases := []struct{ name, in, host, user, port, want string }{
		{"обычная", "Host a\n  HostName 192.0.2.1\n  User x\n", "192.0.2.9", "", "", "Host a\n  HostName 192.0.2.9\n  User x\n"},
		{"crlf и равно", "HOST a\r\n\thostname=192.0.2.1  \r\n  # дальше\r\n", "h.example.com", "", "", "HOST a\r\n\thostname=h.example.com  \r\n  # дальше\r\n"},
		{"без перевода строки", "Host a\nPort 22", "", "", "2200", "Host a\nPort 2200"},
		{"комментарий рядом", "Host a\nUser x # был y\nHostName 192.0.2.1\n", "192.0.2.2", "z", "", "Host a\nUser z # был y\nHostName 192.0.2.2\n"},
		{"длинная строка", "#" + strings.Repeat("x", 200000) + "\nHost a\nUser x\n", "", "y", "", "#" + strings.Repeat("x", 200000) + "\nHost a\nUser y\n"},
	}
	for _, c := range cases {
		path := home(t, c.in)
		if err := os.Chmod(path, 0o640); err != nil {
			t.Fatal(err)
		}
		edit := func() (Plan, error) { return Edit("a", c.host, c.user, c.port) }
		p, err := edit()
		if err != nil {
			t.Errorf("%s: %v", c.name, err)
			continue
		}
		done, err := Apply(p.Code, edit)
		if err != nil || text(t, path) != c.want {
			t.Errorf("%s: %v\n%.200q", c.name, err, text(t, path))
			continue
		}
		if info, _ := os.Stat(path); info.Mode().Perm() != 0o640 {
			t.Errorf("%s: права стали %v", c.name, info.Mode())
		}
		if info, err := os.Stat(done.Backup); err != nil || info.Mode().Perm() != 0o600 || text(t, done.Backup) != c.in {
			t.Errorf("%s: копия не та: %v", c.name, err)
		}
		// Повтор той же команды не должен ничего менять.
		if _, err := Apply(p.Code, edit); err == nil {
			t.Errorf("%s: код сработал дважды", c.name)
		}
		if left, _ := os.ReadDir(filepath.Dir(path)); len(left) != 1 {
			t.Errorf("%s: рядом остались файлы: %v", c.name, left)
		}
	}
}

func TestEditRefuses(t *testing.T) {
	home(t, "Host a\nHostName 192.0.2.1\nUser x\n")
	for _, v := range [][3]string{
		{"-oProxyCommand=x", "", ""}, {"a b", "", ""}, {"a\nProxyCommand x", "", ""}, {"%h", "", ""}, {"", "x\"", ""}, {"", "", "22"}, {"192.0.2.1", "x", ""},
	} {
		if p, err := Edit("a", v[0], v[1], v[2]); err == nil {
			t.Errorf("%q приняты: %+v", v, p.Diff)
		}
	}
	home(t, sample)
	if p, err := Edit("shop-root", "", "admin", ""); err != nil || strings.Contains(p.Diff[0].Text, "hunter2") {
		t.Errorf("комментарий попал в разницу: %v %v", err, p.Diff)
	}
}

func TestRemove(t *testing.T) {
	path := home(t, sample)
	drop := func() (Plan, error) { return Remove("shop") }
	p, err := drop()
	if err != nil || len(p.Diff) != 3 || p.Diff[0].Line != 5 {
		t.Fatalf("%v %+v", err, p.Diff)
	}
	if _, err := Apply(p.Code, drop); err != nil {
		t.Fatal(err)
	}
	want := strings.Replace(sample, "Host shop\n    HostName 203.0.113.10\n    User deploy\n", "", 1)
	if got := text(t, path); got != want {
		t.Errorf("задето чужое:\n%s", got)
	}
	for _, a := range []string{"shop-root", "git", "twice", "key", "нет"} {
		if _, err := Remove(a); err == nil {
			t.Errorf("%s удалилась бы", a)
		}
	}
}

func TestChangedUnderHand(t *testing.T) {
	const in = "Host a\nHostName 192.0.2.1\n"
	const other = "Host a\nHostName 192.0.2.7\n"
	edit := func() (Plan, error) { return Edit("a", "192.0.2.9", "", "") }
	replace := func(path string) {
		info, _ := os.Stat(path)
		put(t, path+".new", other)
		_ = os.Rename(path+".new", path)
		_ = os.Chtimes(path, info.ModTime(), info.ModTime())
	}
	inPlace := func(path string) {
		info, _ := os.Stat(path)
		put(t, path, other)
		_ = os.Chtimes(path, info.ModTime(), info.ModTime())
	}
	defer func() { beforeSwap = func() {} }()
	for name, change := range map[string]func(string){"подмена": replace, "на месте": inPlace} {
		path := home(t, in)
		p, err := edit()
		if err != nil {
			t.Fatal(err)
		}
		change(path)
		if _, err := Apply(p.Code, edit); !errors.Is(err, ErrChanged) || text(t, path) != other {
			t.Errorf("%s до записи: %v %q", name, err, text(t, path))
		}
		put(t, path, in)
		p, _ = edit()
		beforeSwap = func() { change(path) }
		_, err = Apply(p.Code, edit)
		beforeSwap = func() {}
		if left, _ := os.ReadDir(filepath.Dir(path)); !errors.Is(err, ErrChanged) || text(t, path) != other || len(left) != 1 {
			t.Errorf("%s во время записи: %v %q, файлов %d", name, err, text(t, path), len(left))
		}
	}
}

func TestLinksAndFailures(t *testing.T) {
	const in = "Host a\nHostName 192.0.2.1\n"
	edit := func() (Plan, error) { return Edit("a", "192.0.2.9", "", "") }

	path := home(t, in)
	real := path + ".real"
	_ = os.Rename(path, real)
	_ = os.Symlink(real, path)
	if list, _ := List(); len(list) != 1 || list[0].Hand == "" {
		t.Errorf("ссылка: %+v", list)
	}
	_ = os.Remove(path)
	_ = os.Link(real, path)
	if _, err := edit(); err == nil {
		t.Error("жесткая ссылка правится")
	}

	path = home(t, in)
	p, _ := edit()
	put(t, os.Getenv("TIM_STATE_DIR"), "не папка")
	if _, err := Apply(p.Code, edit); err == nil || text(t, path) != in {
		t.Errorf("без копии записал: %v", err)
	}

	path = home(t, in)
	p, _ = edit()
	_ = os.Chmod(filepath.Dir(path), 0o500)
	_, err := Apply(p.Code, edit)
	_ = os.Chmod(filepath.Dir(path), 0o700)
	if err == nil || text(t, path) != in {
		t.Errorf("запись в закрытую папку: %v", err)
	}
}

func TestStoreIsLink(t *testing.T) {
	const in = "Host a\nHostName 192.0.2.1\n"
	edit := func() (Plan, error) { return Edit("a", "192.0.2.9", "", "") }
	path := home(t, in)
	other := t.TempDir()
	_ = os.Chmod(other, 0o755)
	_ = os.MkdirAll(os.Getenv("TIM_STATE_DIR"), 0o755)
	_ = os.Symlink(other, filepath.Join(os.Getenv("TIM_STATE_DIR"), storeName))
	p, _ := edit()
	_, err := Apply(p.Code, edit)
	info, _ := os.Stat(other)
	if left, _ := os.ReadDir(other); err == nil || text(t, path) != in || info.Mode().Perm() != 0o755 || len(left) != 0 {
		t.Errorf("задета чужая папка: %v, права %v, файлов %d", err, info.Mode(), len(left))
	}
}

// Занятое имя временного файла - чужое, его не трогают.
func TestTwinKeepsForeign(t *testing.T) {
	path := home(t, "Host a\nHostName 192.0.2.1\n")
	p, err := Edit("a", "192.0.2.9", "", "")
	if err != nil {
		t.Fatal(err)
	}
	foreign := path + "-чужой"
	put(t, foreign, "мое")
	dir, err := os.Open(filepath.Dir(path))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = dir.Close() }()
	if err := p.twin(int(dir.Fd()), "config", filepath.Base(foreign)); err == nil || text(t, foreign) != "мое" {
		t.Errorf("чужой файл: %v", err)
	}
}
