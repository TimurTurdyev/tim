package sites

import (
	"strings"
	"testing"
	"time"

	"github.com/TimurTurdyev/tim/internal/baseline"
	"github.com/TimurTurdyev/tim/internal/domaudit"
	"github.com/TimurTurdyev/tim/internal/health"
	"github.com/TimurTurdyev/tim/internal/level"
	"github.com/TimurTurdyev/tim/internal/ui"
)

// Итог карточки считает и проверки сайта, и имена: 503 у поддомена при здоровом сайте - уже ошибка, а сам
// домен с той же бедой второй раз не считается.
func TestNamesSummary(t *testing.T) {
	t.Setenv("TIM_STATE_DIR", t.TempDir())
	apex := domaudit.Host{Name: "example.com", IPs: []string{"192.0.2.1"}, Status: 200}
	head := func(site level.Level, hosts ...domaudit.Host) string {
		d := namesData(&domaudit.Report{Domain: "example.com", Hosts: hosts}, []health.Check{{Name: "сайт", Level: site, Text: "x"}})
		return ui.StripANSI(d.Head[0])
	}
	broken := namesData(&domaudit.Report{Domain: "example.com", Errors: []string{"crt.sh: timeout"}}, []health.Check{{Name: "сайт", Level: level.OK, Text: "200"}})
	both := namesData(&domaudit.Report{Domain: "example.com", Hosts: []domaudit.Host{{Name: "example.com", IPs: []string{"192.0.2.1"}, Status: 503, CertError: "истек"}}},
		[]health.Check{{Name: "сайт", Level: level.OK, Text: "200"}, {Name: "сертификат", Level: level.Bad, Text: "истек"}})
	for _, c := range []struct {
		got        string
		want, none string
	}{
		{head(level.OK, apex), "замечаний нет", "ошибк"},
		{head(level.OK, apex, domaudit.Host{Name: "api.example.com", Status: 503}), "1 ошибка", "замечаний нет"},
		{head(level.Bad, domaudit.Host{Name: "example.com"}), "1 ошибка", "замечан"},
		{head(level.OK, apex, domaudit.Host{Name: "old.example.com"}, domaudit.Host{Name: "dev.example.com", Unchecked: true}), "не проверено 1", "ошибк"},
		{head(level.OK, domaudit.Host{Name: "example.com", IPs: []string{"192.0.2.1"}, Status: 503}), "1 ошибка", "замечаний нет"},
		{head(level.Bad, domaudit.Host{Name: "example.com", IPs: []string{"192.0.2.1"}, Status: 503}), "1 ошибка", "2"},
		{ui.StripANSI(both.Head[0]), "2 ошибки", "замечани"},
		{ui.StripANSI(broken.Head[0]), "не проверено 1", "ошибк"},
	} {
		if !strings.Contains(c.got, c.want) || strings.Contains(c.got, c.none) {
			t.Errorf("%q: нужно %q и без %q", c.got, c.want, c.none)
		}
	}
}

// Новое имя с ошибкой остается срочным и отмечается своим; новое без ошибки - замечание.
func TestNamesNewAndBroken(t *testing.T) {
	t.Setenv("TIM_STATE_DIR", t.TempDir())
	see := func(names ...string) {
		var items []baseline.Item
		for _, n := range names {
			items = append(items, baseline.Item{Key: n})
		}
		baseline.Observe(outsideObject("example.com"), baseline.Snapshot{kindHost: items}, time.Now())
	}
	see("example.com")
	see("example.com", "api.example.com", "dev.example.com")
	d := namesData(&domaudit.Report{Domain: "example.com", Hosts: []domaudit.Host{{Name: "example.com", IPs: []string{"192.0.2.1"}, Status: 200},
		{Name: "api.example.com", IPs: []string{"192.0.2.1"}, Status: 503}, {Name: "dev.example.com", IPs: []string{"192.0.2.1"}, Status: 200}}}, nil)
	if head := ui.StripANSI(d.Head[0]); !strings.Contains(head, "1 ошибка") || !strings.Contains(head, "1 замечание") {
		t.Errorf("итог: %q", head)
	}
	if r := d.Rows[0]; !strings.HasPrefix(r.Group, urgent) || r.ID != newID+kindHost+" api.example.com" {
		t.Errorf("первая строка %q в группе %q", r.ID, r.Group)
	}
}
