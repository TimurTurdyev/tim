package sites

import (
	"errors"
	"fmt"
	"maps"
	"net"
	"slices"
	"sort"
	"strings"

	"github.com/TimurTurdyev/tim/internal/config"
	"github.com/TimurTurdyev/tim/internal/dnsq"
	"github.com/TimurTurdyev/tim/internal/health"
	"github.com/TimurTurdyev/tim/internal/inspect"
	"github.com/TimurTurdyev/tim/internal/level"
	"github.com/TimurTurdyev/tim/internal/netinfo"
	"github.com/TimurTurdyev/tim/internal/ui"
	"github.com/TimurTurdyev/tim/internal/view"
	"github.com/TimurTurdyev/tim/report"
)

var unreadMX = []inspect.Finding{{Level: level.Skip, Text: "не прочитан: DNS не ответил"}}

// printMail: MX, SPF, DKIM, DMARC домена, что с ними не так и какие записи добавить.
func printMail(arg string, selectors []string, asJSON bool) error {
	domain, _ := netinfo.HostPort(arg, "")
	m := inspect.MailCheck(domain, append(append([]string{}, selectors...), inspect.DKIMSelectors...))
	if asJSON {
		verdict, reasons := m.Verdict()
		return ui.JSON(struct {
			Domain  string        `json:"domain"`
			Mail    *inspect.Mail `json:"mail"`
			Verdict level.Level   `json:"verdict"`
			Reasons []string      `json:"reasons,omitempty"`
		}{domain, m, verdict, reasons})
	}
	if noMail(m) {
		if _, err := net.LookupHost(domain); err != nil && len(m.DMARCOther) == 0 {
			if dnsErr, ok := errors.AsType[*net.DNSError](err); ok && dnsErr.IsNotFound {
				return ui.Errorf("%s: такого имени в DNS нет - проверь, нет ли опечатки", domain)
			}
		}
		r := mailGuide(domain)
		r.Data = mailAnswer(domain, m)
		if err := view.Show(r, false); err != nil {
			return err
		}
		return ui.Verdictf("почты нет")
	}
	lvl, text := mxBlacklist(m.MX)
	r, bad := mailReport(domain, m, report.Finding{Area: "списки", Level: lvl, Text: text})
	if dnsq.Hijacked() {
		r.Blocks = append(r.Blocks, report.Note(hijackText))
	}
	if err := view.Show(r, false); err != nil {
		return err
	}
	if bad > 0 {
		return ui.Verdictf("ошибок: %d", bad)
	}
	return nil
}

// mailRow: строка общей таблицы почты; check уходит только окну.
type mailRow struct {
	Domain  string       `json:"domain"`
	Level   report.Level `json:"level"`
	Missing []string     `json:"missing,omitempty"`
	check   health.Check
}

type mailRows []mailRow

// mailReport: записи почты, что с ними не так и что добавить в DNS; второе значение - сколько ошибок.
func mailReport(domain string, m *inspect.Mail, lists report.Finding) (report.Report, int) {
	var records report.Facts
	var found report.Findings
	for _, mx := range m.MX {
		records = append(records, report.Fact{Key: "MX", Value: mx})
	}
	switch {
	case m.NullMX:
		found = append(found, report.Finding{Area: "MX", Level: level.OK, Text: "null MX: домен явно объявил, что почту не принимает"})
	case m.NoAnswer:
		found = append(found, mailFindings("MX", unreadMX)...)
	case len(m.MX) == 0:
		found = append(found, report.Finding{Area: "MX", Level: level.Bad, Text: "MX нет: почта на домен не приходит"})
	}
	if lists.Level != level.Skip {
		found = append(found, lists)
	}
	if m.SPF != "" {
		records = append(records, report.Fact{Key: "SPF", Value: m.SPF})
	}
	found = append(found, mailFindings("SPF", m.SPFF)...)
	keys, dkim := dkimBlocks(m)
	records, found = append(records, keys...), append(found, dkim...)
	if m.DMARC != "" {
		records = append(records, report.Fact{Key: "DMARC", Value: m.DMARC})
	}
	found = append(found, mailFindings("DMARC", m.DMRF)...)
	if m.DMARC == "" && len(m.DMARCOther) > 0 {
		found = append(found, report.Finding{Area: "DMARC", Level: level.Warn,
			Text: "на _dmarc." + domain + " лежат другие TXT: " + strings.Join(cut(m.DMARCOther, 2), ", "),
			Why:  "DMARC среди них нет, их положили не туда"})
	}
	r := report.Report{Title: domain, Verdict: mailVerdict(m), Data: mailAnswer(domain, m)}
	if len(records) > 0 {
		r.Blocks = append(r.Blocks, records)
	}
	r.Blocks = append(r.Blocks, report.Heading("Что проверено"), found)
	r.Blocks = append(r.Blocks, fixBlocks(mailFixes(domain, m))...)
	bad := 0
	for _, f := range found {
		if f.Level == level.Bad {
			bad++
		}
	}
	return r, bad
}

