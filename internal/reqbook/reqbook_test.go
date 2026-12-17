package reqbook

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/TimurTurdyev/tim/internal/httpreq"
)

func place(t *testing.T) string {
	t.Helper()
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("TIM_CONFIG", filepath.Join(home, "conf", "config.toml"))
	t.Setenv("TIM_STATE_DIR", filepath.Join(home, "state"))
	return filepath.Dir(Path())
}

func must[T any](v T, err error) func(t *testing.T) T {
	return func(t *testing.T) T {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
		return v
	}
}

func TestStale(t *testing.T) {
	place(t)
	c := must(SaveCollection(Collection{Name: "shop"}))(t)
	one := Request{Collection: c.ID, Name: "list", Template: httpreq.Template{Method: "GET", URL: "{{base}}/a"}}
	first := must(SaveRequest(one))(t)
	if _, err := SaveRequest(one); !errors.Is(err, ErrBusy) {
		t.Errorf("второе такое же имя: %v", err)
	}
	second := must(SaveRequest(first))(t)
	if _, err := SaveRequest(first); !errors.Is(err, ErrStale) {
		t.Errorf("опоздавшая правка: %v", err)
	}
	if err := DropRequest(first.Mark); !errors.Is(err, ErrStale) {
		t.Errorf("опоздавшее удаление: %v", err)
	}
	if err := DropCollection(c.Mark, nil); !errors.Is(err, ErrStale) {
		t.Errorf("коллекция с невиданным запросом: %v", err)
	}
	if err := DropRequest(second.Mark); err != nil {
		t.Fatal(err)
	}
	again := must(SaveRequest(one))(t)
	if again.ID == first.ID {
		t.Error("созданный заново получил старый номер")
	}
	if _, err := SaveRequest(second); !errors.Is(err, ErrStale) {
		t.Errorf("правка удаленного: %v", err)
	}
	if err := DropCollection(c.Mark, []Mark{again.Mark}); err != nil {
		t.Error(err)
	}
	if b := must(Load())(t); len(b.Requests)+len(b.Collections) != 0 {
		t.Errorf("%+v", b)
	}
}

func TestNoSecretsOnDisk(t *testing.T) {
	dir := place(t)
	c := must(SaveCollection(Collection{Name: "a"}))(t)
	must(SaveRequest(Request{Collection: c.ID, Name: "r", Template: httpreq.Template{Method: "GET", URL: "http://a.test", Auth: httpreq.Auth{Kind: "bearer", Value: "SEEN"}, Headers: []httpreq.Pair{{Name: "Cookie", Value: "SEEN"}}}}))(t)
	must(SaveEnv(Env{Name: "dev", Vars: []httpreq.Var{{Name: "t", Value: "SEEN", Secret: true}, {Name: "base", Value: "http://a.test"}}}))(t)
	for _, bad := range []string{"http://u:p@a.test", "x{{y}}"} {
		if _, err := SaveEnv(Env{Name: "bad", Vars: []httpreq.Var{{Name: "v", Value: bad}}}); err == nil {
			t.Errorf("%s принят", bad)
		}
	}
	files, _ := os.ReadDir(dir)
	for _, f := range files {
		data, _ := os.ReadFile(filepath.Join(dir, f.Name()))
		if st, _ := f.Info(); strings.Contains(string(data), "SEEN") || st.Mode().Perm() != 0o600 {
			t.Errorf("%s: %v\n%s", f.Name(), st.Mode(), data)
		}
	}
	if len(files) != 1 {
		t.Errorf("лишние файлы: %v", files)
	}
}

func TestUnsafePlaces(t *testing.T) {
	spoil := map[string]func(dir, book string) error{
		"права файла":    func(_, book string) error { return os.Chmod(book, 0o644) },
		"права каталога": func(dir, _ string) error { return os.Chmod(dir, 0o755) },
		"второе имя":     func(dir, book string) error { return os.Link(book, dir+"-link") },
		"ссылка вместо файла": func(dir, book string) error {
			return errors.Join(os.Rename(book, dir+"-real"), os.Symlink(dir+"-real", book))
		},
		"ссылка вместо каталога": func(dir, _ string) error {
			return errors.Join(os.Rename(dir, dir+"-real"), os.Symlink(dir+"-real", dir))
		},
		"повреждено":     func(_, book string) error { return os.WriteFile(book, []byte("{\"schema\":"), 0o600) },
		"незнакомое":     func(_, book string) error { return os.WriteFile(book, []byte(`{"schema":"tim.requests/2"}`), 0o600) },
		"пустой файл":    func(_, book string) error { return os.WriteFile(book, nil, 0o600) },
		"каталог-двойня": func(_, book string) error { return errors.Join(os.Remove(book), os.Mkdir(book, 0o700)) },
	}
	for name, how := range spoil {
		t.Run(name, func(t *testing.T) {
			dir := place(t)
			must(SaveCollection(Collection{Name: "a"}))(t)
			if err := how(dir, Path()); err != nil {
				t.Fatal(err)
			}
			before, _ := os.ReadFile(Path())
			if _, err := Load(); err == nil {
				t.Error("прочитано")
			}
			if _, err := SaveCollection(Collection{Name: "b"}); err == nil {
				t.Error("записано")
			}
			if after, _ := os.ReadFile(Path()); string(after) != string(before) {
				t.Error("файл изменен")
			}
		})
	}
}

func TestTogether(t *testing.T) {
	place(t)
	var wg sync.WaitGroup
	for i := range 20 {
		wg.Go(func() {
			if _, err := SaveCollection(Collection{Name: "c" + string(rune('a'+i))}); err != nil {
				t.Error(err)
			}
			if err := Record("", Run{Method: "GET", Outcome: OutcomeAnswer, From: "cli"}); err != nil {
				t.Error(err)
			}
		})
	}
	wg.Wait()
	if b := must(Load())(t); len(b.Collections) != 20 {
		t.Errorf("правки потерялись: %d", len(b.Collections))
	}
	if h := must(History())(t); len(h) != 20 {
		t.Errorf("запуски потерялись: %d", len(h))
	}
}

func TestHistory(t *testing.T) {
	place(t)
	c := must(SaveCollection(Collection{Name: "a"}))(t)
	r := must(SaveRequest(Request{Collection: c.ID, Name: "r", Template: httpreq.Template{Method: "GET", URL: "http://a.test"}}))(t)
	e := must(SaveEnv(Env{Name: "dev"}))(t)
	epoch := Begin()
	run := Run{Method: "GET", Outcome: OutcomeAnswer, Request: &r.Mark, Env: &e.Mark}
	if err := Record(epoch, run); err != nil {
		t.Fatal(err)
	}
	must(SaveRequest(r))(t)
	if err := DropEnv(e.Mark); err != nil {
		t.Fatal(err)
	}
	must(SaveEnv(Env{Name: "dev"}))(t)
	past := must(Load())(t).Tie(must(History())(t))
	if past[0].Template.State != "changed" || past[0].Template.Name != "a/r" || past[0].Environment.State != "gone" {
		t.Errorf("%+v %+v", past[0].Template, past[0].Environment)
	}
	if err := ClearHistory(); err != nil {
		t.Fatal(err)
	}
	if err := Record(epoch, run); err != nil {
		t.Fatal(err)
	}
	if h := must(History())(t); len(h) != 0 {
		t.Error("запрос, начатый до очистки, вернул запись")
	}
	for range keepRuns + 5 {
		if err := Record(Begin(), run); err != nil {
			t.Fatal(err)
		}
	}
	if h := must(History())(t); len(h) != keepRuns {
		t.Error(len(h))
	}
}
