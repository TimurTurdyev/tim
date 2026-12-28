package oneoff

import (
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/TimurTurdyev/tim/internal/health"
	"github.com/TimurTurdyev/tim/internal/inspect"
	"github.com/TimurTurdyev/tim/internal/reach"
	"github.com/TimurTurdyev/tim/internal/ui"
	"github.com/TimurTurdyev/tim/report"
)

// Разделы карточки по порядку.
const (
	TabDNS   = "dns"
	TabHTTP  = "http"
	TabSSL   = "ssl"
	TabMail  = "mail"
	TabSEO   = "seo"
	TabSpeed = "speed"
)

// Skipped: до этого не дошло и уже не дойдет.
const (
	Skipped = "skip"

	policyKind = "DMARC"
	manyNames  = 8
	openText   = "В ответе страницы общий запрет индексации не найден"
)

// TabNames: разделы и как их звать.
var TabNames = []struct{ ID, Title string }{{TabDNS, "DNS"}, {TabHTTP, "HTTP"}, {TabSSL, "SSL"}, {TabMail, "Почта"}, {TabSEO, "SEO"}, {TabSpeed, "Скорость"}}

// Tab: раздел карточки. Окно, терминал и команда показывают одни и те же строки.
type Tab struct {
	ID    string       `json:"id"`
	Title string       `json:"title"`
	Level report.Level `json:"level"`
	Rows  []Row        `json:"rows"`
	Notes []string     `json:"notes,omitempty"` // откуда данные и чего они не значат
}

// Row: одна строка раздела. Text - ответ словами, Values - записи, Ms - замер.
type Row struct {
	ID     string       `json:"id"`
	Name   string       `json:"name"`
	State  string       `json:"state"`
	Level  report.Level `json:"level"`
	Text   string       `json:"text,omitempty"`
	Note   string       `json:"note,omitempty"`
	Fix    string       `json:"fix,omitempty"`
	Values []Value      `json:"values,omitempty"`
	Ms     int64        `json:"ms,omitempty"`
}

func (l *Look) tabs() []Tab {
	out := []Tab{
		{ID: TabDNS, Rows: l.dnsRows(), Notes: []string{"Спрошено у публичного DNS Cloudflare или Google поверх HTTPS. Время хранения считает он сам, поэтому между проверками оно меняется"}},
		{ID: TabHTTP, Rows: l.httpRows(), Notes: []string{"Один запрос GET к https://" + l.Show + "/ с этого компьютера, без переходов по перенаправлениям"}},
		{ID: TabSSL, Rows: l.sslRows(), Notes: []string{"Сертификат, который сервер показал на порту 443 для этого имени"}},
		{ID: TabMail, Rows: l.mailRows(), Notes: []string{"Прочитаны только записи этого имени. Доходят ли письма, не проверялось. DKIM лежит под именем, которое знает только отправитель"}},
		{ID: TabSEO, Rows: l.seoRows(), Notes: []string{"Прочитана разметка главной, как ее отдал сервер, без выполнения скриптов. Место в поиске по ней не узнать"}},
		{ID: TabSpeed, Rows: l.speedRows(), Notes: l.speedNotes()},
	}
	for i := range out {
		out[i].Title = TabNames[i].Title
		out[i].Level = report.Skip
		for _, r := range out[i].Rows {
			out[i].Level = max(out[i].Level, r.Level)
		}
	}
	return out
}

func (l *Look) over() bool { return !l.Ended.IsZero() }

func (r *Record) row() Row {
	return Row{ID: strings.ToLower(r.Type), Name: r.Type, State: r.State, Level: report.Skip, Text: r.Why, Values: r.Values}
}

func (l *Look) dnsRows() []Row {
	out := make([]Row, 0, len(l.Records))
	for i := range l.Records {
		r := &l.Records[i]
		row := r.row()
		if r.Via != "" && len(r.Values) > 0 {
			row.Note = "записи взяты у " + Show(r.Via) + ", куда ведет CNAME"
		}
		switch r.State {
		case Found:
			row.Level = report.Info
		case Unknown:
			row.Level = report.Warn
		}
		out = append(out, row)
	}
	return out
}

// stepRow: шаг проверки. Пропущенный говорит, где все кончилось.
func (l *Look) stepRow(id, name string) Row {
	i := slices.IndexFunc(l.Steps, func(s reach.Step) bool { return s.ID == id })
	s := l.Steps[i]
	r := Row{ID: s.ID, Name: name, State: Found, Level: s.Level, Text: s.Text, Note: s.Note}
	switch s.State {
	case reach.Waiting, reach.Asking:
		r.State, r.Level, r.Text = Asking, report.Skip, ""
		if l.over() {
			r.State, r.Text = Skipped, "Не проверялось: соединяться не с чем"
		}
	case reach.Failed, reach.Late:
		r.State = Unknown
	case reach.Skipped:
		r.State, r.Level = Skipped, report.Skip
		if l.web != nil && l.web.Stop != "" && id != reach.Route {
			r.Text = "Не дошло: проверка кончилась на шаге " + l.web.Step(l.web.Stop).Name
		}
	}
	return r
}

