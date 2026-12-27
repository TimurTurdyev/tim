package why

import (
	"fmt"
	"strings"
	"time"

	"github.com/TimurTurdyev/tim/internal/ui"
	"github.com/TimurTurdyev/tim/report"
)

// was: причина прошлого сбоя - для владельца и для письма клиенту. Во втором нет ни имен служб, ни путей.
var was = map[string][2]string{
	"space":      {"Кончилось место на диске", "на сервере закончилось место"},
	"backend":    {"Приложение не принимало соединения", "программа, которая собирает страницы, не работала"},
	"busy":       {"Все процессы приложения были заняты, очередь полна", "программа, которая собирает страницы, не успевала принимать запросы"},
	"socket":     {"{web} не пускали к приложению: не было прав на сокет", "сервер не мог обратиться к программе, которая собирает страницы"},
	"upstream":   {"{web} не достучался до приложения", "сервер не мог соединиться с программой, которая собирает страницы"},
	"lookup":     {"{web} не находил адрес приложения: имени не было в DNS", "сервер не находил программу, которая собирает страницы"},
	"reply":      {"Программа сайта отвечала не по правилам", "программа сайта отвечала не по правилам"},
	"htaccess":   {"Ошибка в файле .htaccess", "в настройке сайта была ошибка"},
	"rewrite":    {"Правила перенаправления внутри сайта ходили по кругу", "страницы отправляли сами на себя"},
	"authfile":   {"{web} не мог открыть файл с паролями", "сервер не мог проверить пароль к страницам"},
	"slow":       {"Приложение не успевало ответить", "страницы собирались слишком долго, и сервер не дожидался ответа"},
	"db-access":  {"База не принимала подключение сайта", "база данных не принимала подключение сайта"},
	"db":         {"Сайт не мог подключиться к базе", "сайт не мог подключиться к базе данных"},
	"php-memory": {"Странице не хватало памяти, разрешенной PHP", "странице не хватало разрешенной ей памяти"},
	"php-time":   {"Страница не укладывалась во время, разрешенное PHP", "страница не укладывалась в разрешенное время"},
	"service":    {"Страница падала: не могла обратиться к базе или другому сервису", "сайт не мог обратиться к другому сервису"},
	"files":      {"Сайт не мог открыть свои же файлы: не было прав", "программа сайта не могла обратиться к своим файлам"},
	"exception":  {"Страница падала с ошибкой", "программа сайта падала с ошибкой"},
	"code":       {"Ошибка в коде сайта", "в программе сайта была ошибка"},
	"broke":      {"Приложение обрывало ответ", "программа сайта обрывала ответ на середине"},
	"pool":       {"{web} считал все адреса приложения сбойными и ничего им не передавал", "программа, которая собирает страницы, не справлялась"},
	"limit":      {"{web} достиг предела соединений", "сервер достиг предела одновременных соединений"},
	"limited":    {"{web} ограничивал частые запросы", "сервер ограничивал частые запросы"},
	"perm":       {"{web} не мог прочитать файлы сайта: не было прав", "сервер не мог прочитать файлы сайта"},
	"self":       {"{web} сам отвечал ошибкой: так было задано в его настройке", "сервер сам отвечал ошибкой, так было задано в его настройке"},
	"inner-tls":  {"{web} не мог установить защищенное соединение с приложением", "сервер не мог соединиться с программой, которая собирает страницы"},
	"garbled":    {"Приложение отвечало не по HTTP", "программа сайта отвечала так, что сервер ее не понимал"},
	"web-down":   {"Веб-сервер стоял", "на сервере не работала программа, которая отдает сайт"},
	"reboot":     {"Сервер перезагружался", "сервер перезагружался"},
}

// letter: письмо клиенту о прошедших сбоях. Пишем только о том, что касалось сайта целиком и уже прошло.
func (d *Day) letter() string {
	var past []Fall
	for _, f := range d.Falls {
		if f.whole() && f.Kind != Silence && !f.To.IsZero() {
			if f.Alone && f.Kind == Down {
				continue // это мог быть один робот на сломанных страницах
			}
			past = append(past, f)
		}
	}
	if len(past) == 0 || len(past) > 3 || d.More > 0 {
		return ""
	}
	why := ""
	for i, f := range past {
		word := ""
		if f.Sure == Seen {
			word = was[f.Key][1]
		}
		if i > 0 && word != why {
			word = ""
		}
		why = word
	}
	var when []string
	for _, f := range past {
		when = append(when, span(f.From, f.To, d.Asked))
	}
	out := "Сайт " + d.Site + " не работал " + strings.Join(when, " и ")
	if why != "" {
		out += ": " + why
	}
	return out + ". Сейчас он открывается."
}

