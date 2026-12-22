package sites

import (
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/TimurTurdyev/tim/internal/domaudit"
	"github.com/TimurTurdyev/tim/internal/health"
	"github.com/TimurTurdyev/tim/internal/inspect"
	"github.com/TimurTurdyev/tim/internal/level"
	"github.com/TimurTurdyev/tim/internal/tui"
	"github.com/TimurTurdyev/tim/internal/ui"
)

// Вкладка "Имена": сначала что с самим сайтом, потом имена домена от проблемных к спокойным.

// checkID: с него начинается ID строки проверки, у остальных строк это имя.
const checkID = "check "

// Группы, которые считает итог.
const (
	urgent  = "СРОЧНО"
	news    = "НОВОЕ СНАРУЖИ"
	later   = "МОЖНО ПОЗЖЕ"
	unknown = "НЕ ПРОВЕРЕНО"
)

// namesCheck: сбор имен прошел не весь - строка среди непроверенного.
const namesCheck = "сбор имен"

const (
	nameCol   = 28
	answerCol = 14
)

var nameColumns = ui.Pad("ЧТО", nameCol) + ui.Pad("ОТВЕТ", answerCol) + "ЗАМЕТКА"

// checkTabs: где подробности проверки.
var checkTabs = map[string]string{"сертификат": "Сертификат", "почта": "Почта"}

// names: первым - последнее известное о сайте из кэша, следом сбор. Доска сразу просит свежее сама: на этот
// раз хватит обычного сбора, без повторного запроса журналов.
func (l *domainLoad) names() func(fresh bool) tui.BoardData {
	auto := true
	return func(fresh bool) tui.BoardData {
		if !fresh && auto {
			if s, ok := health.SavedRow(l.domain); ok && s.Get("сайт").Level != level.Skip {
				return knownNames(l.domain, s)
			}
		}
		if fresh && auto {
			auto, fresh = false, false
		}
		rep, checks := l.get(fresh)
		return namesData(rep, checks)
	}
}

// knownNames: пока имена собираются - прежние проверки. Почта в них - всего домена, у поддомена она своя.
func knownNames(domain string, s health.Saved) tui.BoardData {
	checks := s.Shown().Checks
	if domain != inspect.Registrable(domain) {
		checks = slices.DeleteFunc(slices.Clone(checks), func(c health.Check) bool { return c.Name == "почта" })
	}
	d := tui.BoardData{Tab: "Имена", Wide: true, Columns: nameColumns,
		Foot: []string{ui.Dim("имена и адреса собираются, обычно до минуты; пока - прошлая проверка")}}
	d.Rows = append(d.Rows, checkGroup(urgent, checks, level.Bad)...)
	d.Rows = append(d.Rows, checkGroup(later, checks, level.Warn)...)
	d.Rows = append(d.Rows, checkGroup(unknown, checks, level.Skip)...)
	d.Rows = append(d.Rows, checkGroup("В ПОРЯДКЕ", checks, level.OK)...)
	d.Head = namesHead(d, checks, s.At)
	return countGroups(d)
}

