package sites

import (
	"strings"
	"testing"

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
	for _, c := range []struct {
		got        string
		want, none string
	}{
		{head(level.OK, apex), "замечаний нет", "ошибк"},
		{head(level.OK, apex, domaudit.Host{Name: "api.example.com", Status: 503}), "1 ошибка", "замечаний нет"},
		{head(level.Bad, domaudit.Host{Name: "example.com"}), "1 ошибка", "замечан"},
		{head(level.OK, apex, domaudit.Host{Name: "old.example.com"}, domaudit.Host{Name: "dev.example.com", Unchecked: true}), "не проверено 1", "ошибк"},
	} {
		if !strings.Contains(c.got, c.want) || strings.Contains(c.got, c.none) {
			t.Errorf("%q: нужно %q и без %q", c.got, c.want, c.none)
		}
	}
}
