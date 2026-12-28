package oneoff

import (
	"strings"

	"github.com/TimurTurdyev/tim/internal/reach"
	"github.com/TimurTurdyev/tim/internal/ui"
	"github.com/TimurTurdyev/tim/report"
)

func (l *Look) parts() []Part { return []Part{l.sitePart(), l.mailPart(), l.dnsPart()} }

func (l *Look) sitePart() Part {
	p := Part{ID: "site", Level: report.Skip, Title: "Узнаю адрес..."}
	a, aaaa, cname := l.record("A"), l.record("AAAA"), l.record("CNAME")
	if len(cname.Values) > 0 {
		p.Lines = append(p.Lines, "через "+Show(cname.Values[0].Text))
	}
	list := l.addrs()
	switch {
	case len(list) > 0:
		many := ui.Count(len(list), "адрес", "адреса", "адресов")
		switch {
		case l.web != nil && l.web.Peer != "":
			p.Title = l.web.Peer
			if len(list) > 1 {
				p.Lines = append(p.Lines, "ответил этот, всего в DNS "+many)
			}
		case len(list) == 1:
			p.Title = list[0].String()
		default:
			p.Title = many + " в DNS"
		}
	case a.State == Asking || aaaa.State == Asking:
		return p
	case a.State == Unknown || aaaa.State == Unknown:
		p.Title = "Адрес не узнали"
	default:
		p.Title = "Адреса нет"
	}
	if l.Ended.IsZero() {
		p.Lines = append(p.Lines, "HTTPS еще проверяется")
		return p
	}
	p.Level = l.Verdict.Level
	switch w := l.web; {
	case w == nil:
	case w.Proxy:
		p.Lines = append(p.Lines, "HTTPS не проверялся: задан прокси")
	case w.Stop == "":
		p.Lines = append(p.Lines, "HTTPS отвечает: "+w.Brief)
	case !l.Verdict.Sure:
		p.Lines = append(p.Lines, "HTTPS не проверен до конца")
	case w.Stop == reach.TLS:
		p.Lines = append(p.Lines, "HTTPS не работает")
	default:
		p.Lines = append(p.Lines, "ответа по HTTPS нет")
	}
	if c := l.Cert; c != nil {
		p.Lines = append(p.Lines, "сертификат до "+c.Till.Local().Format(day))
	}
	return p
}

func (l *Look) mailPart() Part {
	p, mx := Part{ID: "mail", Level: report.Skip}, l.record("MX")
	switch {
	case mx.State == Asking:
		p.Title = "Узнаю..."
	case mx.State == Unknown:
		p.Title, p.Note = "Не узнали", mx.Why
	case mx.accepts():
		p.Level, p.Title, p.Note = report.Info, strings.Join(mx.owners(), ", "), "Куда направлена почта. Доходят ли письма, не проверялось"
		p.Lines = append(hosts(mx), l.policies())
	case mx.State == Found:
		p.Title, p.Note = "Почты нет", "Домен явно говорит, что писем не принимает"
	default:
		p.Title, p.Note = "Явного MX нет", "О приеме писем это не говорит: без MX их могут слать на адрес самого имени"
	}
	if mx.accepts() && mx.Via != "" {
		p.Lines = append(p.Lines, "записи взяты у "+Show(mx.Via))
	}
	return p
}

func (l *Look) dnsPart() Part {
	p, ns := Part{ID: "dns", Level: report.Skip}, l.record("NS")
	switch {
	case ns.State == Asking:
		p.Title = "Узнаю..."
	case ns.State == Unknown:
		p.Title, p.Note = "Не узнали", ns.Why
	case ns.State == Found:
		p.Level, p.Title, p.Lines, p.Note = report.Info, strings.Join(ns.owners(), ", "), hosts(ns), "Серверы DNS для этого имени"
		if ns.Via != "" {
			p.Note = "Серверы DNS имени " + Show(ns.Via) + ", куда ведет CNAME"
		}
	case l.Zone != "" && l.Zone != l.Host:
		p.Level, p.Title, p.Note = report.Info, "Зона "+Show(l.Zone), "Своих серверов DNS у имени нет, его записи в этой зоне"
	default:
		p.Title = "Серверы не названы"
	}
	return p
}

func hosts(r *Record) []string {
	var out []string
	for _, v := range r.Values {
		if v.host != "" {
			out = append(out, Show(v.host))
		}
	}
	if len(out) > 3 {
		out = append(out[:2:2], "и еще "+ui.Count(len(out)-2, "сервер", "сервера", "серверов"))
	}
	return out
}
