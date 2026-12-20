package oneoff

import (
	"slices"
	"time"

	"github.com/TimurTurdyev/tim/internal/reach"
)

// Что меряем по порядку. Адрес - дольше из двух вопросов, A и AAAA: они идут рядом.
const (
	timeDNS   = "dns"
	timeTCP   = "tcp"
	timeTLS   = "tls"
	timeFirst = "first"
)

// Timing: сколько ждали один ответ. Без State Found числа нет.
type Timing struct {
	ID    string `json:"id"`
	Name  string `json:"name"`
	State string `json:"state"`
	Ms    int64  `json:"ms,omitempty"`
}

func blankSpeed() []Timing {
	return []Timing{{ID: timeDNS, Name: "Адрес из DNS", State: Asking}, {ID: timeTCP, Name: "Соединение", State: Asking},
		{ID: timeTLS, Name: "Защита TLS", State: Asking}, {ID: timeFirst, Name: "Первый байт", State: Asking}}
}

func (l *Look) timing(id string) *Timing {
	return &l.Speed[slices.IndexFunc(l.Speed, func(t Timing) bool { return t.ID == id })]
}

func (t *Timing) set(took time.Duration) {
	t.State, t.Ms = Found, max(took.Milliseconds(), 1)
}

// asked: вопрос DNS кончился. В замер идут только адреса.
func (l *Look) asked(kind, state string, took time.Duration) {
	t := l.timing(timeDNS)
	switch {
	case kind != "A" && kind != "AAAA" || t.State == Unknown:
	case state == Unknown:
		t.State, t.Ms = Unknown, 0
	default:
		t.set(max(took, time.Duration(t.Ms)*time.Millisecond))
	}
}

func (l *Look) timed(w *reach.Result) {
	for id, step := range map[string]string{timeTCP: reach.TCP, timeTLS: reach.TLS} {
		if s := w.Step(step); s.State == reach.Done {
			l.timing(id).set(time.Duration(s.Ms) * time.Millisecond)
		}
	}
	if w.Status > 0 {
		l.timing(timeFirst).set(w.First)
	}
}
