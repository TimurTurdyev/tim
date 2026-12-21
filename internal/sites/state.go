package sites

import (
	"cmp"
	"slices"
	"strings"
	"time"

	"github.com/TimurTurdyev/tim/internal/health"
	"github.com/TimurTurdyev/tim/internal/history"
	"github.com/TimurTurdyev/tim/internal/level"
	"github.com/TimurTurdyev/tim/internal/reach"
	"github.com/TimurTurdyev/tim/internal/ui"
)

// Где сайту стоять в списке: сначала беды, в конце те, о ком известно не все.
const (
	siteBad = iota
	siteWarn
	siteOK
	siteUnknown
)

const (
	siteName = "сайт"
	regName  = "домен"
)

// opened: открывается ли сайт с этой машины - по самому новому ответу. brief - причина в паре слов, asked - когда
// спросили: по нему и видно, чей ответ новее.
type opened struct {
	level       level.Level
	text, brief string
	why, fix    string
	at, asked   time.Time
	kind        string // history.Check, Steps или Watch
	live        bool   // ответ наблюдения, а не запись о перемене
}

// siteState: все, что об одном сайте известно на этой машине. at - когда была общая проверка, пусто - не было.
type siteState struct {
	host  string
	row   health.Row
	at    time.Time
	last  *reach.Result
	good  map[string]reach.Step
	open  *opened
	group int
	run   *running // что идет сейчас
}

// stateOf собирает сохраненное: общую проверку, шаги и переходы наблюдения. В сеть не ходит.
func stateOf(host string) siteState {
	s := siteState{host: host}
	s.row, s.at, _ = Last(host)
	s.last, s.good = LastSteps(host)
	var watched *opened
	if list, err := history.List(host); err == nil {
		watched = ofWatch(list)
	}
	s.judge(watched)
	s.run = live.of(host)
	return s
}

// judge: доступность решает самый новый по времени вопроса ответ. Почта о ней не говорит, и ее беда - замечание.
func (s *siteState) judge(watched *opened) {
	for _, o := range []*opened{s.ofCheck(), watched, ofSteps(s.last)} {
		if o != nil && (s.open == nil || o.asked.After(s.open.asked)) {
			s.open = o
		}
	}
	s.group = siteOK
	if s.at.IsZero() || len(s.missed()) > 0 {
		s.group = siteUnknown
	}
	worst := level.Skip
	if s.open != nil {
		worst = s.open.level
	}
	for _, c := range s.row.Checks {
		switch c.Name {
		case siteName:
		case mailName:
			worst = max(worst, min(c.Level, level.Warn))
		default:
			worst = max(worst, c.Level)
		}
	}
	switch worst {
	case level.Bad:
		s.group = siteBad
	case level.Warn:
		s.group = siteWarn
	}
}

// missed: на что не ответили. Срок домена многие зоны не отдают вовсе, о нем не говорится.
func (s *siteState) missed() []string {
	var out []string
	for _, name := range []string{siteName, certName, mailName} {
		if c := s.row.Get(name); c.Level == level.Skip || name == mailName && c.Incomplete() {
			out = append(out, name)
		}
	}
	return out
}

func (s *siteState) ofCheck() *opened {
	c := s.row.Get(siteName)
	if s.at.IsZero() || c.Level == level.Skip {
		return nil
	}
	at := c.At
	if at.IsZero() {
		at = s.at
	}
	o := &opened{level: c.Level, text: c.Text, why: strings.TrimPrefix(c.Detail, c.Name+": "), fix: c.Fix, at: at, asked: at, kind: history.Check}
	if c.By != "" {
		o.text, o.brief = o.why, c.Text
	}
	return o
}

// ofSteps: проверка с прокси и остановленная о сайте ничего не сказали.
func ofSteps(r *reach.Result) *opened {
	if r == nil || r.Level == level.Skip {
		return nil
	}
	o := &opened{level: r.Level, text: r.Text, brief: r.Brief, fix: r.Fix, at: r.Ended, asked: r.Started, kind: history.Steps}
	if r.Stop == "" {
		o.text, o.brief = r.Brief, ""
	}
	return o
}

// ofWatch: в журнале от наблюдения только переходы, последний и есть его слово.
func ofWatch(list []history.Event) *opened {
	i := slices.IndexFunc(list, func(e history.Event) bool { return e.Kind == history.Watch && len(e.Items) > 0 })
	if i < 0 {
		return nil
	}
	e := list[i]
	return &opened{level: e.Items[0].Level, text: e.Items[0].Text, brief: turnBrief(e.Items[0].Text), at: e.At, asked: e.Asked, kind: history.Watch}
}

// turnBrief: переход для узкого столбца. Это не последний ответ: после него сайт мог ответить иначе, а в журнал такое
// не пишется.
func turnBrief(text string) string {
	_, rest, _ := strings.Cut(text, ", ")
	if len(rest) >= 3 && strings.Trim(rest[:3], "0123456789") == "" {
		return "смена: " + rest[:3]
	}
	return "смена: сбой"
}

// headline: первая фраза карточки - только о том, открывается ли сайт.
func (s *siteState) headline() (level.Level, string) {
	o := s.open
	switch {
	case o == nil:
		return level.Skip, "открывается ли, еще не проверяли"
	case o.kind == history.Watch && !o.live:
		return o.level, "последняя смена состояния: " + o.text
	case o.level == level.Bad:
		return o.level, "не открывается: " + o.text
	case o.level == level.Warn:
		return o.level, "отвечает с замечанием: " + o.text
	}
	return o.level, "отвечает: " + o.text
}

// seen: откуда и насколько свеж ответ.
func (s *siteState) seen() string {
	switch {
	case s.open == nil:
		return "не проверяли"
	case s.open.kind == history.Check:
		return ui.Ago(s.open.at)
	}
	return kindNames[s.open.kind] + ", " + ui.Ago(s.open.at)
}

// doing: что идет сейчас; пусто - ничего.
func (s *siteState) doing() string {
	switch {
	case s.run == nil:
		return ""
	case s.run.kind == history.Check:
		return "проверяю"
	case s.run.kind == history.Watch:
		return "слежу"
	}
	for _, id := range []string{reach.HTTP, reach.TLS, reach.TCP, reach.DNS} {
		if i := slices.IndexFunc(s.run.steps, func(p reach.Step) bool { return p.ID == id && p.State != reach.Waiting }); i >= 0 {
			return s.run.steps[i].Name + "..."
		}
	}
	return "начинаю"
}

// factAt: когда получен ответ именно этой проверки.
func (s *siteState) factAt(c health.Check) time.Time {
	if c.At.IsZero() {
		return s.at
	}
	return c.At
}

// causes: беды, кроме той, что уже в первой фразе, худшие первыми.
func (s *siteState) causes() []health.Check {
	var out []health.Check
	for _, c := range s.row.Checks {
		if c.Level >= level.Warn && c.Name != siteName {
			out = append(out, c)
		}
	}
	slices.SortStableFunc(out, func(a, b health.Check) int { return cmp.Compare(b.Level, a.Level) })
	return out
}
