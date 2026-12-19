package sites

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/TimurTurdyev/tim/internal/cache"
	"github.com/TimurTurdyev/tim/internal/history"
	"github.com/TimurTurdyev/tim/internal/paths"
	"github.com/TimurTurdyev/tim/internal/watch"
	"github.com/TimurTurdyev/tim/internal/webnet"
	"github.com/TimurTurdyev/tim/internal/webnet/fakenet"
)

// followNet: сайт, который отвечает status и по желанию молчит. asked - сколько раз до него дошли.
type followNet struct {
	mu     sync.Mutex
	status int
	mute   bool
	gate   chan struct{} // пока открыт, ответ в пути
	asked  int
}

func (n *followNet) set(status int, mute bool) {
	n.mu.Lock()
	defer n.mu.Unlock()
	n.status, n.mute = status, mute
}

// hold придерживает ответы, пока не позовут то, что вернулось.
func (n *followNet) hold(yes bool) func() {
	if !yes {
		return func() {}
	}
	n.mu.Lock()
	defer n.mu.Unlock()
	n.gate = make(chan struct{})
	return sync.OnceFunc(func() { close(n.gate) })
}

func (n *followNet) calls() int {
	n.mu.Lock()
	defer n.mu.Unlock()
	return n.asked
}

func followed503(t *testing.T) (*session, *followNet) {
	t.Helper()
	l, _ := oneShop(t)
	t.Setenv("PATH", t.TempDir())
	n := &followNet{status: 200}
	fake, err := fakenet.New(func() map[string]fakenet.Site {
		n.mu.Lock()
		defer n.mu.Unlock()
		return map[string]fakenet.Site{shop: {Addrs: []string{"192.0.2.17"}, Status: n.status, Days: 90}}
	}, func(ctx context.Context, _, stage string) error {
		if stage != "tcp" {
			return nil
		}
		n.mu.Lock()
		n.asked++
		mute, gate := n.mute, n.gate
		n.mu.Unlock()
		if gate != nil {
			<-gate
		}
		if mute {
			<-ctx.Done()
		}
		return ctx.Err()
	})
	if err != nil {
		t.Fatal(err)
	}
	webnet.Use(fake)
	s := newSession(shop, l)
	s.every = 5 * time.Millisecond
	t.Cleanup(func() { s.halt("") })
	return s, n
}

func until(t *testing.T, what string, ok func() bool) {
	t.Helper()
	for end := time.Now().Add(5 * time.Second); !ok(); time.Sleep(time.Millisecond) {
		if time.Now().After(end) {
			t.Fatal("не дождались: " + what)
		}
	}
}

func events(t *testing.T) []history.Event {
	t.Helper()
	list, err := history.List(shop)
	if err != nil {
		t.Fatal(err)
	}
	return list
}

// Переходы пишутся от имени терминала, лента держит последние ответы, а общая проверка не появляется.
func TestSessionTurns(t *testing.T) {
	s, n := followed503(t)
	s.start()
	until(t, "ответ", func() bool { return s.see().last.State == watch.Up })
	n.set(503, false)
	until(t, "сбой длиннее ленты", func() bool { return s.see().last.State == watch.Down && s.see().fails > tapeMax+5 })
	n.set(404, false)
	until(t, "подъем", func() bool { return s.see().last.State == watch.Up })
	s.halt("")
	got, list := s.see(), events(t)
	if !strings.Contains(strings.Join(got.lines(80), "\n"), "восстановился") {
		t.Error("подъем не подписан, когда строка сбоя ушла из ленты")
	}
	if len(got.tape) != tapeMax || !got.recovered() || got.lay <= 0 || len(list) != 3 {
		t.Fatalf("лента %d, сбой %v, журнал %d", len(got.tape), got.lay, len(list))
	}
	for _, e := range list {
		if e.From != history.CLI || e.Kind != history.Watch {
			t.Errorf("%+v", e)
		}
	}
	if _, at, _ := Last(shop); !at.IsZero() {
		t.Error("наблюдение подменило общую проверку")
	}
}

// Остановка обрывает повисший запрос, никого не ждет, и новый сеанс не получает ответов прежнего.
func TestSessionHalt(t *testing.T) {
	s, n := followed503(t)
	n.set(200, true)
	s.start()
	s.start()
	until(t, "запрос", func() bool { return n.calls() == 1 })
	began := time.Now()
	s.halt("")
	if took := time.Since(began); took > time.Second || s.live.of(shop) != nil {
		t.Errorf("остановка %v, сайт занят: %v", took, s.live.of(shop) != nil)
	}
	time.Sleep(50 * time.Millisecond)
	if got := s.see(); n.calls() != 1 || got.on || got.last.Count != 0 || len(events(t)) != 0 {
		t.Errorf("после остановки: запросов %d, %+v", n.calls(), got)
	}
	n.set(200, false)
	s.start()
	until(t, "новый сеанс", func() bool { return s.see().last.Count > 0 })
	s.halt("")
	s.start()
	s.halt("")
	calls := n.calls()
	time.Sleep(50 * time.Millisecond)
	if got := s.see(); n.calls() != calls || got.last.Count != 0 {
		t.Errorf("остановка до старта: запросов %d вместо %d, %+v", n.calls(), calls, got)
	}
}

