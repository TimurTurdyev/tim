package sites

import (
	"strings"
	"time"

	"github.com/TimurTurdyev/tim/internal/health"
	"github.com/TimurTurdyev/tim/internal/history"
	"github.com/TimurTurdyev/tim/internal/level"
	"github.com/TimurTurdyev/tim/internal/reach"
	"github.com/TimurTurdyev/tim/internal/tui"
	"github.com/TimurTurdyev/tim/internal/ui"
)

// page: все, что известно мониторингу, - итог, шаги, общая проверка с давностью каждого ответа.
func (s *siteState) page(w int, bad error) []string {
	var out []string
	add := func(indent int, text string) { out = append(out, tui.PageText(text, w, indent)...) }
	// В пути наверху длинное имя обрезано.
	if ui.Width(s.host) > w-40 {
		add(0, ui.Strong(s.host))
		out = append(out, "")
	}
	if bad != nil {
		add(0, ui.Bad("\u2715 список сайтов не прочитан, проверить нельзя: "+ui.ShortErr(bad)))
		out = append(out, "")
	}
	add(0, level.Lamp(s.headline()))
	switch {
	case s.run != nil:
		add(2, ui.Info("сейчас проверяется, прежние ответы на месте, пока не пришли новые"))
	case s.open != nil:
		add(2, ui.Dim("с этой машины, "+webDate(s.open.at)+", "+s.seen()))
	}
	if o := s.open; o != nil {
		if o.why != "" && o.why != o.text {
			add(2, o.why)
		}
		if o.fix != "" {
			add(2, ui.Info(o.fix))
		}
	}
	for _, c := range s.causes() {
		out = append(out, "")
		why := strings.TrimPrefix(c.Detail, c.Name+": ")
		if why == "" {
			why = c.Text
		}
		add(0, level.Lamp(c.Level, c.Name+": "+why))
		if c.Fix != "" && !s.advised(c.Fix) {
			add(2, ui.Info(c.Fix))
		}
	}
	if missed := s.missed(); !s.at.IsZero() && len(missed) > 0 {
		out = append(out, "")
		add(0, ui.Warn("\u25b2 проверено не все: "+strings.Join(missed, ", ")))
	}
	return append(append(out, s.ladder(w)...), s.facts(w)...)
}

// ladder: шаги с их ответами. Рядом с непройденным шагом - его прошлый ответ, с пометкой, что он прошлый.
func (s *siteState) ladder(w int) []string {
	out := []string{"", tui.PageHead("По шагам")}
	busy := s.run != nil && s.run.kind == history.Steps
	if !busy && s.last == nil {
		return append(out, tui.PageText(ui.Dim("Еще не проверяли. s - пройти DNS, маршрут, соединение, TLS и HTTP по очереди"), w, 0)...)
	}
	var list []reach.Step
	if busy {
		list = s.run.steps
	} else {
		r := s.last
		list = r.Steps
		text := "дошло до ответа"
		switch {
		case r.Proxy:
			text = "не проверить: для адреса задан прокси"
		case r.Stop != "":
			text = "остановилось на шаге " + r.Step(r.Stop).Name
		}
		out = append(out, tui.PageText(text+ui.Dim(" \u00b7 "+ui.Ago(r.Ended)), w, 0)...)
		for _, c := range r.Caveats() {
			out = append(out, tui.PageText(ui.Warn("\u25b2 "+c), w, 0)...)
		}
	}
	for _, p := range list {
		text := p.Text
		switch p.State {
		case reach.Asking:
			text = "жду ответа"
		case reach.Waiting:
			text = "в очереди"
		}
		if !busy && s.last.Proxy {
			text = "не проверено"
		}
		out = append(out, tui.PageFact(p.Name, stepLamp(p, text), w)...)
		for _, more := range []string{p.Rule, p.Note, s.wasStep(p)} {
			if more != "" {
				out = append(out, tui.PageFact("", ui.Dim(more), w)...)
			}
		}
	}
	if r := s.last; !busy && !r.Proxy && len(r.Caveats()) == 0 {
		out = append(out, tui.PageText(ui.Dim("Один запрос с этой машины: как сайт открывается у других, по нему не узнать"), w, 0)...)
	}
	return out
}

func (s *siteState) wasStep(p reach.Step) string {
	old, ok := s.good[p.ID]
	if !ok || p.State == reach.Done {
		return ""
	}
	return "прошлый ответ: " + old.Text + ", " + ui.Ago(old.At)
}

// facts: общая проверка, у каждого ответа свое время, у почты - по записям.
func (s *siteState) facts(w int) []string {
	out := []string{"", tui.PageHead("Последняя общая проверка")}
	if s.at.IsZero() && len(s.row.Checks) == 0 {
		return append(out, tui.PageText(ui.Dim("Еще не было. c - спросить ответ, сертификат, почту и срок домена"), w, 0)...)
	}
	if s.at.IsZero() {
		out = append(out, tui.PageText(ui.Dim("Сам сайт еще не проверяли, известно только это"), w, 0)...)
	}
	for _, c := range s.row.Checks {
		if c.Level == level.Skip && len(c.Parts) == 0 {
			if c.Name != regName {
				out = append(out, tui.PageFact(c.Name, level.Lamp(level.Skip, "не проверено"), w)...)
			}
			continue
		}
		text := level.Lamp(c.Level, c.Text)
		if c.By != "" {
			text += " от " + c.By
		}
		if c.Incomplete() {
			text += ", прочитано не все"
		}
		out = append(out, tui.PageFact(c.Name, text+ago(s.factAt(c)), w)...)
		out = append(out, mailParts(c, w)...)
	}
	return out
}

func mailParts(c health.Check, w int) []string {
	var out []string
	for _, p := range c.Parts {
		text := "в порядке"
		switch {
		case p.Level == level.Skip:
			text = "DNS не ответил"
		case len(p.Why) > 0:
			text = strings.Join(p.Why, "; ")
		}
		text = level.Lamp(p.Level, p.Name+": "+text)
		if p.Old() {
			text += ago(p.At) + ui.Dim(", последний раз DNS не ответил")
		}
		out = append(out, tui.PageFact("", text, w)...)
	}
	return out
}

func ago(t time.Time) string {
	if t.IsZero() {
		return ""
	}
	return ui.Dim(" \u00b7 " + ui.Ago(t))
}
