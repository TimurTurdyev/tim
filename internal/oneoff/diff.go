package oneoff

import (
	"slices"
	"time"

	"github.com/TimurTurdyev/tim/report"
)

const (
	siteName = "Сайт"
	certName = "Сертификат"
)

// Diff: чем вторая проверка того же имени отличается от первой. Вопрос, на который хоть раз не ответили, отличием не
// считается: он назван в Unsure.
type Diff struct {
	Since   time.Time `json:"since"`
	Changes []Change  `json:"changes,omitempty"`
	Unsure  []string  `json:"unsure,omitempty"`

	was, now Verdict
}

type Change struct {
	Name string       `json:"name"`
	Was  []string     `json:"was,omitempty"`
	Now  []string     `json:"now,omitempty"`
	Tone report.Level `json:"tone"` // стало лучше, хуже или просто иначе
	Note string       `json:"note,omitempty"`
}

// Compare: nil, если это проверки разных имен.
func Compare(was, now Look) *Diff {
	if was.Host != now.Host {
		return nil
	}
	d := &Diff{Since: was.Ended, was: was.Verdict, now: now.Verdict}
	a, b := was.Verdict, now.Verdict
	switch {
	case !a.Sure || !b.Sure:
		d.unsure(siteName, !a.Sure, !b.Sure)
	case a.Key != b.Key:
		tone := report.Info
		if a.Level != b.Level {
			tone = b.Level
		}
		d.Changes = append(d.Changes, Change{Name: siteName, Was: []string{a.Text}, Now: []string{b.Text}, Tone: tone})
	}
	switch {
	case was.Cert == nil && now.Cert == nil:
	case was.Cert == nil || now.Cert == nil:
		d.unsure(certName, was.Cert == nil, now.Cert == nil)
	case !was.Cert.Till.Equal(now.Cert.Till) || was.Cert.Issuer != now.Cert.Issuer:
		x, y := was.Cert.words(day), now.Cert.words(day)
		if x == y {
			x, y = was.Cert.words(day+" 15:04:05"), now.Cert.words(day+" 15:04:05")
		}
		d.Changes = append(d.Changes, Change{Name: certName, Was: []string{x}, Now: []string{y}, Tone: report.Info})
	}
	for _, k := range Kinds {
		x, y := was.record(k), now.record(k)
		if x.State == Unknown || y.State == Unknown {
			d.unsure(k, x.State == Unknown, y.State == Unknown)
			continue
		}
		gone, come := without(x.Values, y.Values), without(y.Values, x.Values)
		if len(gone)+len(come) == 0 {
			continue
		}
		c := Change{Name: k, Was: gone, Now: come, Tone: report.Info}
		if k == "A" || k == "AAAA" {
			c.Note = "У больших сетей доставки такие адреса меняются и сами"
		}
		d.Changes = append(d.Changes, c)
	}
	return d
}

func (d *Diff) unsure(name string, was, now bool) {
	when := "оба раза"
	if !was {
		when = "сейчас"
	} else if !now {
		when = "в прошлый раз"
	}
	d.Unsure = append(d.Unsure, name+": ответа не было "+when)
}

func (c *Cert) words(layout string) string {
	text := "до " + c.Till.Local().Format(layout)
	if c.Issuer != "" {
		text += ", " + c.Issuer
	}
	return text
}

// without: что есть в a и чего нет в b. Порядок ответа DNS роли не играет, а приоритет MX и флаги CAA - часть записи.
func without(a, b []Value) []string {
	var out []string
	for _, v := range a {
		if slices.ContainsFunc(b, func(o Value) bool { return o.key == v.key }) {
			continue
		}
		text := v.Text
		if v.key != v.Text && v.Note != "" {
			text += ", " + v.Note
		}
		out = append(out, text)
	}
	return out
}