func (l *Look) httpRows() []Row {
	out := []Row{l.stepRow(reach.TCP, "Соединение"), l.stepRow(reach.Route, "Маршрут"), l.stepRow(reach.HTTP, "Ответ")}
	if w := l.web; w != nil && w.Status > 0 {
		out[2].Text, out[2].Note, out[2].Level = "код "+strconv.Itoa(w.Status), "", w.Level
		if w.Status/100 == 3 && w.Status != 304 {
			r := Row{ID: "redirect", Name: "Направляет", State: Found, Level: l.Verdict.Level, Text: "на " + Show(plain(w.Redirect)), Note: "Путь и параметры отброшены. Туда проверка не ходила"}
			if w.Redirect == "" {
				r.State, r.Text, r.Note = Absent, "Перенаправление без адреса", ""
			}
			out = append(out, r)
		}
	}
	return out
}

func (l *Look) sslRows() []Row {
	step := l.stepRow(reach.TLS, "Проверка")
	c := l.Cert
	if c == nil {
		return []Row{step}
	}
	if c.Good {
		step.Text = "Сертификат принят: имя, срок и подпись подходят"
	} else {
		step.Text, step.Note, step.Fix = l.Verdict.Text, l.Verdict.Why, l.Verdict.Fix
	}
	now := l.Ended
	if now.IsZero() {
		now = time.Now()
	}
	till := Row{ID: "till", Name: "Действует", State: Found, Level: report.OK, Text: c.From.Local().Format(day) + " - " + c.Till.Local().Format(day)}
	switch days := ui.DaysUntil(c.Till, now); {
	case now.After(c.Till):
		till.Level, till.Note = report.Bad, "срок вышел"
	case now.Before(c.From):
		till.Level, till.Note = report.Bad, "срок еще не начался"
	default:
		till.Note = "осталось " + ui.Count(days, "день", "дня", "дней")
		if days <= health.CertWarnDays {
			till.Level = report.Warn
		}
	}
	by := Row{ID: "issuer", Name: "Выдал", State: Found, Level: report.Skip, Text: c.Issuer}
	if c.Issuer == "" {
		by.State, by.Text = Absent, "не сказано"
	}
	names := Row{ID: "names", Name: "Для имен", State: Found, Level: report.Skip, Text: strings.Join(c.Names[:min(len(c.Names), manyNames)], ", ")}
	if more := len(c.Names) - manyNames; more > 0 {
		names.Text += " и еще " + strconv.Itoa(more)
	}
	if len(c.Names) == 0 {
		names.State, names.Text = Absent, "имен нет"
	}
	return []Row{step, till, by, names}
}

// texts: TXT этого имени, если их прочитали.
func (r *Record) texts() []string {
	out := make([]string, 0, len(r.Values))
	for _, v := range r.Values {
		out = append(out, v.Text)
	}
	return out
}

func (l *Look) mailRows() []Row {
	mx, txt := l.record("MX"), l.record("TXT")
	first := mx.row()
	if mx.State == Found {
		first.Level = report.Info
	}
	if mx.State == Absent {
		first.Note = "О приеме писем это не говорит: без MX их могут слать на адрес самого имени"
	}
	spf := Row{ID: "spf", Name: "SPF", State: txt.State, Level: report.Skip, Text: txt.Why}
	if txt.State == Found || txt.State == Absent {
		spf.judge(inspect.AnalyzeSPF(txt.texts()))
		if spf.State == Absent {
			spf.Text = "SPF нет: кому можно слать почту от этого имени, не сказано"
			if !mx.accepts() {
				spf.Level = report.Skip
			}
		}
	}
	policy := l.DMARC.row()
	if l.DMARC.State == Found {
		policy.Values = nil
		policy.judge(inspect.AnalyzeDMARC(l.DMARC.texts()))
	}
	if policy.State == Absent {
		policy.Text = "У этого имени своей политики нет"
		policy.Level = report.Skip
		if parent := inspect.Registrable(l.Host); parent != l.Host {
			policy.Note = "Для " + Show(parent) + " она может быть. Туда проверка не ходила"
		} else if mx.accepts() {
			policy.Level = report.Warn
		}
	}
	return []Row{first, spf, policy}
}

