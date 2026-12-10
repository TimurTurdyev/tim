package stepbook

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/TimurTurdyev/tim/internal/kit"
)

var one, two = []kit.Step{{Tool: "json"}}, []kit.Step{{Tool: "xml"}}

func place(t *testing.T) string {
	t.Setenv("TIM_CONFIG", filepath.Join(t.TempDir(), "tim", "config.toml"))
	return Path()
}

func must(t *testing.T, r Recipe, err error) Recipe {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
	return r
}

func TestStaleCopies(t *testing.T) {
	place(t)
	r, err := Save("Разбор", one, "")
	old := must(t, r, err)
	if _, err := Save("разбор", two, ""); !errors.Is(err, ErrBusy) {
		t.Error(err)
	}
	r, err = Save("Разбор", two, old.Rev)
	fresh := must(t, r, err)
	if _, err := Save("Разбор", one, old.Rev); !errors.Is(err, ErrStale) {
		t.Error(err)
	}
	if err := Delete("Разбор", old.Rev); !errors.Is(err, ErrStale) {
		t.Error(err)
	}
	if err := Delete("Разбор", fresh.Rev); err != nil {
		t.Error(err)
	}
	if _, err := Save("Разбор", one, fresh.Rev); !errors.Is(err, ErrStale) {
		t.Error("удаленный рецепт воскрес", err)
	}
	r, err = Save("Разбор", two, "")
	must(t, r, err)
	for _, rev := range []string{old.Rev, fresh.Rev} {
		if err := Delete("Разбор", rev); !errors.Is(err, ErrStale) {
			t.Error("старая версия тронула новый рецепт", err)
		}
	}
}

func TestBrokenFileStays(t *testing.T) {
	path := place(t)
	r, err := Save("a", one, "")
	must(t, r, err)
	good, _ := os.ReadFile(path)
	for _, bad := range []string{"", "{", string(good) + "x", strings.Replace(string(good), "tool-recipes/1", "tool-recipes/2", 1), strings.Replace(string(good), `"recipes"`, `"extra": 1, "recipes"`, 1)} {
		if err := os.WriteFile(path, []byte(bad), 0o600); err != nil {
			t.Fatal(err)
		}
		if _, err := Save("b", one, ""); err == nil {
			t.Errorf("записано поверх %q", bad)
		}
		if now, _ := os.ReadFile(path); string(now) != bad {
			t.Errorf("файл изменен: %q", now)
		}
	}
	newer := strings.Replace(string(good), `"tool": "json"`, `"tool": "future", "speed": 9`, 1)
	if err := os.WriteFile(path, []byte(newer), 0o600); err != nil {
		t.Fatal(err)
	}
	r, err = Save("b", two, "")
	must(t, r, err)
	if now, _ := os.ReadFile(path); !strings.Contains(string(now), `"speed": 9`) {
		t.Errorf("чужой рецепт испорчен: %s", now)
	}
	if r, _ := Find("a"); r.Broken == "" || len(r.Steps) != 0 {
		t.Errorf("%+v", r)
	}
	for _, name := range []string{"", " ", "-x", "a/b", "a\nb", strings.Repeat("я", 61)} {
		if _, err := Save(name, one, ""); err == nil {
			t.Errorf("имя принято: %q", name)
		}
	}
}

// Несколько процессов пишут разные рецепты сразу: не теряется ни один. За одно имя выигрывает ровно один.
func TestProcesses(t *testing.T) {
	const crowd, each = 6, 8
	if id := os.Getenv("RECIPES_CHILD"); id != "" {
		for i := range each {
			if _, err := Save(fmt.Sprintf("r%s-%d", id, i), one, ""); err != nil {
				t.Fatal(err)
			}
		}
		if _, err := Save("общий", one, os.Getenv("RECIPES_REV")); err == nil {
			fmt.Println("ПЕРВЫЙ")
		} else if !errors.Is(err, ErrStale) {
			t.Fatal(err)
		}
		return
	}
	place(t)
	r, err := Save("общий", two, "")
	must(t, r, err)
	outs := make(chan string, crowd)
	for i := range crowd {
		go func() {
			c := exec.Command(os.Args[0], "-test.run=^TestProcesses$", "-test.v")
			c.Env = append(os.Environ(), fmt.Sprintf("RECIPES_CHILD=%d", i), "RECIPES_REV="+r.Rev)
			b, err := c.CombinedOutput()
			outs <- fmt.Sprint(string(b), err)
		}()
	}
	first := 0
	for range crowd {
		o := <-outs
		first += strings.Count(o, "ПЕРВЫЙ")
		if strings.Contains(o, "FAIL") {
			t.Error(o)
		}
	}
	list, err := List()
	if err != nil || len(list) != crowd*each+1 || first != 1 {
		t.Errorf("рецептов %d, первых %d, %v", len(list), first, err)
	}
}
