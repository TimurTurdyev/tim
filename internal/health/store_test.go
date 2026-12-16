package health

import (
	"strconv"
	"sync"
	"testing"
	"time"

	"github.com/TimurTurdyev/tim/internal/cache"
	"github.com/TimurTurdyev/tim/internal/inspect"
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
	later := round.Add(time.Hour)
	for i, c := range []struct {
		name  string
		fresh Check
		want  string
	}{
		{"исправлено", mail(level.OK, "ок", later), "ок"},
		{"старше записанного", mail(level.OK, "ок", round.Add(-time.Hour)), "нет SPF"},
	} {
		name := "s" + strconv.Itoa(i)
		start(name)
		SaveCheck(name, c.fresh, time.Now())
		got, _ := SavedRow(name)
		if got.Get("почта").Text != c.want || !got.At.Equal(round) || got.Get("сайт").Text != "503" {
			t.Errorf("%s: %+v в %v", c.name, got.Checks, got.At)
		}
	}

	// Запись прежней версии: у почты своего времени нет, верна давность всей записи.
	SaveRows([]Row{{Name: "legacy", Checks: []Check{{Name: "почта", Level: level.OK, Text: "ок"}}}})
	SaveCheck("legacy", mail(level.Bad, "нет SPF", later), time.Now())
	if got, _ := SavedRow("legacy"); got.Get("почта").Text != "ок" {
		t.Errorf("запоздалый разбор стер свежий обход: %+v", got.Checks)
	}

	start("round")
	SaveCheck("round", mail(level.OK, "ок", later), time.Now())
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
		wg.Go(func() { SaveCheck("shop", Check{Name: strconv.Itoa(i), Level: level.OK, At: time.Now()}, time.Now()) })
	}
	wg.Wait()
	if got, _ := SavedRow("shop"); len(got.Checks) != 41 {
		t.Errorf("проверок %d, жду 41", len(got.Checks))
	}
}

