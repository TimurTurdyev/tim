package sites

import (
	"errors"
	"slices"
	"strconv"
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

	webChange = 8 // сколько последних перемен показывать
)

// Seen: последний ответ идущего наблюдения. В журнал попадают только перемены, поэтому его знает лишь тот, кто следит.
type Seen struct {
	Level level.Level
	Text  string
	At    time.Time
}

func stateSeen(host string, last *Seen) siteState {
	s := stateOf(host)
	if last != nil && (s.open == nil || last.At.After(s.open.asked)) {
		s.open = &opened{level: last.Level, text: last.Text, at: last.At, asked: last.At, kind: history.Watch, live: true}
	}
	return s
}

// KnownTabs: что мониторинг знает о своем сайте, по тем же разделам, что у разовой проверки. В сеть не ходит.
func KnownTabs(host string, last *Seen) []oneoff.Tab {
	s := stateSeen(host, last)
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
func Differs(host string, last *Seen, l *oneoff.Look) string {
	s := stateSeen(host, last)
	return s.differs(l)
}

func (s *siteState) differs(l *oneoff.Look) string {
	if l == nil || s.open == nil || !l.Ended.After(s.open.at) || !l.Verdict.Sure {
		return ""
	}
	if (l.Verdict.Level == level.Bad) == (s.open.level == level.Bad) && !s.open.other(l) {
		return ""
	}
	_, was := s.headline()
	return "Мониторинг говорит о другом: " + was + ", " + oneoff.When(s.open.at, l.Ended) + ". Данные мониторинга старше, обнови их"
}

// other: уровень тот же, но код ответа или причина другие. Чего не узнать в словах мониторинга, расхождением не считается.
func (o *opened) other(l *oneoff.Look) bool {
	was, now := cause(o.brief+"\n"+o.text+"\n"+o.why), cause(l.Verdict.Key)
	if n := l.Status(); n > 0 {
		now = strconv.Itoa(n)
		// Общая проверка идет по перенаправлениям до конца, разовая останавливается на первом ответе.
		if n/100 == 3 && o.kind != history.Steps {
			return false
		}
	}
	return was != "" && now != "" && was != now
}

// cause: код ответа или причина отказа одним словом, пусто - по словам не понять.
func cause(text string) string {
	for line := range strings.Lines(strings.ToLower(text)) {
		line = strings.TrimPrefix(strings.TrimSpace(line), "смена: ")
		if len(line) >= 3 && strings.Trim(line[:3], "0123456789") == "" && (len(line) == 3 || line[3] == ' ' || line[3] == ',') {
			return line[:3]
		}
	}
	for _, c := range []struct{ name, words string }{
		{"cert", "сертификат|x509|certificate|cert-"},
		{"dns", "нет в dns|не нашлось в dns|no such host|missing|noaddr|cname|inner"},
		{"refused", "порт закрыт|отказал в соединении|connection refused|refused"},
		{"late", "таймаут|не ответил"},
		{"cut", "оборван|закрыл соединение|cut"},
	} {
		if slices.ContainsFunc(strings.Split(c.words, "|"), func(w string) bool { return strings.Contains(strings.ToLower(text), w) }) {
			return c.name
		}
	}
	return ""
}

// SiteChange: перемена из журнала одного сайта.
type SiteChange struct {
	Host string    `json:"host"`
	Text string    `json:"text"`
	At   time.Time `json:"at"`
}

// LastChanges: последние перемены из журналов всех сайтов, новые первыми.
func LastChanges(hosts []string) ([]SiteChange, error) {
	var out []SiteChange
	var broken []error
	for _, h := range hosts {
		list, err := history.List(h)
		if err != nil {
			broken = append(broken, err)
		}
		for _, e := range list {
			for _, c := range e.Changes {
				out = append(out, SiteChange{h, c, e.Asked})
			}
		}
	}
	slices.SortStableFunc(out, func(a, b SiteChange) int { return b.At.Compare(a.At) })
	return out[:min(len(out), webChange)], errors.Join(broken...)
}
