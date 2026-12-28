package oneoff

import (
	"cmp"
	"embed"
	"html/template"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/TimurTurdyev/tim/internal/health"
	"github.com/TimurTurdyev/tim/internal/inspect"
	"github.com/TimurTurdyev/tim/internal/ui"
	"github.com/TimurTurdyev/tim/report"
)

//go:embed report.html
var pages embed.FS

var page = template.Must(template.ParseFS(pages, "report.html"))

// Fact: строка отчета клиенту. Только свои слова, числа и сроки: ничего из того, что прислал сервер или DNS.
type Fact struct {
	Name, Text, Tone string
	Was              string // что было в прошлый раз, если стало иначе

	key string // по чему сравнивать, если не по тексту: остаток дней и замеры меняются сами
}

type sheet struct {
	Name, Date, Tone, Said, Todo string
	Also                         []string
	Facts                        []Fact
	Changes                      []string
	Since                        string
}

// Report: отчет одним файлом без внешних ссылок и скриптов, с видом для печати. В нем те же слова, что в Letter.
func Report(l Look, d *Diff) string {
	s := sheet{Name: l.Show, Date: l.when(d), Tone: tone(l.Verdict.Level), Said: l.Verdict.told() + ".", Facts: l.facts()}
	if todo := plainWords[l.Verdict.class()].todo; todo != "" {
		s.Todo = strings.ToUpper(todo[:len("я")]) + todo[len("я"):] + "."
	}
	for _, n := range l.Notes {
		if !slices.Contains(s.Also, n.told) {
			s.Also = append(s.Also, n.told)
		}
	}
	if d != nil {
		s.Since = d.When()
		s.Changes = d.told()[1:]
		for i, line := range s.Changes {
			s.Changes[i] = strings.TrimPrefix(line, "- ")
		}
		if len(d.Changes) == 0 {
			s.Changes = d.told()
		}
		for i, f := range s.Facts {
			if j := slices.IndexFunc(d.before, func(o Fact) bool { return o.Name == f.Name }); j >= 0 && d.before[j].same() != f.same() {
				s.Facts[i].Was = d.before[j].Text
			}
		}
	}
	var b strings.Builder
	if err := page.Execute(&b, s); err != nil {
		return ""
	}
	return b.String()
}

func (f Fact) same() string { return cmp.Or(f.key, f.Text) }

func tone(l report.Level) string {
	return map[report.Level]string{report.Bad: "bad", report.Warn: "warn", report.OK: "ok"}[l]
}

func (l *Look) facts() []Fact {
	var out []Fact
	add := func(name, text string, level report.Level) {
		out = append(out, Fact{Name: name, Text: text, Tone: tone(level)})
	}
	switch n := len(l.addrs()); {
	case n > 0:
		add("Адрес в DNS", "найден, всего "+strconv.Itoa(n), report.OK)
	case l.record("A").State == Unknown || l.record("AAAA").State == Unknown:
		add("Адрес в DNS", "узнать не удалось", report.Skip)
	default:
		add("Адрес в DNS", "не найден", report.Bad)
	}
	switch w := l.web; {
	case w != nil && w.Guard != nil:
		add("Ответ сервера", "ответила защита от роботов", l.Verdict.Level)
	case w != nil && w.Status > 0:
		add("Ответ сервера", "код "+strconv.Itoa(w.Status), l.Verdict.Level)
	default:
		add("Ответ сервера", "не получен", report.Skip)
	}
	if l.Ask != nil {
		add("Запрос к сайту", "с особыми настройками, обычному посетителю сайт мог бы ответить иначе", report.Skip)
	}
	if c := l.Cert; c == nil {
		add("Сертификат", "не проверен", report.Skip)
	} else {
		text, level := "действует до "+c.Till.Local().Format(day), report.OK
		if days := ui.DaysUntil(c.Till, l.Ended); l.Ended.After(c.Till) {
			text, level = "просрочен, действовал до "+c.Till.Local().Format(day), report.Bad
		} else if !c.Good {
			text, level = "не принят", report.Bad
		} else {
			text += ", осталось " + ui.Count(days, "день", "дня", "дней")
			if days <= health.CertWarnDays {
				level = report.Warn
			}
		}
		add("Сертификат", text, level)
		out[len(out)-1].key = tone(level) + c.Till.String()
	}
	return append(append(append(out, l.mailFacts()...), l.pageFacts()...), l.speedFacts()...)
}

