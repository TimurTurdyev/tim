package oneoff

import (
	"cmp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/TimurTurdyev/tim/internal/inspect"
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
	Ways    string    `json:"ways,omitempty"` // проверки шли с разными настройками запроса

	was, now Verdict
	before   []Fact // что клиенту сказали бы в прошлый раз
	ended    time.Time
}

type Change struct {
	Name string       `json:"name"`
	Was  []string     `json:"was,omitempty"`
	Now  []string     `json:"now,omitempty"`
	Tone report.Level `json:"tone"` // стало лучше, хуже или просто иначе
	Note string       `json:"note,omitempty"`
}

// When: дата и время до минуты, а рядом с другим временем той же минуты - до секунды, иначе их не различить.
func When(t, beside time.Time) string {
	const minute = "02.01.2006 15:04"
	text := t.Local().Format(minute)
	if beside.Local().Format(minute) == text {
		return t.Local().Format(minute + ":05")
	}
	return text
}

// When: с какой проверкой сравнивается.
func (d *Diff) When() string { return When(d.Since, d.ended) }

// when: время самой проверки рядом с тем, с чем она сравнивается.
func (l Look) when(d *Diff) string {
	if d == nil {
		return When(l.Ended, time.Time{})
	}
	return When(l.Ended, d.Since)
}

// Compare: nil, если это проверки разных имен.
func Compare(was, now Look) *Diff {
	if was.Host != now.Host {
		return nil
	}
	d := &Diff{Since: was.Ended, was: was.Verdict, now: now.Verdict, before: was.facts(), ended: now.Ended}
	if !was.ask.same(now.ask) {
		d.Ways = "Настройки запроса были другими, часть отличий может быть из-за них. Тогда: " + was.Ask.Words() + ". Сейчас: " + now.Ask.Words()
	}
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
	case !was.Cert.Till.Equal(now.Cert.Till) || was.Cert.Issuer != now.Cert.Issuer || was.Cert.print != now.Cert.print:
		x, y := was.Cert.words(day), now.Cert.words(day)
		if x == y {
			x, y = was.Cert.words(day+" 15:04:05"), now.Cert.words(day+" 15:04:05")
		}
		c := Change{Name: certName, Was: []string{x}, Now: []string{y}, Tone: report.Info}
		if x == y {
			c.Note = "Срок и издатель те же, но сам сертификат другой"
		}
		d.Changes = append(d.Changes, c)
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
	x, y := &was.DMARC, &now.DMARC
	if x.State == Unknown || y.State == Unknown {
		d.unsure(policyKind, x.State == Unknown, y.State == Unknown)
	} else if gone, come := without(policies(x), policies(y)), without(policies(y), policies(x)); len(gone)+len(come) > 0 {
		d.Changes = append(d.Changes, Change{Name: policyKind, Was: gone, Now: come, Tone: report.Info})
	}
	d.page(was.Page, now.Page)
	return d
}

// policies: у _dmarc лежат и чужие TXT, политикой они не становятся.
func policies(r *Record) []Value {
	return slices.DeleteFunc(slices.Clone(r.Values), func(v Value) bool { return !inspect.IsDMARC(v.Text) })
}

// page: признаки главной, узнанные оба раза. Страницы, которой не было, с прежней не сравнить.
func (d *Diff) page(was, now *Page) {
	read := func(p *Page) bool { return p != nil && p.Why == "" }
	switch {
	case !read(was) && !read(now):
		if was != nil && now != nil && (was.failed || now.failed) {
			d.Unsure = append(d.Unsure, "SEO: страницу не прочитали оба раза")
		}
		return
	case !read(was) || !read(now):
		when := "сейчас"
		if !read(was) {
			when = "в прошлый раз"
		}
		d.Unsure = append(d.Unsure, "SEO: страницу не прочитали "+when)
		return
	}
	var part []string
	a, b := was.marks(), now.marks()
	for i, m := range a {
		n := b[i]
		if m.name == headName && m.mark.known() && n.mark.known() && (was.Cut || now.Cut) {
			part = append(part, "число H1")
		}
		switch {
		case !m.mark.known() || !n.mark.known():
			part = append(part, m.name)
		case m.name == robotsName && (was.Cut || now.Cut) && was.Closed == now.Closed:
			// Запрет есть оба раза, а остальных слов у оборванной страницы могло не хватить.
		case m.name == headName && m.mark == n.mark && was.Heads != now.Heads && !was.Cut && !now.Cut:
			d.Changes = append(d.Changes, Change{Name: headName, Was: []string{"на странице: " + strconv.Itoa(was.Heads)}, Now: []string{"на странице: " + strconv.Itoa(now.Heads)}, Tone: report.Info, Note: "Первый заголовок прежний"})
		case m.name == linkName && m.mark == n.mark && was.target != now.target:
			d.Changes = append(d.Changes, Change{Name: linkName, Was: []string{cmp.Or(was.target, "никуда")}, Now: []string{cmp.Or(now.target, "никуда")}, Tone: report.Info, Note: "Сама ссылка прежняя, сменился <base>"})
		case m.mark != n.mark:
			c := Change{Name: m.name, Tone: report.Info}
			if m.mark.State == Found {
				c.Was = []string{m.mark.Text}
			}
			if n.mark.State == Found {
				c.Now = []string{n.mark.Text}
			}
			if m.mark.Text == n.mark.Text {
				c.Note = "Отличие дальше показанного начала"
			}
			if m.name == robotsName && was.Closed != now.Closed {
				c.Tone = report.OK
				if now.Closed {
					c.Tone = report.Warn
				}
			}
			d.Changes = append(d.Changes, c)
		}
	}
	if len(part) > 0 {
		d.Unsure = append(d.Unsure, "SEO: страница прочитана не вся, неизвестно про "+strings.Join(part, ", "))
	}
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