func mailVerdict(m *inspect.Mail) report.Verdict {
	verdict, reasons := m.Verdict()
	why := strings.Join(reasons, ", ")
	switch verdict {
	case level.Skip:
		return report.Verdict{Level: level.Info, Text: "не проверено: " + why}
	case level.OK:
		return report.Verdict{Level: level.OK, Text: "почта настроена верно"}
	case level.Warn:
		return report.Verdict{Level: level.Warn, Text: "работает, но: " + why}
	}
	return report.Verdict{Level: level.Bad, Text: "есть проблемы: " + why}
}

func dkimBlocks(m *inspect.Mail) (report.Facts, report.Findings) {
	if slices.Contains(m.Unread, "DKIM") {
		return nil, report.Findings{{Area: "DKIM", Level: level.Info, Text: "не найден, но DNS ответил не про все селекторы"}}
	}
	if len(m.DKIM) == 0 {
		return nil, report.Findings{{Area: "DKIM", Level: level.Warn, Text: "по частым селекторам не найден; свой: --selector <имя>"}}
	}
	names := slices.Sorted(maps.Keys(m.DKIM))
	revoked := 0
	for _, s := range names {
		if DKIMRevoked(m.DKIM[s]) {
			revoked++
		}
	}
	// Закрытый от почты домен отзывает ключи на всех селекторах сразу: это одна мысль, а не десяток строк.
	if revoked == len(names) && revoked > 2 {
		return nil, report.Findings{{Area: "DKIM", Level: level.OK, Text: fmt.Sprintf("ключи на %d селекторах отозваны (пустой p=)", revoked),
			Why: "так закрывают домен от подписанных подделок"}}
	}
	var keys report.Facts
	var found report.Findings
	for _, s := range names {
		if DKIMRevoked(m.DKIM[s]) {
			found = append(found, report.Finding{Area: "DKIM", Level: level.Warn, Text: s + "._domainkey: ключ отозван (пустой p=)"})
			continue
		}
		keys = append(keys, report.Fact{Key: "DKIM", Value: s + "._domainkey  " + ui.Clip(m.DKIM[s], 70)})
		found = append(found, report.Finding{Area: "DKIM", Level: level.OK, Text: "подпись есть, селектор " + s})
	}
	return keys, found
}

func mailFindings(area string, list []inspect.Finding) report.Findings {
	out := make(report.Findings, 0, len(list))
	for _, f := range list {
		lvl := f.Level
		if lvl == level.Skip {
			lvl = level.Info
		}
		out = append(out, report.Finding{Area: area, Level: lvl, Text: f.Text})
	}
	return out
}

// printMailSummary: почта всех доменов из списка сайтов одной таблицей.
func printMailSummary(cfg *config.Config) error {
	domains := roundDomains(siteHosts(cfg, nil))
	if len(domains) == 0 {
		return ui.Errorf("сайтов нет: добавь их в конфиг - sites = [\"example.com\"]")
	}
	sort.Strings(domains)
	rows := MailVerdicts(domains)
	data := make(mailRows, 0, len(rows))
	t := report.Table{Columns: []report.Column{{Title: "ДОМЕН", Style: report.Key}, {Title: "ИТОГ"}}}
	bad := 0
	for _, r := range rows {
		data = append(data, mailRow{r.Domain, r.Level, r.Missing, r.check})
		missing := strings.Join(r.Missing, ", ")
		verdict := report.Mark{Text: "проблемы: " + missing, Level: report.Bad}
		switch r.Level {
		case level.Skip:
			verdict = report.Mark{Text: "не проверено: " + missing, Level: report.Info}
		case level.OK:
			verdict = report.Mark{Text: "настроена верно", Level: report.OK}
		case level.Warn:
			verdict = report.Mark{Text: missing, Level: report.Warn}
		}
		if r.Level >= level.Warn {
			bad++
		}
		t.Rows = append(t.Rows, []any{r.Domain, verdict})
	}
	err := view.Show(report.Report{Schema: "tim.mail.all/1", Data: data, Blocks: []report.Block{t,
		report.Note("подробно по домену: tim mail <домен>")}}, view.AsJSON)
	if err == nil && bad > 0 {
		return ui.Verdictf("требуют внимания: %d из %d", bad, len(rows))
	}
	return err
}
