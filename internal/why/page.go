package why

import (
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/TimurTurdyev/tim/internal/ui"
	"github.com/TimurTurdyev/tim/report"
)

var whoWords = map[string]string{All: "у всех", Others: "не только у тебя, у других тоже", Part: "у части посетителей", Me: "только у тебя", Nobody: "неизвестно"}

// Page: ответ для глаз. Сначала то, что надо знать и сказать клиенту, доказательства ниже.
func (a Answer) Page() report.Report {
	r := report.Report{Schema: "tim.why/1", Title: a.name(), Verdict: report.Verdict{Level: a.Level, Text: a.Text}, Data: a}
	if a.Level == report.OK {
		for _, f := range a.Facts {
			r.Blocks = append(r.Blocks, report.Note(f))
		}
		if a.Key == "open" {
			r.Blocks = append(r.Blocks, report.Next{{Text: "падал ли он за сутки", Command: "tim why " + a.Site + " --past"}})
		}
		return r
	}
	var top report.Facts
	if a.Key != "proxy" && a.Key != "no-net" && (a.Slow == nil || a.Who != Nobody) {
		top = append(top, report.Fact{Key: "у кого", Value: whoWords[a.Who]})
	}
	if o := a.Outage; o != nil {
		top = append(top, report.Fact{Key: "когда", Value: o.words(a.Asked)})
	}
	if a.Outside != "" && !strings.Contains(a.Text, a.Outside) {
		top = append(top, report.Fact{Key: "снаружи", Value: a.Outside})
	}
	r.Blocks = append(r.Blocks, top)
	if a.Letter != "" {
		r.Blocks = append(r.Blocks, report.Facts{{Key: "клиенту", Value: a.Letter}})
	}
	var next report.Next
	for _, s := range a.Todo {
		switch {
		case s.Command == "":
			r.Blocks = append(r.Blocks, report.Facts{{Key: "сделать", Value: s.Text}})
			continue
		case !strings.HasPrefix(s.Command, "tim "): // чужую команду окно не выполняет, поэтому она видна целиком
			r.Blocks = append(r.Blocks, report.Facts{{Key: s.Text, Value: s.Command}})
			continue
		}
		next = append(next, report.Step{Text: s.Text, Command: s.Command})
	}
	if len(next) > 0 {
		r.Blocks = append(r.Blocks, next)
	}
	if p := a.Proof; p != nil {
		from := p.Source
		if a.Server != "" {
			from += " на " + a.Server
		}
		if !p.At.IsZero() {
			from += ", " + stamp(p.At, a.Asked)
		}
		r.Blocks = append(r.Blocks, report.Heading("Улика"), report.Facts{{Key: "строка", Value: p.Line}, {Key: "откуда", Value: from}})
	}
	if len(a.Near) > 0 {
		list := report.Facts{}
		for _, n := range a.Near {
			list = append(list, report.Fact{Key: before(n.Seconds), Value: n.Text})
		}
		head := "До первой ошибки"
		if a.Slow != nil {
			head = "До первого медленного ответа"
		}
		r.Blocks = append(r.Blocks, report.Heading(head), list)
	}
	if len(a.Facts) > 0 {
		r.Blocks = append(r.Blocks, report.Heading("Что еще видно"))
		for _, f := range a.Facts {
			r.Blocks = append(r.Blocks, report.Note(f))
		}
	}
	if len(a.Unread) > 0 {
		r.Blocks = append(r.Blocks, report.Note("Не прочитано: "+strings.Join(a.Unread, "; ")))
	}
	return r
}

func (o Outage) words(now time.Time) string {
	if o.page {
		return o.lost(now)
	}
	if o.slow {
		return o.slowly(now)
	}
	out := "с " + stamp(o.From, now) + ", уже " + ui.Short(now.Sub(o.From).Round(time.Second))
	if o.Before.IsZero() {
		out = "с " + stamp(o.From, now) + " или раньше: хороших ответов до этого в журнале нет"
	}
	if o.Bad == 0 {
		return out
	}
	out += fmt.Sprintf(". Ошибок %d из %d ответов", o.Bad, o.Bad+o.Good)
	return out
}

// lost: страницу открывают не каждую минуту, поэтому известны только последний хороший ответ и первый отказ.
func (o Outage) lost(now time.Time) string {
	bad := ", отказов " + strconv.Itoa(o.Bad)
	if o.Good > 0 {
		return fmt.Sprintf("с %s отвечает то так, то так: отказов %d из %d ответов", stamp(o.From, now), o.Bad, o.Bad+o.Good)
	}
	if o.Before.IsZero() {
		return "первый отказ в " + stamp(o.From, now) + bad + ". Хороших ответов в журнале нет, он с " + stamp(o.Since, now)
	}
	return "последний раз открылась в " + stamp(o.Before, now) + ", первый отказ в " + stamp(o.From, now) + bad
}

// slowly: страница бывает и быстрой, тогда важнее, какой она чаще.
func (o Outage) slowly(now time.Time) string {
	out := "с " + stamp(o.From, now)
	if o.Before.IsZero() {
		out += " или раньше: быстрых ответов до этого в журнале нет"
	}
	if !o.Before.IsZero() {
		out += ", до этого открывалась быстро"
	}
	return out + fmt.Sprintf(". Медленных ответов %d из %d", o.Bad, o.Bad+o.Good)
}

// before: порядок событий одной секунды журналы не скажут.
func before(sec int) string {
	if sec <= 1 {
		return "в ту же секунду"
	}
	return "за " + ui.Short(time.Duration(sec)*time.Second)
}
