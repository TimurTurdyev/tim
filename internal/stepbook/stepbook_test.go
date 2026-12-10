package stepbook

import (
	"encoding/json"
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
	for _, bad := range []string{"", "{", string(good) + "x", string(good) + "]", string(good) + "}\n", string(good) + string(good), strings.Replace(string(good), "tool-recipes/1", "tool-recipes/2", 1), strings.Replace(string(good), `"recipes"`, `"extra": 1, "recipes"`, 1), strings.TrimSuffix(string(good), "}\n") + `,"recipes":[]}`, strings.TrimSuffix(string(good), "}\n") + `,"Recipe\u017f":[]}`} {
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
	var f file
	if err := json.Unmarshal(good, &f); err != nil {
		t.Fatal(err)
	}
	f.Recipes = append(f.Recipes, json.RawMessage(strings.Replace(string(f.Recipes[0]), `"a"`, `"A"`, 1)))
	twins, _ := json.Marshal(f)
	if err := os.WriteFile(path, twins, 0o600); err != nil {
		t.Fatal(err)
	}
	r, _ = Find("a")
	if _, err := Save("b", one, ""); err == nil || r.Name != "" || Delete("a", "x") == nil {
		t.Error("файл с двумя одинаковыми именами принят")
	}
	if now, _ := os.ReadFile(path); string(now) != string(twins) {
		t.Error("файл с двумя одинаковыми именами изменен")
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

// Все, что записалось, читается обратно: предел считается вместе с последним переносом строки.
func TestLimitReadsBack(t *testing.T) {
	path := place(t)
	r, err := Save("a", one, "")
	must(t, r, err)
	small, _ := os.ReadFile(path)
	r, err = Save("b", one, "")
	must(t, r, err)
	both, _ := os.ReadFile(path)
	fits := maxFile - len(both) - len("\"pad\": \"\",\n      ") // чужое поле любой длины остается в файле, им и добиваем до предела
	pad := func(n int) []byte {
		return []byte(strings.Replace(string(small), `"rev"`, `"pad": "`+strings.Repeat("x", n)+`", "rev"`, 1))
	}
	saved := 0
	for n := fits - 2; n <= fits+2; n++ {
		if err := os.WriteFile(path, pad(n), 0o600); err != nil {
			t.Fatal(err)
		}
		_, err := Save("b", one, "")
		list, bad := List()
		if bad != nil {
			t.Fatalf("запас %d: файл не читается: %v", fits-n, bad)
		}
		if err == nil {
			saved++
		}
		if (err == nil) != (len(list) == 2) {
			t.Errorf("запас %d: %v, рецептов %d", fits-n, err, len(list))
		}
	}
	if saved != 3 {
		t.Error("граница не там: записано", saved)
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
