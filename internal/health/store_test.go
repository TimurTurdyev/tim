package health

import (
	"strconv"
	"sync"
	"testing"
	"time"

	"github.com/TimurTurdyev/tim/internal/cache"
	"github.com/TimurTurdyev/tim/internal/level"
)

// Регрессия: уровень писался в кэш словом, а читался числом - кэш проверок не читался вовсе.
func TestSavedRowRoundTrip(t *testing.T) {
	t.Setenv("TIM_STATE_DIR", t.TempDir())
	SaveRows([]Row{{Name: "shop", Checks: []Check{{Name: "почта", Level: level.Bad, Text: "плохо"}}}})
	got, ok := SavedRow("shop")
	if !ok || got.Get("почта").Level != level.Bad {
		t.Fatalf("из кэша: %+v %v", got, ok)
	}
	// Несделанная проверка не стирает прежний ответ.
	SaveRows([]Row{{Name: "shop", Checks: []Check{{Name: "git", Level: level.OK}, {Name: "почта", Level: level.Skip}}}})
	got, _ = SavedRow("shop")
	if got.Get("почта").Level != level.Bad || got.Get("git").Level != level.OK {
		t.Errorf("после несделанной проверки: %+v", got.Checks)
	}
}

// Отдельная проверка меняет только себя: чужая давность цела, свежее старым не затирается, неполное не прячет беду.
func TestSaveCheck(t *testing.T) {
	t.Setenv("TIM_STATE_DIR", t.TempDir())
	round := time.Now().Add(-5 * time.Hour).Round(0)
	mail := func(l level.Level, text string, at time.Time) Check {
		return Check{Name: "почта", Level: l, Text: text, At: at}
	}
	start := func(name string) {
		row := Row{Name: name, Checks: []Check{{Name: "сайт", Level: level.Bad, Text: "503"}, mail(level.Bad, "нет SPF", round)}}
		if err := cache.StoreAt(cache.Path(checksDir(), name), row, 0o644, round); err != nil {
			t.Fatal(err)
		}
	}
	partial := func(c Check) Check { c.Unread = "DMARC"; return c }
	later := round.Add(time.Hour)
	for i, c := range []struct {
		name  string
		fresh Check
		want  string
	}{
		{"исправлено", mail(level.OK, "ок", later), "ок"},
		{"ответа нет", partial(mail(level.Skip, "-", later)), "нет SPF, повтор"},
		{"старше записанного", partial(mail(level.Skip, "-", round.Add(-time.Hour))), "нет SPF"},
		{"старше записанного без сбоя", mail(level.OK, "ок", round.Add(-time.Hour)), "нет SPF"},
		{"неполно и легче", partial(mail(level.Warn, "нет DKIM", later)), "нет SPF, повтор"},
	} {
		name := "s" + strconv.Itoa(i)
		start(name)
		SaveCheck(name, c.fresh)
		got, _ := SavedRow(name)
		text := got.Get("почта").Text
		if r := got.Get("почта").Retry; r != nil && r.At.Equal(later) {
			text += ", повтор"
		}
		if text != c.want || !got.At.Equal(round) || got.Get("сайт").Text != "503" {
			t.Errorf("%s: %+v в %v", c.name, got.Checks, got.At)
		}
	}

	// Запись прежней версии: у почты своего времени нет, верна давность всей записи.
	SaveRows([]Row{{Name: "legacy", Checks: []Check{{Name: "почта", Level: level.OK, Text: "ок"}}}})
	SaveCheck("legacy", mail(level.Bad, "нет SPF", later))
	if got, _ := SavedRow("legacy"); got.Get("почта").Text != "ок" {
		t.Errorf("запоздалый разбор стер свежий обход: %+v", got.Checks)
	}

	start("round")
	SaveCheck("round", mail(level.OK, "ок", later))
	SaveRows([]Row{{Name: "round", Checks: []Check{{Name: "сайт", Level: level.OK, Text: "200"}, mail(level.Bad, "нет SPF", later.Add(-time.Minute))}}})
	if got, _ := SavedRow("round"); got.Get("почта").Text != "ок" || got.Get("сайт").Text != "200" {
		t.Errorf("обход, начатый раньше разбора: %+v", got.Checks)
	}
	SaveRows([]Row{{Name: "round", Checks: []Check{mail(level.Bad, "нет DMARC", later.Add(time.Minute))}}})
	if got, _ := SavedRow("round"); got.Get("почта").Text != "нет DMARC" {
		t.Errorf("обход, начатый позже разбора: %+v", got.Checks)
	}
}

// Окно и tim check пишут одну запись разом: ни одна проверка не пропадает.
func TestSaveCheckTogether(t *testing.T) {
	t.Setenv("TIM_STATE_DIR", t.TempDir())
	SaveRows([]Row{{Name: "shop", Checks: []Check{{Name: "сайт", Level: level.OK, Text: "200"}}}})
	var wg sync.WaitGroup
	for i := range 40 {
		wg.Go(func() { SaveCheck("shop", Check{Name: strconv.Itoa(i), Level: level.OK, At: time.Now()}) })
	}
	wg.Wait()
	if got, _ := SavedRow("shop"); len(got.Checks) != 41 {
		t.Errorf("проверок %d, жду 41", len(got.Checks))
	}
}
