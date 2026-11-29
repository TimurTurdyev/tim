package sites

import (
	"encoding/json"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/TimurTurdyev/tim/internal/cache"
	"github.com/TimurTurdyev/tim/internal/health"
	"github.com/TimurTurdyev/tim/internal/inspect"
	"github.com/TimurTurdyev/tim/internal/level"
	"github.com/TimurTurdyev/tim/internal/paths"
	"github.com/TimurTurdyev/tim/internal/runner"
)

// Карточка поддомена знает почту самого имени, а не домена: чужой ответ в запись не попадает, а прежний
// не становится свежим.
func TestCardChecksInCache(t *testing.T) {
	t.Setenv("TIM_STATE_DIR", t.TempDir())
	ok := func(name string) health.Check { return health.Check{Name: name, Level: level.OK, Text: "новое"} }
	keep := func(host string, m *inspect.Mail) health.Row {
		health.SaveRows([]health.Row{siteRow(host, ok("сайт"), ok("сертификат"), ok("домен"), m)})
		s, _ := health.SavedRow(host)
		return s.Row
	}
	mailFact := func(r health.Row) string {
		for _, f := range facts(r) {
			if f.Name == "почта" {
				return f.Text
			}
		}
		return "беда"
	}
	noMX := &inspect.Mail{}
	if r := keep("new.example.com", noMX); r.Get("почта").Level != level.Skip || mailFact(r) != "" {
		t.Errorf("поддомен без записи: %+v", r.Get("почта"))
	}
	if r := keep("example.com", noMX); r.Get("почта").Level != level.Bad || !r.Get("почта").At.IsZero() {
		t.Errorf("сам домен: %+v", r.Get("почта"))
	}

	old := time.Now().Add(-72 * time.Hour)
	entry := cache.Entry[health.Row]{Fetched: old, Value: health.Row{Name: "old.example.com", Checks: []health.Check{
		{Name: "сайт", Level: level.Bad, Text: "нет ответа"}, {Name: "почта", Level: level.OK, Text: "ок"}}}}
	data, err := json.Marshal(entry)
	if err == nil {
		err = os.WriteFile(cache.Path(paths.State("checks"), "old.example.com"), data, 0o600)
	}
	if err != nil {
		t.Fatal(err)
	}
	for range 2 {
		r := keep("old.example.com", noMX)
		if m := r.Get("почта"); !m.At.Equal(old) || r.Get("сайт").Text != "новое" || !strings.Contains(mailFact(r), "3 дн назад") {
			t.Errorf("прежняя почта поддомена: %+v, на главном %q", m, mailFact(r))
		}
	}

	runner.DryRun = true
	defer func() { runner.DryRun = false }()
	keep("dry.example.com", noMX)
	if _, err := os.Stat(cache.Path(paths.State("checks"), "dry.example.com")); err == nil {
		t.Error("dry-run записал проверку")
	}
}
