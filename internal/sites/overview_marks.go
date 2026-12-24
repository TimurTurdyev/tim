package sites

import (
	"slices"
	"strings"

	"github.com/TimurTurdyev/tim/internal/domaudit"
	"github.com/TimurTurdyev/tim/internal/inspect"
	"github.com/TimurTurdyev/tim/internal/level"
	"github.com/TimurTurdyev/tim/report"
)

// Mark: одна настройка домена - есть, нет или не узнали. About - зачем она.
type Mark struct {
	Name  string `json:"name"`
	State string `json:"state"`
	About string `json:"about"`
}

// marks: чем защищены домен и его почта, одним списком.
func marks(rep *domaudit.Report, m *inspect.Mail) []Mark {
	var out []Mark
	if z := rep.Zone; z != nil {
		out = append(out, Mark{"CAA", z.CAA.State, "кому можно выпускать сертификаты"}, Mark{"DNSSEC", z.DNSSEC.State, "подпись ответов DNS"},
			Mark{"IPv6", sixth(rep).State, "адрес сайта в новой сети"}, Mark{"HTTPS-запись", z.HTTPS.State, "браузер сразу знает про HTTP/3"})
	}
	if m != nil && !m.NoAnswer {
		state := func(name, value string) string {
			switch {
			case value != "":
				return domaudit.Yes
			case slices.Contains(m.Unread, name):
				return domaudit.Unsure
			}
			return domaudit.No
		}
		dkim := Mark{"DKIM", domaudit.Yes, "подпись писем"}
		if len(m.DKIM) == 0 { // имя ключа бывает любым: не нашли среди частых - не значит, что его нет
			dkim.State, dkim.About = domaudit.Unsure, "подпись писем; среди частых имен ключа нет"
		}
		out = append(out, Mark{"SPF", state("SPF", m.SPF), "кто шлет письма от имени домена"}, dkim, Mark{"DMARC", state("DMARC", m.DMARC), "что делать с поддельными письмами"})
	}
	if z := rep.Zone; z != nil && len(rep.MX) > 0 {
		out = append(out, Mark{"MTA-STS", z.MTASTS.State, "письма к вам только по TLS"}, Mark{"TLS-RPT", z.TLSRPT.State, "отчеты о сбоях TLS у почты"}, Mark{"BIMI", z.BIMI.State, "логотип рядом с письмами"})
	}
	for _, a := range rep.Addrs {
		if len(a.MX) > 0 && a.Back != "" {
			out = append(out, Mark{"PTR почты", a.Back, "обратное имя " + a.IP + " ведет обратно"})
			break
		}
	}
	return out
}

// marksFacts: те же настройки тремя строками для терминала.
func marksFacts(list []Mark) report.Facts {
	var out report.Facts
	for _, g := range []struct{ state, key string }{{domaudit.Yes, "есть"}, {domaudit.No, "нет"}, {domaudit.Unsure, "не узнали"}} {
		var names []string
		for _, m := range list {
			if m.State == g.state {
				names = append(names, m.Name)
			}
		}
		if len(names) > 0 {
			out = append(out, report.Fact{Key: g.key, Value: strings.Join(names, ", "), Level: level.Skip})
		}
	}
	return out
}
