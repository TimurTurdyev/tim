package history

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/TimurTurdyev/tim/report"
)

func at(min int) time.Time {
	return time.Date(2026, 5, 1, 12, 0, 0, 0, time.UTC).Add(time.Duration(min) * time.Minute)
}

func check(asked, done int, level report.Level, text string) Event {
	return Event{Kind: Check, From: App, Asked: at(asked), At: at(done), Items: []Item{{Name: "сайт", Level: level, Text: text}}}
}

func add(t *testing.T, host string, list ...Event) {
	t.Helper()
	for _, e := range list {
		if err := Add(host, e.Asked, e); err != nil {
			t.Fatal(err)
		}
	}
}

func told(t *testing.T, host string) string {
	t.Helper()
	list, err := List(host)
	if err != nil {
		t.Fatal(err)
	}
	var out []string
	for _, e := range list {
		out = append(out, e.Items[0].Text+"("+strings.Join(e.Changes, "; ")+")")
	}
	return strings.Join(out, " ")
}

// Порядок и отличия - по времени вопроса: поздний ответ на старый вопрос не выдается за новость.
func TestOrder(t *testing.T) {
	t.Setenv("TIM_STATE_DIR", t.TempDir())
	add(t, "shop.invalid", check(1, 1, report.OK, "200"), check(3, 4, report.Bad, "503"), check(2, 5, report.OK, "200"), check(6, 6, report.Skip, "-"), check(7, 7, report.Bad, "503"), check(8, 8, report.OK, "200"))
	if got := told(t, "shop.invalid"); got != "200(сайт: 503 -> 200) 503() -() 503(сайт: 200 -> 503) 200() 200()" {
		t.Error(got)
	}
	add(t, "days.invalid", check(1, 1, report.OK, "60 дн"), check(2, 2, report.OK, "59 дн"), check(3, 3, report.OK, "90 дн"), check(4, 4, report.Warn, "20 дн"))
	if got := told(t, "days.invalid"); got != "20 дн(сайт: 90 дн -> 20 дн) 90 дн(сайт: 59 дн -> 90 дн) 59 дн() 60 дн()" {
		t.Error(got)
	}
}

// Сайт убрали и добавили снова, пока шел запрос: его ответ относится к прежней записи и не нужен.
func TestRemoved(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("TIM_STATE_DIR", dir)
	now := time.Now()
	old := Event{Kind: Check, Asked: now.Add(-time.Second), At: now, Items: []Item{{Name: "сайт", Text: "200"}}}
	if err := Remove("shop.invalid", filepath.Join(dir, "checks")); err != nil {
		t.Fatal(err)
	}
	add(t, "shop.invalid", old)
	add(t, "other.invalid", old)
	fresh := old
	fresh.Asked = time.Now().Add(time.Second)
	fresh.Items = []Item{{Name: "сайт", Text: "301"}}
	add(t, "shop.invalid", fresh)
	if a, b := told(t, "shop.invalid"), told(t, "other.invalid"); a != "301()" || b != "200()" {
		t.Errorf("%q %q", a, b)
	}
}

func TestLimits(t *testing.T) {
	t.Setenv("TIM_STATE_DIR", t.TempDir())
	total := func() (n, files int) {
		list, _ := filepath.Glob(filepath.Join(dir(), "*.json"))
		for _, f := range list {
			events, err := read(f)
			if err != nil {
				t.Fatal(err)
			}
			n += len(events)
		}
		return n, len(list)
	}
	full := func(from int) []Event {
		var list []Event
		for i := range perSite {
			list = append(list, check(from+i, from+i, report.OK, "200"))
		}
		return list
	}
	for i := range 20 {
		if err := write(filepath.Join(dir(), fmt.Sprintf("s%d.json", i)), full(i*1000)); err != nil {
			t.Fatal(err)
		}
	}
	add(t, "s19", check(99999, 99999, report.OK, "200"))
	if n, _ := total(); n != perAll {
		t.Errorf("один сайт держит больше %d: всего %d", perSite, n)
	}
	add(t, "new", full(50000)...)
	n, files := total()
	if n != perAll || files != 20 {
		t.Errorf("всего %d в %d файлах: самый старый сайт должен был уйти", n, files)
	}
}

// Окно и tim в терминале пишут разом; битый файл не стирается.
func TestShared(t *testing.T) {
	t.Setenv("TIM_STATE_DIR", t.TempDir())
	var wg sync.WaitGroup
	for i := range 20 {
		wg.Go(func() { _ = Add("shop.invalid", at(i), check(i, i, report.OK, fmt.Sprint(i))) })
	}
	wg.Wait()
	list, err := List("shop.invalid")
	if err != nil || len(list) != 20 || !slices.IsSortedFunc(list, func(a, b Event) int { return earlier(b, a) }) {
		t.Errorf("%d событий, %v", len(list), err)
	}
	path := filepath.Join(dir(), "shop.invalid.json")
	if err := os.WriteFile(path, []byte("[{"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := Add("shop.invalid", at(1), check(1, 1, report.OK, "200")); err == nil {
		t.Error("битый журнал перезаписан")
	}
}
