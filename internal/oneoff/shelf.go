package oneoff

import (
	"context"
	"slices"
	"strconv"
	"sync"
	"time"

	"github.com/TimurTurdyev/tim/report"
)

// shelfSize: сколько имен помнится. Дальше уходит то, к которому дольше не возвращались.
const shelfSize = 20

// Shelf: разовые проверки этого сеанса и отмеченные сайты. На диск не попадает ничего. Идет всегда одна проверка: новая
// останавливает прежнюю.
type Shelf struct {
	// Tell зовется после каждой перемены, под замком: звать отсюда Shelf нельзя.
	Tell func()

	mu    sync.Mutex
	list  []*saved // последние сверху
	stars []string
	stop  context.CancelFunc
	run   int // чья проверка сейчас своя
	mark  int
}

// Saved: что известно об имени. Done - последний законченный итог, Live - то, что уже ответили в идущей.
type Saved struct {
	Host   string `json:"host"`
	Show   string `json:"show"`
	Busy   bool   `json:"busy"`
	Halted bool   `json:"halted,omitempty"` // последнюю проверку остановили
	Live   *Look  `json:"live,omitempty"`
	Done   *Look  `json:"done,omitempty"`
	Diff   *Diff  `json:"diff,omitempty"`
	Letter string `json:"letter,omitempty"`
	Page   string `json:"page,omitempty"` // отчет для клиента целиком, HTML
}

// Brief: строка списка недавних.
type Brief struct {
	Host    string       `json:"host"`
	Show    string       `json:"show"`
	Busy    bool         `json:"busy,omitempty"`
	Level   report.Level `json:"level"`
	Text    string       `json:"text,omitempty"`
	At      time.Time    `json:"at,omitzero"`
	Since   time.Time    `json:"since,omitzero"` // с какой проверкой сравнивается, если их было две
	Changes int          `json:"changes,omitempty"`
	Unsure  bool         `json:"unsure,omitempty"` // сравнить удалось не все
}

type saved struct {
	Saved
	base *Look // с чем сравнивать: первый итог или выбранный человеком
}

func (s *Shelf) find(host string) int {
	return slices.IndexFunc(s.list, func(o *saved) bool { return o.Host == host })
}

// changed зовется под замком.
func (s *Shelf) changed() {
	s.mark++
	if s.Tell != nil {
		s.Tell()
	}
}

// Start проверяет имя. Прежний итог того же имени остается, пока не готов новый.
func (s *Shelf) Start(host string, how Ask) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.halt()
	one := &saved{Saved: Saved{Host: host, Show: Show(host)}}
	if i := s.find(host); i >= 0 {
		one = s.list[i]
		s.list = slices.Delete(s.list, i, i+1)
	}
	s.list = slices.Insert(s.list, 0, one)
	s.list = slices.Delete(s.list, min(len(s.list), shelfSize), len(s.list))
	one.Busy, one.Halted = true, false
	ctx, stop := context.WithCancel(context.Background())
	s.stop = stop
	mine := s.run
	go func() {
		defer stop()
		look, whole := Run(ctx, host, how, func(l Look) {
			s.mu.Lock()
			defer s.mu.Unlock()
			if s.run == mine {
				one.Live = &l
				s.changed()
			}
		})
		s.mu.Lock()
		defer s.mu.Unlock()
		if s.run == mine && whole {
			one.finish(look)
			s.changed()
		}
	}()
	s.changed()
}

func (o *saved) finish(look Look) {
	o.Busy, o.Live, o.Done, o.Diff = false, nil, &look, nil
	if o.base == nil {
		o.base = &look
	} else {
		o.Diff = Compare(*o.base, look)
	}
	o.tell()
}

func (o *saved) tell() { o.Letter, o.Page = Letter(*o.Done, o.Diff), Report(*o.Done, o.Diff) }

// halt зовется под замком. После него поздние ответы прежней проверки уже ничьи.
func (s *Shelf) halt() {
	if s.stop != nil {
		s.stop()
	}
	s.run++
	for _, o := range s.list {
		if o.Busy {
			o.Busy, o.Live, o.Halted = false, nil, true
		}
	}
}

// Stop останавливает идущую проверку. Имя пусто - какую угодно.
func (s *Shelf) Stop(host string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if slices.ContainsFunc(s.list, func(o *saved) bool { return o.Busy && (host == "" || o.Host == host) }) {
		s.halt()
		s.changed()
	}
}

// Rebase: дальше сравнивать с итогом, который кончился в seen. Если пришел уже другой, человек его еще не видел.
func (s *Shelf) Rebase(host string, seen time.Time) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if i := s.find(host); i >= 0 && s.list[i].Done != nil && !s.list[i].Busy && s.list[i].Done.Ended.Equal(seen) {
		o := s.list[i]
		o.base, o.Diff = o.Done, nil
		o.tell()
		s.changed()
	}
}

// Forget убирает имя вместе с идущей проверкой.
func (s *Shelf) Forget(host string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if i := s.find(host); i >= 0 {
		if s.list[i].Busy {
			s.halt()
		}
		s.list = slices.Delete(s.list, i, i+1)
		s.changed()
	}
}

// Clear забывает проверки, отмеченные сайты остаются.
func (s *Shelf) Clear() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.halt()
	s.list = nil
	s.changed()
}

// Reset: сеанс кончился.
func (s *Shelf) Reset() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.halt()
	s.list, s.stars = nil, nil
	s.changed()
}

// Get: nil, если имени здесь нет.
func (s *Shelf) Get(host string) *Saved {
	s.mu.Lock()
	defer s.mu.Unlock()
	i := s.find(host)
	if i < 0 {
		return nil
	}
	out := s.list[i].Saved
	return &out
}

// Recent: законченные и идущая, последние сверху.
func (s *Shelf) Recent() []Brief {
	s.mu.Lock()
	defer s.mu.Unlock()
	var out []Brief
	for _, o := range s.list {
		b := Brief{Host: o.Host, Show: o.Show, Busy: o.Busy, Level: report.Skip}
		if o.Done == nil && !o.Busy {
			continue
		}
		if l := o.Done; l != nil {
			b.Level, b.Text, b.At = l.Verdict.Level, l.Verdict.Text, l.Ended
		}
		if o.Diff != nil {
			b.Since, b.Changes, b.Unsure = o.Diff.Since, len(o.Diff.Changes), len(o.Diff.Unsure) > 0
		}
		out = append(out, b)
	}
	return out
}

// Star отмечает сайт или снимает отметку.
func (s *Shelf) Star(host string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if i := slices.Index(s.stars, host); i >= 0 {
		s.stars = slices.Delete(s.stars, i, i+1)
	} else {
		s.stars = append(s.stars, host)
	}
	s.changed()
}

// Stars: отмеченные из have. Те, кого в списке больше нет, забываются.
func (s *Shelf) Stars(have []string) []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.stars = slices.DeleteFunc(s.stars, func(h string) bool { return !slices.Contains(have, h) })
	return slices.Clone(s.stars)
}

// Mark меняется вместе с содержимым: по нему экран видит, что пора перечитать.
func (s *Shelf) Mark() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return strconv.Itoa(s.mark)
}