func namesData(rep *domaudit.Report, checks []health.Check) tui.BoardData {
	d := tui.BoardData{Status: ui.Count(len(rep.Hosts), "имя", "имени", "имен") + " \u00b7 " + ui.Count(len(rep.Addrs), "адрес", "адреса", "адресов"),
		Tab: "Имена " + strconv.Itoa(len(rep.Hosts)), Wide: true, Columns: nameColumns}
	v := newDomainView(rep)
	fresh, _ := outsideNew(rep.Domain)
	groups := map[string][]tui.BoardRow{}
	for _, h := range sortHosts(rep) {
		row, g := v.row(h), hostGroup(h)
		if h.Name == rep.Domain {
			g = apexGroup(h, checks)
		}
		if it, ok := fresh[h.Name]; ok {
			// Ошибка важнее новизны: такое имя остается срочным, но отмечается своим так же.
			if g != urgent {
				g = news
			}
			row.ID = newID + kindHost + " " + h.Name
			row.Pane = append([]string{ui.Warn("новое имя: " + appearedText(it) + ", знает " + h.Source),
				ui.Dim("\u2192 не твое - найти, кто завел запись в DNS; свое - space")}, row.Pane...)
		}
		row.Group = g
		groups[g] = append(groups[g], row)
	}
	rows := checks
	if len(rep.Errors) > 0 {
		rows = append(slices.Clone(checks), health.Check{Name: namesCheck, Level: level.Skip, Text: "не все", Detail: strings.Join(rep.Errors, "; ")})
	}
	for _, g := range []struct {
		name string
		lvl  level.Level
	}{{urgent, level.Bad}, {news, -1}, {later, level.Warn}, {unknown, level.Skip}, {"САМ ДОМЕН", -1},
		{"ИМЕНА", -1}, {"В ПОРЯДКЕ", level.OK}} {
		d.Rows = append(append(d.Rows, checkGroup(g.name, rows, g.lvl)...), groups[g.name]...)
	}
	d.Head = namesHead(d, checks, time.Now())
	switch {
	case len(rep.Hosts) == 0 && len(rep.Errors) > 0:
		d.Head = append(d.Head, ui.Warn("имена не собраны: источники не ответили"))
	case rep.DNSError != "":
		d.Head = append(d.Head, ui.Warn("DNS не ответил, есть ли у домена имена, неизвестно: "+rep.DNSError))
	case len(rep.Hosts) == 0:
		d.Head = append(d.Head, ui.Warn("ни одно имя не резолвится: домена нет или он не делегирован"))
	}
	if len(rep.Related) > 0 {
		d.Foot = append(d.Foot, ui.Dim("в тех же сертификатах: "+strings.Join(cut(rep.Related, 8), " ")))
	}
	for _, n := range append(sourceLines(rep, false), rep.Notes...) {
		d.Foot = append(d.Foot, ui.Dim(n))
	}
	return countGroups(d)
}

// countGroups дописывает к заголовкам групп, сколько в них строк.
func countGroups(d tui.BoardData) tui.BoardData {
	n := map[string]int{}
	for _, r := range d.Rows {
		n[r.Group]++
	}
	for i := range d.Rows {
		g := d.Rows[i].Group
		d.Rows[i].Group = g + " \u00b7 " + strconv.Itoa(n[g])
	}
	return d
}

// namesHead: сколько строк в срочном, важном и непроверенном, и проверки сайта коротко. Новое имя - замечание.
func namesHead(d tui.BoardData, checks []health.Check, at time.Time) []string {
	n := map[string]int{}
	for _, r := range d.Rows {
		n[r.Group]++
	}
	var short []string
	for _, c := range checks {
		text := c.Text
		if c.Level == level.Skip {
			text = "?"
		}
		short = append(short, level.Lamp(c.Level, c.Name+" "+text))
	}
	return []string{level.Summary(n[urgent], n[news]+n[later], n[unknown]) + ui.Dim(" \u00b7 проверено "+ui.Ago(at)), strings.Join(short, "   ")}
}

func checkGroup(name string, checks []health.Check, l level.Level) (rows []tui.BoardRow) {
	for _, c := range checks {
		if c.Level != l {
			continue
		}
		about := strings.TrimPrefix(c.Detail, c.Name+": ")
		if about == "" {
			about = c.Text
		}
		card := &tui.Card{Title: c.Name, Sub: level.Word(c.Level), About: []string{about}}
		if c.Fix != "" {
			card.Facts = append(card.Facts, tui.Fact{Label: "что делать", Value: c.Fix})
		}
		if tab := checkTabs[c.Name]; tab != "" {
			card.Facts = append(card.Facts, tui.Fact{Label: "подробнее", Value: "вкладка " + tab})
		}
		note := about
		if note == c.Text {
			note = ""
		}
		rows = append(rows, tui.BoardRow{ID: checkID + c.Name, Group: name, Card: card,
			Cells: ui.Pad(c.Name, nameCol) + ui.Pad(level.Lamp(c.Level, ui.Clip(c.Text, answerCol-3)), answerCol) + ui.Dim(note)})
	}
	return rows
}

