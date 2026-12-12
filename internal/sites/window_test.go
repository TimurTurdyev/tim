package sites

import (
	"encoding/json"
	"maps"
	"slices"
	"testing"
	"time"

	"github.com/TimurTurdyev/tim/internal/health"
	"github.com/TimurTurdyev/tim/internal/inspect"
	"github.com/TimurTurdyev/tim/internal/level"
	"github.com/TimurTurdyev/tim/report"
)

// Разбор почты доходит до сайтов своего домена и только до них: разбор поддомена - это другая почта.
func TestKeepMail(t *testing.T) {
	t.Setenv("TIM_STATE_DIR", t.TempDir())
	hosts := []string{"example.com", "www.example.com", "example.org", "new.example.com"}
	for _, h := range hosts[:3] {
		health.SaveRows([]health.Row{{Name: h, Checks: []health.Check{{Name: "сайт", Level: level.OK, Text: "200"},
			{Name: "почта", Level: level.Bad, Text: "плохо", At: time.Now().Add(-time.Hour)}}}})
	}
	m := &inspect.Mail{At: time.Now(), MX: []string{"mx.example.com 10"}, SPF: "v=spf1 -all", DMARC: "v=DMARC1; p=reject", DKIM: map[string]string{"mail": "p=AAAA"}}
	keep := func(domain string) {
		r, _ := mailReport(domain, m, report.Finding{})
		Keep(hosts, Answers(&r, nil), time.Now())
	}
	mail := func(host string) level.Level {
		r, _ := health.SavedRow(host)
		return r.Get("почта").Level
	}
	keep("www.example.com")
	if mail("www.example.com") != level.Bad || mail("example.com") != level.Bad {
		t.Error("почта поддомена попала в проверку домена")
	}
	keep("Example.com")
	if mail("example.com") != level.OK || mail("www.example.com") != level.OK || mail("example.org") != level.Bad {
		t.Errorf("после разбора домена: %v %v, чужой %v", mail("example.com"), mail("www.example.com"), mail("example.org"))
	}
	if _, at, ok := Last("new.example.com"); ok || !at.IsZero() || mail("new.example.com") != level.OK {
		t.Error("непроверенный сайт стал проверенным или потерял почту")
	}
}

// Поля кэша в tim check --json не попадают: форма вывода прежняя.
func TestPublicRows(t *testing.T) {
	c := health.MailOf("example.com", &inspect.Mail{At: time.Now(), Unread: []string{"SPF"}, MX: []string{"mx.example.com 10"}})
	c.Retry = &health.Retry{Unread: "SPF"}
	data, err := json.Marshal(public([]health.Row{{Name: "example.com", Checks: []health.Check{c}}}))
	if err != nil {
		t.Fatal(err)
	}
	var rows []struct{ Checks []map[string]any }
	if err := json.Unmarshal(data, &rows); err != nil {
		t.Fatal(err)
	}
	if keys := slices.Sorted(maps.Keys(rows[0].Checks[0])); !slices.Equal(keys, []string{"Detail", "Fix", "Level", "Name", "Text"}) {
		t.Errorf("поля: %v", keys)
	}
}
