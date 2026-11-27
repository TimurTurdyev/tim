package sites

import (
	"slices"
	"testing"

	"github.com/TimurTurdyev/tim/internal/inspect"
	"github.com/TimurTurdyev/tim/internal/level"
	"github.com/TimurTurdyev/tim/report"
)

func TestMailReport(t *testing.T) {
	spf, spfFound := inspect.AnalyzeSPF([]string{"v=spf1 a mx +all"})
	m := &inspect.Mail{MX: []string{"mx.example.com 10"}, SPF: spf, SPFF: spfFound,
		DMRF: []inspect.Finding{{Level: level.Bad, Text: "DMARC нет", Why: "нет DMARC"}},
		DKIM: map[string]string{"mail": "v=DKIM1; p=AAAA", "old": "v=DKIM1; p="}}
	r, bad := mailReport("example.com", m, report.Finding{Area: "списки", Level: level.Bad, Text: "в списке"})
	if bad != 3 {
		t.Errorf("ошибок %d, жду 3: SPF, DMARC и список", bad)
	}
	if r.Verdict.Level != level.Bad {
		t.Errorf("итог %+v", r.Verdict)
	}
	records := r.Blocks[len(r.Blocks)-1].(report.Facts)
	want := report.Facts{{Key: "example.com", Value: "v=spf1 a mx ~all"},
		{Key: "_dmarc.example.com", Value: "v=DMARC1; p=none; rua=mailto:dmarc@example.com"}}
	if !slices.Equal(records, want) {
		t.Errorf("записи %+v\nжду %+v", records, want)
	}
}