func (l *Look) mailFacts() []Fact {
	mx := l.record("MX")
	first := Fact{Name: "Почта", Text: "отдельная запись не найдена"}
	switch {
	case mx.State == Unknown:
		first.Text = "узнать не удалось"
	case mx.accepts():
		first = Fact{Name: "Почта", Text: "направлена, серверов " + strconv.Itoa(len(mx.Values)), Tone: "ok"}
	case mx.State == Found:
		first.Text = "домен писем не принимает, так указано явно"
	}
	out := []Fact{first}
	for _, r := range l.mailRows()[1:] {
		f := Fact{Name: map[string]string{"spf": "Кто может отправлять письма от имени домена (SPF)", "dmarc": "Что делать с подделками (DMARC)"}[r.ID], Tone: tone(r.Level)}
		switch r.State {
		case Found:
			f.Text = "задано"
			if r.Level >= report.Warn {
				f.Text = "задано с замечанием"
			}
			if r.ID == "dmarc" {
				f.Text = policy(l.DMARC.texts())
			}
		case Absent:
			f.Text = "не задано"
		default:
			f.Text = "узнать не удалось"
		}
		out = append(out, f)
	}
	return out
}

func policy(txt []string) string {
	_, found := inspect.AnalyzeDMARC(txt)
	for _, f := range found {
		said, _, _ := strings.Cut(f.Text, ":")
		if s := map[string]string{"p=reject": "не принимать", "p=quarantine": "класть в спам", "p=none": "только наблюдать"}[said]; s != "" {
			return s
		}
	}
	return "задано с замечанием"
}

func (l *Look) pageFacts() []Fact {
	p := l.Page
	if p == nil || p.Why != "" {
		return []Fact{{Name: "Главная страница", Text: "разметка не прочитана"}}
	}
	var out []Fact
	for _, m := range p.marks() {
		f := Fact{Name: m.name, Tone: "ok"}
		switch {
		case !m.mark.known():
			f.Text, f.Tone = "узнать не удалось, страница прочитана не вся", ""
		case m.name == robotsName:
			f.Text = "в ответе страницы общий запрет индексации не найден"
			if p.Closed {
				f.Text, f.Tone = "страница просит ее не показывать", "warn"
			}
		case m.mark.State == Absent:
			f.Text, f.Tone = "нет", ""
			if m.name == "Заголовок страницы" {
				f.Tone = "warn"
			}
		case m.name == linkName:
			f.Text = map[string]string{sameHome: "эта же страница", samePage: "другая страница этого сайта", otherSite: "другой сайт", badLink: "указан с ошибкой"}[p.leads]
			if p.leads == otherSite || p.leads == badLink {
				f.Tone = "warn"
			}
		default:
			f.Text = "есть, " + m.mark.length()
		}
		switch m.name {
		case linkName:
			f.Name = "Основной адрес страницы"
		case robotsName:
			f.Name = "Показ в поиске"
		}
		out = append(out, f)
	}
	return out
}

func (l *Look) speedFacts() []Fact {
	var out []Fact
	for _, t := range l.Speed {
		if t.State == Found {
			out = append(out, Fact{Name: "Скорость: " + strings.ToLower(t.Name[:len("А")]) + t.Name[len("А"):], Text: strconv.FormatInt(t.Ms, 10) + " мс", key: "-"})
		}
	}
	return out
}

// FileName: имя файла отчета. Кириллицу файлы держат, поэтому имя - как его пишут люди.
func FileName(host string, at time.Time) string {
	return Show(host) + "-" + at.Local().Format(time.DateOnly) + ".html"
}
