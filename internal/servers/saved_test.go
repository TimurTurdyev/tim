package servers

import (
	"testing"
	"time"
)

// Опоздавший ответ не затирает снятое позже.
func TestSaveKeepsNewer(t *testing.T) {
	t.Setenv("TIM_STATE_DIR", t.TempDir())
	t.Setenv("PATH", t.TempDir())
	now := time.Now()
	save(serverState{Target: "alpha", Remembered: "новый", asked: now})
	save(serverState{Target: "alpha", Remembered: "старый", asked: now.Add(-time.Second)})
	save(serverState{Target: "alpha", Remembered: "отказ", Err: "x", asked: now.Add(time.Second)})
	if s, at, _ := saved("alpha"); s.Remembered != "новый" || !at.Equal(now) {
		t.Errorf("осталось %q от %v", s.Remembered, at)
	}
}
