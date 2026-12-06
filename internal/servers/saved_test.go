package servers

import (
	"testing"
	"time"

	"github.com/TimurTurdyev/tim/internal/cache"
	"github.com/TimurTurdyev/tim/internal/paths"
)

// Опоздавший ответ не затирает снятое позже.
func TestSaveKeepsNewer(t *testing.T) {
	t.Setenv("TIM_STATE_DIR", t.TempDir())
	t.Setenv("PATH", t.TempDir())
	now := time.Now()
	save(serverState{Target: "alpha", Login: "alpha", Remembered: "новый", asked: now})
	save(serverState{Target: "alpha", Login: "alpha", Remembered: "старый", asked: now.Add(-time.Second)})
	save(serverState{Target: "alpha", Login: "alpha", Remembered: "отказ", Err: "x", asked: now.Add(time.Second)})
	if s, at, _ := saved("alpha"); s.Remembered != "новый" || !at.Equal(now) {
		t.Errorf("осталось %q от %v", s.Remembered, at)
	}
}

// Между чтением и записью новый ответ не вклинится: опоздавший ждет замка и видит его.
func TestSaveWaitsForLock(t *testing.T) {
	t.Setenv("TIM_STATE_DIR", t.TempDir())
	t.Setenv("PATH", t.TempDir())
	now := time.Now()
	unlock := cache.Lock(paths.State("servers"))
	done := make(chan struct{})
	go func() {
		defer close(done)
		save(serverState{Target: "alpha", Login: "alpha", Remembered: "старый", asked: now.Add(-time.Second)})
	}()
	select {
	case <-done:
		t.Fatal("запись не ждет замка")
	case <-time.After(100 * time.Millisecond):
	}
	keep("servers", "alpha", serverState{Target: "alpha", Remembered: "новый"}, now)
	unlock()
	<-done
	if s, _, _ := saved("alpha"); s.Remembered != "новый" {
		t.Errorf("осталось %q", s.Remembered)
	}
}