// Переход ждет чужого замка: страница живет, а остановленный сеанс потом ничего не дописывает.
func TestSessionHeldLog(t *testing.T) {
	s, n := followed503(t)
	unlock, err := cache.Hold(paths.State("history"))
	if err != nil {
		t.Fatal(err)
	}
	s.start()
	until(t, "ожидание записи", func() bool { return s.see().saving })
	began := time.Now()
	s.halt("")
	if took := time.Since(began); took > 100*time.Millisecond {
		t.Errorf("остановка ждала замка %v", took)
	}
	unlock()
	time.Sleep(100 * time.Millisecond)
	if n.calls() != 1 || len(events(t)) != 0 || s.see().last.Count != 0 {
		t.Errorf("запросов %d, журнал %d", n.calls(), len(events(t)))
	}
}

// Список поправили руками, пока шел запрос или пока готовый ответ ждал замка: ни показа, ни записи.
func TestSessionGoneWithAnswer(t *testing.T) {
	for _, held := range []bool{false, true} {
		s, n := followed503(t)
		unlock := func() {}
		if held {
			var err error
			if unlock, err = cache.Hold(paths.State("history")); err != nil {
				t.Fatal(err)
			}
		}
		letGo := n.hold(!held)
		s.start()
		until(t, "ответ в пути", func() bool { return n.calls() == 1 && (!held || s.see().saving) })
		if err := os.WriteFile(os.Getenv("TIM_CONFIG"), []byte("sites = []\n"), 0o600); err != nil {
			t.Fatal(err)
		}
		letGo()
		unlock()
		until(t, "остановка", func() bool { return !s.see().on })
		time.Sleep(30 * time.Millisecond)
		if got := s.see(); !strings.Contains(got.why, "убрали") || got.last.Count != 0 || n.calls() != 1 || len(events(t)) != 0 {
			t.Errorf("под замком %v: %q, ответов %d, запросов %d, журнал %d", held, got.why, got.last.Count, n.calls(), len(events(t)))
		}
	}
}

// Пока сайт проверяет кто-то другой, наблюдение ждет, а убранный сайт больше не спрашивает, даже если его вернули.
func TestSessionTurnAndGone(t *testing.T) {
	s, n := followed503(t)
	other := &running{kind: history.Check, since: time.Now()}
	s.live.begin(shop, other)
	s.start()
	until(t, "очередь", func() bool { return s.see().waiting })
	if n.calls() != 0 {
		t.Error("запрос рядом с чужой проверкой")
	}
	s.live.end(shop, other)
	until(t, "ответ", func() bool { return s.see().last.Count > 0 })
	if err := Forget(shop); err != nil {
		t.Fatal(err)
	}
	until(t, "остановка", func() bool { return !s.see().on })
	calls, was := n.calls(), len(events(t))
	time.Sleep(50 * time.Millisecond)
	if got := s.see(); !strings.Contains(got.why, "убрали") || n.calls() != calls || len(events(t)) != was {
		t.Errorf("%q, запросов %d", got.why, n.calls())
	}
}

// Сайт убрали, пока наблюдение ждало очереди: слот освободился, но запроса уже нет. Вернули - то же самое.
func TestSessionGoneInQueue(t *testing.T) {
	for _, back := range []bool{true, false} {
		s, n := followed503(t)
		other := &running{kind: history.Check, since: time.Now()}
		s.live.begin(shop, other)
		s.start()
		until(t, "очередь", func() bool { return s.see().waiting })
		if !back {
			if err := os.WriteFile(os.Getenv("TIM_CONFIG"), []byte("sites = []\n"), 0o600); err != nil {
				t.Fatal(err)
			}
		}
		if err := Forget(shop); err != nil {
			t.Fatal(err)
		}
		until(t, "остановка", func() bool { return !s.see().on })
		if n.calls() != 0 || s.live.of(shop) != nil || len(events(t)) != 0 {
			t.Errorf("вернули %v: запросов %d", back, n.calls())
		}
	}
}

// Переход, который не записался, виден, а наблюдение идет дальше.
func TestSessionLost(t *testing.T) {
	s, _ := followed503(t)
	if err := os.WriteFile(filepath.Join(os.Getenv("TIM_STATE_DIR"), "history"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	s.start()
	until(t, "второй ответ", func() bool { return s.see().last.Count > 1 })
	if got := s.see(); !strings.Contains(got.lost, "не записан в историю") {
		t.Errorf("%q", got.lost)
	}
}
