package safefile

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func start(t *testing.T, text string) Place {
	t.Helper()
	t.Setenv("TIM_STATE_DIR", t.TempDir())
	p := Place{Path: filepath.Join(t.TempDir(), "conf"), Name: "~/conf", Store: "conf-backup"}
	if text != "" {
		if err := os.WriteFile(p.Path, []byte(text), 0o640); err != nil {
			t.Fatal(err)
		}
	}
	return p
}

func to(p Place, next string) func() (Change, error) {
	return func() (Change, error) {
		f, err := p.ReadOrNone()
		return Change{f, []byte(next), f.Code([]byte(next))}, err
	}
}

func text(p Place) string {
	data, _ := os.ReadFile(p.Path)
	return string(data)
}

// Файла не было: он появляется целиком, а появившийся раньше чужой остается.
func TestCreate(t *testing.T) {
	p := start(t, "")
	c, err := to(p, "новое")()
	if err != nil {
		t.Fatal(err)
	}
	if done, err := p.Apply(c.Code, to(p, "новое")); err != nil || text(p) != "новое" || done.Backup != "" {
		t.Errorf("%v %+v %q", err, done, text(p))
	}
	if err := p.create([]byte("поверх")); !errors.Is(err, ErrChanged) || text(p) != "новое" {
		t.Errorf("чужой файл затерт: %v %q", err, text(p))
	}
	if left, _ := os.ReadDir(filepath.Dir(p.Path)); len(left) != 1 {
		t.Errorf("осталось файлов: %d", len(left))
	}
	_ = os.Remove(p.Path)
	_ = os.Symlink(p.Path+".нет", p.Path)
	if _, err := p.ReadOrNone(); err == nil {
		t.Error("ссылка в никуда принята за пустое место")
	}
}

// Файл правит другой tim: ждать недолго, ничего не писать, а после него - снова можно.
func TestHeldByOther(t *testing.T) {
	was := holdFor
	holdFor = 50 * time.Millisecond
	defer func() { holdFor = was }()
	p := start(t, "старое")
	c, _ := to(p, "новое")()
	release, err := p.Hold()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := p.Apply(c.Code, to(p, "новое")); err == nil || text(p) != "старое" {
		t.Errorf("записал поверх чужой правки: %v", err)
	}
	release()
	done, err := p.Apply(c.Code, to(p, "новое"))
	info, _ := os.Stat(p.Path)
	if err != nil || text(p) != "новое" || info.Mode().Perm() != 0o640 {
		t.Fatalf("%v %q %v", err, text(p), info.Mode())
	}
	if copied, err := os.Stat(done.Backup); err != nil || copied.Mode().Perm() != 0o600 {
		t.Errorf("копия: %v", err)
	}
}

// Занятое имя временного файла - чужое, его не трогают.
func TestTwinKeepsForeign(t *testing.T) {
	p := start(t, "старое")
	c, _ := to(p, "новое")()
	foreign := p.Path + "-чужой"
	if err := os.WriteFile(foreign, []byte("мое"), 0o600); err != nil {
		t.Fatal(err)
	}
	dir, err := os.Open(filepath.Dir(p.Path))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = dir.Close() }()
	err = c.twin(int(dir.Fd()), "conf", filepath.Base(foreign))
	if left, _ := os.ReadFile(foreign); err == nil || string(left) != "мое" {
		t.Errorf("чужой файл: %v", err)
	}
}

// Запись не состоялась: команды возврата нет, она затерла бы чужую правку.
func TestNothingToRestore(t *testing.T) {
	defer func() { BeforeSwap = func() {} }()
	p := start(t, "было\n")
	c, err := to(p, "мое\n")()
	if err != nil {
		t.Fatal(err)
	}
	BeforeSwap = func() { _ = os.WriteFile(p.Path, []byte("чужое\n"), 0o600) }
	done, err := p.Apply(c.Code, to(p, "мое\n"))
	if !errors.Is(err, ErrChanged) || done != (Done{}) || text(p) != "чужое\n" {
		t.Errorf("%+v %v %q", done, err, text(p))
	}
}

// Файла нет, а его папка - ссылка: через нее не создается.
func TestCreateThroughLink(t *testing.T) {
	root := t.TempDir()
	if err := os.Mkdir(filepath.Join(root, "real"), 0o700); err != nil {
		t.Fatal(err)
	}
	_ = os.Symlink("real", filepath.Join(root, "alias"))
	f, err := Place{Path: filepath.Join(root, "alias", "x"), Name: "alias/x", Store: "s"}.ReadOrNone()
	if err != nil || f.Hand == "" {
		t.Errorf("%+v %v", f, err)
	}
	if err := f.place.create([]byte("x")); err == nil {
		t.Error("папку подменили ссылкой после проверки, а файл создан")
	}
}
