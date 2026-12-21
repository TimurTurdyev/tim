package sites

import (
	"strings"
	"time"

	"github.com/TimurTurdyev/tim/internal/history"
	"github.com/TimurTurdyev/tim/internal/level"
	"github.com/TimurTurdyev/tim/internal/oneoff"
	"github.com/TimurTurdyev/tim/internal/reach"
)

const (
	knownNote   = "Из мониторинга: последнее, что ответили обычной проверке, шагам и наблюдению. Сейчас никто ничего не спрашивал"
	unwatched   = "Мониторинг этого не смотрит, нужна разовая проверка"
	neverSeen   = "Еще не проверяли"
	registerRow = "Регистрация"
)

// KnownTabs: что мониторинг знает о своем сайте, по тем же разделам, что у разовой проверки. В сеть не ходит.
func KnownTabs(host string) []oneoff.Tab {
	s := stateOf(host)
	return s.tabs()
}

func (s *siteState) tabs() []oneoff.Tab {
	rows := map[string][]oneoff.Row{
		oneoff.TabDNS:   append(s.stepRows(reach.DNS), s.knownRow(regName, registerRow)),
		oneoff.TabHTTP:  append([]oneoff.Row{s.openRow()}, s.stepRows(reach.Route, reach.TCP, reach.HTTP)...),
		oneoff.TabSSL:   append([]oneoff.Row{s.knownRow(certName, "Сертификат")}, s.stepRows(reach.TLS)...),
		oneoff.TabMail:  s.mailRows(),
		oneoff.TabSEO:   {{ID: oneoff.TabSEO, Name: "SEO", State: oneoff.Skipped, Text: unwatched}},
		oneoff.TabSpeed: {{ID: oneoff.TabSpeed, Name: "Скорость", State: oneoff.Skipped, Text: unwatched}},
	}
	out := make([]oneoff.Tab, 0, len(oneoff.TabNames))
	for _, n := range oneoff.TabNames {
		t := oneoff.Tab{ID: n.ID, Title: n.Title, Rows: rows[n.ID]}
		for _, r := range t.Rows {
			t.Level = max(t.Level, r.Level)
		}
		if n.ID != oneoff.TabSEO && n.ID != oneoff.TabSpeed {
			t.Notes = []string{knownNote}
		}
		out = append(out, t)
	}
	return out
}

func (s *siteState) openRow() oneoff.Row {
	r := oneoff.Row{ID: "open", Name: "Ответ", State: oneoff.Skipped, Text: neverSeen}
	if o := s.open; o != nil {
		_, text := s.headline()
		r = oneoff.Row{ID: r.ID, Name: r.Name, State: oneoff.Found, Level: o.level, Text: text, Note: dated(kindNames[o.kind], o.at), Fix: o.fix}
	}
	return r
}

func (s *siteState) knownRow(check, name string) oneoff.Row {
	c := s.row.Get(check)
	r := oneoff.Row{ID: check, Name: name, State: oneoff.Skipped, Text: neverSeen}
	switch {
	case c.Level == level.Skip && s.at.IsZero():
	case c.Level == level.Skip:
		r.State, r.Text, r.Note = oneoff.Unknown, "Ответа не было", dated(kindNames[history.Check], s.at)
	default:
		r = oneoff.Row{ID: check, Name: name, State: oneoff.Found, Level: c.Level, Text: c.Text, Note: dated(kindNames[history.Check], s.factAt(c)), Fix: c.Fix}
		if why := strings.TrimPrefix(c.Detail, c.Name+": "); c.Level >= level.Warn && why != "" {
			r.Text = why
		}
	}
	return r
}

func (s *siteState) mailRows() []oneoff.Row {
	c := s.row.Get(mailName)
	out := []oneoff.Row{s.knownRow(mailName, "Почта")}
	for _, p := range c.Parts {
		at := p.At
		if at.IsZero() {
			at = s.factAt(c)
		}
		r := oneoff.Row{ID: strings.ToLower(p.Name), Name: p.Name, State: oneoff.Found, Level: p.Level, Text: "в порядке", Note: dated("", at)}
		if p.Level == level.Skip {
			r.State, r.Text = oneoff.Unknown, "DNS не ответил"
		} else if len(p.Why) > 0 {
			r.Text = strings.Join(p.Why, "; ")
		}
		out = append(out, r)
	}
	return out
}

// stepRows: шаги последней проверки по шагам, если она была.
func (s *siteState) stepRows(ids ...string) []oneoff.Row {
	if s.last == nil || s.last.Proxy {
		return nil
	}
	var out []oneoff.Row
	for _, id := range ids {
		p := s.last.Step(id)
		r := oneoff.Row{ID: "step-" + id, Name: "Шаг " + p.Name, State: oneoff.Found, Level: p.Level, Text: p.Text, Note: dated(kindNames[history.Steps], s.last.Ended)}
		switch p.State {
		case reach.Failed, reach.Late:
			r.State, r.Level = oneoff.Unknown, level.Bad
		case reach.Skipped:
			r.State, r.Level, r.Text = oneoff.Skipped, level.Skip, "Не дошло"
		}
		out = append(out, r)
	}
	return out
}

func dated(what string, at time.Time) string {
	if at.IsZero() {
		return what
	}
	return strings.TrimPrefix(what+" "+webDate(at), " ")
}

// Differs: разовая проверка новее того, что знает мониторинг, и говорит другое. Пусто - расхождения нет.
func Differs(host string, l *oneoff.Look) string {
	s := stateOf(host)
	return s.differs(l)
}

func (s *siteState) differs(l *oneoff.Look) string {
	if l == nil || s.open == nil || !l.Ended.After(s.open.at) || !l.Verdict.Sure {
		return ""
	}
	if (l.Verdict.Level == level.Bad) == (s.open.level == level.Bad) {
		return ""
	}
	_, was := s.headline()
	return "Мониторинг говорит о другом: " + was + ", " + webDate(s.open.at) + ". Это ответ старше разовой проверки, обнови его"
}