// span: "26.12 с 04:00 до 04:03 (UTC+03)". Пояс назван: у клиента он может быть другим.
func span(from, to, now time.Time) string {
	from, to = from.In(now.Location()), to.In(now.Location())
	till := to.Format("15:04")
	if to.YearDay() != from.YearDay() {
		till = to.Format("02.01 15:04")
	}
	if to.Sub(from) < time.Minute {
		return from.Format("02.01 в 15:04 (UTC-07)") + " меньше минуты"
	}
	return from.Format("02.01 с 15:04") + " до " + till + from.Format(" (UTC-07)")
}

// title: время и длина сбоя.
func (f Fall) title(now time.Time) string {
	from := f.From.In(now.Location())
	out := from.Format("02.01 15:04:05")
	switch {
	case f.To.IsZero():
		return out + " и до сих пор"
	case f.long() < time.Second:
		return out
	}
	to := f.To.In(now.Location())
	layout := "15:04:05"
	if to.YearDay() != from.YearDay() {
		layout = "02.01 15:04:05"
	}
	return out + " - " + to.Format(layout) + ", " + ui.Short(f.long())
}

// what: что видели посетители.
func (f Fall) what() string {
	if f.Kind == OnePage {
		page := "одна страница, адрес не показываю: ее открывали меньше трех посетителей"
		if f.Page != "" {
			page = "одна страница: " + f.Page
		}
		return "не открывалась только " + page + ". " + ui.Count(f.Bad, "ошибка", "ошибки", "ошибок") + fmt.Sprintf(" с кодом %d", f.Code)
	}
	of := fmt.Sprintf("код %d, ошибок %d из %s", f.Code, f.Bad, ui.Count(f.Bad+f.Good, "ответа", "ответов", "ответов"))
	switch f.Kind {
	case Down:
		if f.Alone {
			return "ошибка вместо страниц: " + of + ". Заходил в это время один посетитель"
		}
		return "ошибка вместо страниц: " + of
	case Partly:
		return "ошибка у части запросов: " + of
	case Silence:
		return "ни одного запроса, хотя до и после они шли каждую минуту: похоже, сервер был недоступен"
	}
	return "сервер не отвечал"
}

// Page: ответ для глаз, сбои по порядку.
func (d Day) Page() report.Report {
	r := report.Report{Schema: "tim.why.past/1", Title: d.Site, Verdict: report.Verdict{Level: d.Level, Text: d.Text}, Data: d}
	if !d.Open && d.Now != "" {
		r.Blocks = append(r.Blocks, report.Facts{{Key: "снаружи", Value: d.Now}})
	}
	if d.Letter != "" {
		r.Blocks = append(r.Blocks, report.Facts{{Key: "клиенту", Value: d.Letter}})
	}
	if d.More > 0 {
		r.Blocks = append(r.Blocks, report.Note("Показаны последние "+ui.Count(len(d.Falls), "сбой", "сбоя", "сбоев")+", до них было еще "+fmt.Sprint(d.More)))
	}
	for _, f := range d.Falls {
		facts := report.Facts{{Key: "что", Value: f.what()}}
		if f.Text != "" {
			key := "причина"
			if f.Sure != Seen {
				key = "похоже"
			}
			facts = append(facts, report.Fact{Key: key, Value: f.Text})
		} else if f.Kind == Down || f.Kind == Partly || f.Kind == OnePage {
			facts = append(facts, report.Fact{Key: "причина", Value: "не нашел"})
		}
		if p := f.Proof; p != nil {
			line := p.Line + " (" + p.Source + ", " + stamp(p.At, d.Asked)
			if f.Times > 1 {
				line += ", " + ui.Count(f.Times, "раз", "раза", "раз")
			}
			facts = append(facts, report.Fact{Key: "улика", Value: line + ")"})
		}
		for i, n := range f.Near {
			if i == 3 {
				break
			}
			facts = append(facts, report.Fact{Key: before(n.Seconds) + map[bool]string{true: " до"}[n.Seconds > 1], Value: n.Text})
		}
		if f.After != "" {
			facts = append(facts, report.Fact{Key: "прошло", Value: "когда " + f.After})
		}
		r.Blocks = append(r.Blocks, report.Heading(f.title(d.Asked)), facts)
	}
	if len(d.Facts) > 0 {
		r.Blocks = append(r.Blocks, report.Heading("Что еще видно"))
		for _, f := range d.Facts {
			r.Blocks = append(r.Blocks, report.Note(f))
		}
	}
	var next report.Next
	for _, s := range d.Todo {
		next = append(next, report.Step{Text: s.Text, Command: s.Command})
	}
	if len(next) > 0 {
		r.Blocks = append(r.Blocks, next)
	}
	if len(d.Unread) > 0 {
		r.Blocks = append(r.Blocks, report.Note("Не прочитано: "+strings.Join(d.Unread, "; ")))
	}
	return r
}
