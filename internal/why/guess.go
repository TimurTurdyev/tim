package why

import (
	"slices"
	"strconv"

	"github.com/TimurTurdyev/tim/internal/oneoff"
	"github.com/TimurTurdyev/tim/internal/reach"
	"github.com/TimurTurdyev/tim/internal/srvinfo"
)

// guess: улики нет. Называем только то, что случилось незадолго до первой ошибки, и не говорим, что это причина.
func (j *judge) guess() {
	j.a.Key, j.a.Sure, j.a.Text = "unknown", Unknown, "Причину не нашел: "+lower(j.r.Text)
	if j.neighbors(); len(j.a.Near) > 0 {
		n := j.a.Near[0]
		j.a.Key, j.a.Sure, j.a.Text = "near", Near, "Причину не нашел, но "+before(n.Seconds)+" до первой ошибки: "+n.Text
		if n.Seconds <= 1 {
			j.a.Text = "Причину не нашел, но в одну секунду с первой ошибкой: " + n.Text
		}
	}
	mine := j.mine()
	own := slices.IndexFunc(mine, func(e srvinfo.WhyError) bool { return !e.App && signOf(e) < 0 })
	app := slices.IndexFunc(mine, func(e srvinfo.WhyError) bool { return e.App })
	switch {
	case own >= 0 && j.reached():
		j.proof(mine[own])
		j.a.Text = "Причину не знаю, но " + j.web() + " записал ошибку на наш же запрос"
	case app >= 0: // само сообщение не показываем: в него пишут что угодно, вплоть до паролей
		j.fact("На наш запрос приложение записало в журнал ошибок " + j.web() + ": " + kindOf(mine[app]))
		j.todo("прочитать его", "tim server "+j.Alias+" --run errors")
	case len(mine) > 0:
	case j.fine():
		j.fact("Этот сервер ответил tim без ошибки: ее отдал другой сервер, или она уже прошла")
	case j.kind != code || j.unwritten():
	case !j.reached():
		j.fact("Свой запрос в журналах сервера tim не узнал")
	case !j.blindErrors():
		j.fact(j.web() + " своей ошибки на наш запрос не записал: код " + strconv.Itoa(j.r.Status) + " отдало приложение или правило в его настройке")
	}
	if len(j.w.AppLogs) > 0 {
		j.fact("Журнал самого приложения tim не читает: " + j.w.AppLogs[0])
	}
}

// NoServer: снаружи видно, а внутрь не попасть. reason - почему.
func NoServer(a Answer, r *reach.Result, reason string, dead bool) Answer {
	if a.Key != "" { // сертификат виден и снаружи
		a.Unread = append(a.Unread, "сервер: "+reason)
		return a
	}
	a.Key, a.Text, a.Sure = "no-server", r.Text+". Дальше не вижу: "+reason, Unknown
	if a.Open {
		a.Text, a.Who = "Сайт открывается не всегда: "+lower(a.Text), Part
		return a
	}
	if dead { // письма нет: так же выглядит и сервер, который закрыт только для этого компьютера
		a.Key, a.Text, a.Sure = "dead", "Сервер не отвечает ни сайту, ни ssh: выключен, завис или закрыт сетью", Seen
		a.Todo = append(a.Todo, Step{"посмотреть на него в панели хостинга", ""})
	} else if kind(r) == code && r.Status >= 500 {
		a.Letter = letter(a, code, oneoff.Verdict{Key: "error"}.Plain)
	}
	return a
}