// Неполный ответ: прочитанное заменяется новым, непрочитанное остается прежним и помечается.
func TestFillUnread(t *testing.T) {
	before, after := time.Now().Add(-5*time.Hour), time.Now()
	// Каждая часть: "+" есть, "-" нет, "?" не прочитана; порядок - MX, SPF, DMARC, DKIM.
	check := func(state string, at time.Time) Check {
		m := &inspect.Mail{At: at, DKIM: map[string]string{}}
		has := func(i int, name string) bool {
			if state[i] == '?' {
				m.Unread = append(m.Unread, name)
			}
			return state[i] == '+'
		}
		if has(0, "MX") {
			m.MX = []string{"mx.example.com 10"}
		}
		m.NoAnswer = state[0] == '?'
		txt := func(ok bool, rec string) []string {
			if ok {
				return []string{rec}
			}
			return nil
		}
		m.SPF, m.SPFF = inspect.AnalyzeSPF(txt(has(1, "SPF"), "v=spf1 mx -all"))
		m.DMARC, m.DMRF = inspect.AnalyzeDMARC(txt(has(2, "DMARC"), "v=DMARC1; p=reject; rua=mailto:d@example.com"))
		if has(3, "DKIM") {
			m.DKIM["mail"] = "p=AAAA"
		}
		return MailOf("example.com", m)
	}
	for _, c := range []struct {
		name, old, fresh string
		level            level.Level
		detail           string
	}{
		{"SPF исправлен, DMARC пропал, DKIM не прочитан", "+-++", "++-?", level.Bad, "почта: нет DMARC"},
		{"MX не прочитан, SPF пропал", "++++", "?-++", level.Bad, "почта: нет SPF"},
		{"SPF исправлен, DMARC не прочитан", "+-++", "++?+", level.OK, ""},
		{"SPF не прочитан, а раньше его не было", "+-++", "+?++", level.Bad, "почта: нет SPF (прежний ответ)"},
		{"было хорошо, SPF не прочитан", "++++", "+?++", level.OK, ""},
		{"не прочитано ничего", "+-++", "????", level.Bad, "почта: нет SPF (прежний ответ)"},
	} {
		got := Saved{Row: Row{Checks: []Check{check(c.old, before)}}, At: before}.better(check(c.fresh, after))
		if got.Level != c.level || got.Detail != c.detail || got.Retry == nil || !got.Retry.Since.Equal(before) {
			t.Errorf("%s: %v %q %+v", c.name, got.Level, got.Detail, got.Retry)
		}
	}
	// Еще одна неудача подряд не омолаживает прежний ответ, а полный ответ снимает пометку.
	s := Saved{Row: Row{Checks: []Check{check("+-++", before)}}, At: before}
	s.Checks = []Check{s.better(check("+?++", after))}
	if got := s.better(check("+?++", after.Add(time.Minute))); got.Retry == nil || !got.Retry.Since.Equal(before) || got.Detail != "почта: нет SPF (прежний ответ)" {
		t.Errorf("вторая неудача: %q %+v", got.Detail, got.Retry)
	}
	if got := s.better(check("++++", after.Add(time.Minute))); got.Level != level.OK || got.Retry != nil {
		t.Errorf("полный ответ: %+v", got)
	}
	// Проверки завершаются в любом порядке: запоздалая не возвращает исправленное и не прячет более свежий сбой.
	row := func(c Check) Saved { return Saved{Row: Row{Checks: []Check{c}}, At: before} }
	mid := before.Add(time.Hour)
	for _, c := range []struct {
		name, late, fresh string
		level             level.Level
		detail            string
	}{
		{"запоздалое нет SPF", "+-++", "++?+", level.OK, ""},
		{"запоздалое все хорошо", "++++", "????", level.OK, ""},
		{"запоздалое нет DMARC, он же не прочитан", "++-+", "++?+", level.Bad, "почта: нет DMARC (прежний ответ)"},
	} {
		one := row(check("++++", before)).better(check(c.fresh, after))
		one = row(one).better(check(c.late, mid))
		two := row(check("++++", before)).better(check(c.late, mid))
		two = row(two).better(check(c.fresh, after))
		for _, got := range []Check{one, two} {
			if got.Level != c.level || got.Detail != c.detail || got.Retry == nil || !got.Retry.At.Equal(after) || !got.Retry.Since.Equal(mid) {
				t.Errorf("%s: %v %q %+v", c.name, got.Level, got.Detail, got.Retry)
			}
		}
	}
	first := row(check("++?+", after)).better(check("+-++", mid))
	if first.Level != level.OK || first.Retry == nil {
		t.Errorf("первая запись неполная, следом запоздалая: %+v", first)
	}

	// Запись прежней версии без частей: новый ответ, даже неполный, вернее ее; без единого ответа она остается.
	legacy := row(Check{Name: "почта", Level: level.Bad, Text: "плохо", Detail: "почта: нет SPF; DMARC только наблюдает"})
	if got := legacy.better(check("++?+", after)); got.Level != level.Skip || got.Unread != "DMARC" {
		t.Errorf("прежняя версия, SPF найден: %+v", got)
	}
	silent := legacy.better(check("????", after))
	if silent.Level != level.Bad || silent.Retry == nil {
		t.Errorf("прежняя версия, ответа нет: %+v", silent)
	}
	if got := row(silent).better(check("++++", mid)); got.Level != level.OK || got.Retry == nil {
		t.Errorf("прежняя версия, сбой и запоздалый ответ: %+v", got)
	}
}

// Прежняя версия записала срок домена временем вопроса, а не ответа реестра. Старый ответ из кеша его не меняет,
// следующий ответ реестра исправляет, а запоздалый прежний уже не портит.
func TestOldRegTime(t *testing.T) {
	t.Setenv("TIM_STATE_DIR", t.TempDir())
	asked := time.Now().Add(-30 * time.Hour).Round(0)
	save := func(text string, at time.Time) (string, time.Time) {
		SaveRows([]Row{{Name: "shop", Checks: []Check{{Name: "сайт", Level: level.OK, Text: "200", At: time.Now()}, {Name: "домен", Level: level.OK, Text: text, At: at}}}})
		got, _ := SavedRow("shop")
		return got.Get("домен").Text, got.Get("домен").At
	}
	reply, next := asked.Add(-20*time.Hour), asked.Add(5*time.Hour)
	save("124 дн", asked)
	for _, c := range []struct {
		text string
		at   time.Time
		want string
		when time.Time
	}{
		{"124 дн", reply, "124 дн", asked},
		{"489 дн", next, "489 дн", next},
		{"124 дн", reply, "489 дн", next},
	} {
		if text, at := save(c.text, c.at); text != c.want || !at.Equal(c.when) {
			t.Errorf("ответ от %v: в карточке %s от %v", c.at, text, at)
		}
	}
}