// judge: запись политики и что в ней не так.
func (r *Row) judge(text string, found []inspect.Finding) {
	if text == "" {
		r.State, r.Level = Absent, report.Warn
		return
	}
	r.State, r.Level, r.Values = Found, report.OK, []Value{{Text: text}}
	var said []string
	for _, f := range found {
		said = append(said, f.Text)
		r.Level = max(r.Level, min(f.Level, report.Warn))
	}
	r.Text = strings.Join(said, "; ")
}

func (l *Look) seoRows() []Row {
	names := []struct{ id, name, none string }{{"title", "Заголовок", "Тега title нет: поиск придумает заголовок сам"}, {"description", "Описание", "Нет, это не ошибка: поиск возьмет отрывок со страницы"},
		{"canonical", "Canonical", "Нет, это не ошибка: главный адрес страницы не назван"}, {"robots", "Robots", openText}, {"h1", "H1", "Заголовка h1 нет"}}
	out := make([]Row, 0, len(names))
	p := l.Page
	if p == nil || p.Why != "" {
		r := Row{ID: "page", Name: "Страница", State: Asking, Level: report.Skip}
		if p != nil {
			r.State, r.Text = Unknown, p.Why
			if p.Closed {
				return []Row{r, {ID: "robots", Name: "Robots", State: Found, Level: report.Warn, Text: p.Robots.Text, Note: "Просит поисковики не показывать этот ответ"}}
			}
		} else if l.over() {
			r.State, r.Text = Skipped, "Страницу не читали: до ответа сайта не дошло"
		}
		return []Row{r}
	}
	for i, m := range []Mark{p.Title, p.Description, p.Canonical, p.Robots, p.H1} {
		r := Row{ID: names[i].id, Name: names[i].name, State: m.State, Level: report.OK, Text: m.Text}
		switch m.State {
		case Absent:
			r.Text, r.Level = names[i].none, report.Skip
		case Unknown:
			r.Text, r.Level = "Не узнали: страница прочитана не вся", report.Skip
		}
		out = append(out, r)
	}
	if p.Title.State == Absent {
		out[0].Level = report.Warn
	}
	for i, m := range []Mark{p.Title, p.Description} {
		if m.State == Found {
			out[i].Note = m.length()
		}
	}
	if p.Canonical.State == Found {
		out[2].Note = map[string]string{sameHome: "указывает на эту же страницу", samePage: "указывает на другую страницу этого сайта", otherSite: "указывает на другой сайт: в поиск попадет он", badLink: "это не адрес страницы"}[p.leads]
		if p.leads == otherSite || p.leads == badLink {
			out[2].Level = report.Warn
		}
	}
	switch {
	case p.Closed:
		out[3].Level, out[3].Note = report.Warn, "Просит поисковики не показывать страницу"
	case p.Cut && p.Robots.State == Found:
		out[3].Note = "Страница прочитана не вся: запрет индексации может стоять ниже"
	}
	if p.Heads > 1 {
		out[4].Note = "на странице их " + strconv.Itoa(p.Heads)
		if p.Cut {
			out[4].Note = "в прочитанной части их " + strconv.Itoa(p.Heads)
		}
	}
	return out
}

func (l *Look) speedRows() []Row {
	what := map[string]string{timeDNS: "A и AAAA через DNS поверх HTTPS, вместе с соединением до него", timeTCP: "с адресом сайта, порт 443", timeTLS: "рукопожатие и проверка сертификата", timeFirst: "от отправки запроса до начала ответа"}
	out := make([]Row, 0, len(l.Speed))
	for _, t := range l.Speed {
		r := Row{ID: t.ID, Name: t.Name, State: t.State, Level: report.Skip, Note: what[t.ID], Ms: t.Ms}
		switch t.State {
		case Found:
			r.Level, r.Text = report.Info, strconv.FormatInt(t.Ms, 10)+" мс"
		case Unknown:
			r.Text = "Ответа не было, мерить нечего"
		case Skipped:
			r.Text = "Не дошло"
		}
		out = append(out, r)
	}
	return out
}

func (l *Look) speedNotes() []string {
	out := []string{"Один замер с этого компьютера. Сколько грузится вся страница с картинками и скриптами, он не говорит"}
	if l.Guard() != nil {
		out = append(out, "Первый байт пришел от защиты "+l.Guard().Name+", а не от самого сайта")
	}
	if l.Tunnel {
		out = append(out, "Соединение шло через VPN: без него числа могут отличаться")
	}
	return out
}

// policies: SPF и DMARC одной строкой для схемы.
func (l *Look) policies() string {
	rows, words := l.mailRows(), []string{}
	for _, r := range rows[1:] {
		word := map[string]string{Found: "есть", Absent: "нет", Unknown: "не узнали", Asking: "жду"}[r.State]
		words = append(words, r.Name+" "+word)
	}
	return strings.Join(words, ", ")
}
