package sites

import (
	"strings"

	"github.com/TimurTurdyev/tim/internal/domaudit"
)

// pageExtra: защита, черные списки и история для страницы в браузере.
func pageExtra(d domainData) []domaudit.Extra {
	guard, lists, past := domaudit.Extra{Title: "Защита домена и писем"}, domaudit.Extra{Title: "Черные списки"}, domaudit.Extra{Title: "История"}
	for _, m := range marks(d.Report, d.about.mail) {
		tone := "none"
		if m.State == domaudit.Yes {
			tone = "good"
		}
		guard.Rows = append(guard.Rows, domaudit.ExtraRow{Name: m.Name, Tone: tone, Word: settingWord(domaudit.Setting{State: m.State}), Text: m.About})
	}
	for _, a := range d.Addrs {
		in, unknown := a.Listed()
		row := domaudit.ExtraRow{Name: a.IP, Tone: "good", Word: "чисто"}
		switch {
		case len(a.Lists) == 0:
			continue
		case len(in) > 0:
			row.Tone, row.Word, row.Text = "bad", "в списке", strings.Join(in, ", ")
		case len(unknown) == len(a.Lists):
			row.Tone, row.Word = "none", "не узнали"
		}
		if len(in) == 0 && len(unknown) > 0 {
			row.Text = "не ответил " + strings.Join(unknown, ", ")
		}
		lists.Rows = append(lists.Rows, row)
	}
	for _, f := range pastFacts(d.Report, d.History, d.since) {
		past.Rows = append(past.Rows, domaudit.ExtraRow{Name: f.Key, Text: f.Value})
	}
	var out []domaudit.Extra
	for _, x := range []domaudit.Extra{guard, lists, past} {
		if len(x.Rows) > 0 {
			out = append(out, x)
		}
	}
	return out
}