// detailsOf: команда подробностей строки - у проверки своя, у имени - сайт целиком.
func detailsOf(domain string, row *tui.BoardRow) []string {
	switch strings.TrimPrefix(row.ID, checkID) {
	case "сайт":
		return []string{"http", "https://" + domain}
	case "сертификат":
		return []string{"cert", domain}
	case "почта":
		return []string{"mail", domain}
	case "домен", namesCheck:
		return []string{"site", domain}
	}
	return []string{"site", plainID(row)}
}

// hostGroup: срочное - захват и ответ с ошибкой; молчащее и забытое имя подождет.
func hostGroup(h domaudit.Host) string {
	switch {
	case h.Takeover != nil, h.Status >= 500:
		return urgent
	case h.Silent() || h.Internal || h.Status >= 400 || h.CertError != "":
		return later
	case h.Unchecked:
		return unknown
	}
	return "ИМЕНА"
}

// apexGroup: у самого домена есть свои проверки сайта и сертификата. О чем они уже сказали, второй раз не
// считается: ответ сервера сверяется с проверкой сайта, ошибка сертификата - с проверкой сертификата.
func apexGroup(h domaudit.Host, checks []health.Check) string {
	at := map[string]level.Level{"сайт": level.Skip, "сертификат": level.Skip}
	for _, c := range checks {
		at[c.Name] = c.Level
	}
	site, cert := at["сайт"], at["сертификат"]
	switch {
	case h.Takeover != nil, h.Status >= 500 && site != level.Bad:
		return urgent
	case h.Internal, (h.Silent() || h.Status >= 400) && site < level.Warn, h.CertError != "" && cert < level.Warn:
		return later
	case h.Unchecked && site == level.Skip:
		return unknown
	}
	return "САМ ДОМЕН"
}

// siteRow: проверки карточки в том виде, в каком их ведет обход. Почту он смотрит у всего домена, а карточка -
// у самого имени: у поддомена это разные ответы, поэтому его почта остается непроверенной.
func siteRow(host string, site, cert, reg health.Check, m *inspect.Mail) health.Row {
	mail := health.Check{Name: "почта", Level: level.Skip, Text: "-"}
	if host == inspect.Registrable(host) {
		mail = health.MailOf(host, m)
	}
	return health.Row{Name: host, Checks: []health.Check{site, cert, mail, reg}}
}

// domainChecks: сайт, сертификат, регистрация и почта домена для карточки, и они же строкой обхода.
func domainChecks(domain string, quiet bool) ([]health.Check, health.Row) {
	site := health.Site("https://" + domain)
	cert := health.Cert(domain)
	asked := time.Now()
	reg, err := registration(domain, quiet)
	term := health.RegOf(reg, err)
	term.At = asked
	m := inspect.MailCheck(domain, inspect.DKIMSelectors)
	mail := health.MailOf(domain, m)
	row := siteRow(domain, site, cert, term, m)
	switch {
	case term.Level == level.Skip:
		term.Text, term.Detail = "неизвестно", "реестр не ответил или не отдает срок регистрации"
	case reg.Registrar != "" && term.Detail == "":
		term.Detail = "регистратор " + reg.Registrar
	}
	switch {
	case m.NullMX && mail.Level == level.OK:
		mail.Text, mail.Detail = "не нужна", "домен почту не принимает, и подделать письма от него нельзя"
	case mail.Level == level.Skip:
		mail.Text, mail.Detail = "неизвестно", "DNS не ответил про почту домена"
	}
	return []health.Check{site, cert, term, mail}, row
}
