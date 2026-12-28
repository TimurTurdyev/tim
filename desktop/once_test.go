package main

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/TimurTurdyev/tim/internal/oneoff"
	"github.com/TimurTurdyev/tim/internal/webnet"
	"github.com/TimurTurdyev/tim/internal/webnet/fakenet"
)

// Поздний ответ, обогнавшая команда и закрытое окно не возвращают прежний итог.
func TestLateOnce(t *testing.T) {
	free := make(chan struct{})
	n, err := fakenet.New(func() map[string]fakenet.Site {
		return map[string]fakenet.Site{"slow.invalid": {Addrs: []string{"192.0.2.1"}}, "fast.invalid": {Addrs: []string{"192.0.2.2"}}}
	}, func(ctx context.Context, host, _ string) error {
		if host == "slow.invalid" {
			select {
			case <-free:
			case <-ctx.Done():
			}
		}
		return nil // отмену не замечает, как соединение, которое уже отвечает
	})
	if err != nil {
		t.Fatal(err)
	}
	webnet.Use(n)
	t.Cleanup(func() { webnet.Use(webnet.Net{}) })
	o := newLiveOnce()
	until := func(ready func(*oneoff.Saved) bool) *oneoff.Saved {
		t.Helper()
		for range 200 {
			if _, v := o.see(); v != nil && ready(v) {
				return v
			}
			time.Sleep(20 * time.Millisecond)
		}
		t.Fatal("не дождались")
		return nil
	}
	o.start(pulseGate{0, 1}, "slow.invalid", oneoff.Ask{})
	o.start(pulseGate{0, 2}, "fast.invalid", oneoff.Ask{})
	until(func(v *oneoff.Saved) bool { return !v.Busy })
	close(free)
	time.Sleep(100 * time.Millisecond)
	_, v := o.see()
	if v.Host != "fast.invalid" || v.Done.Host != "fast.invalid" || v.Diff != nil {
		t.Fatalf("%+v", v)
	}
	o.end(pulseGate{0, 5})
	o.start(pulseGate{0, 4}, "fast.invalid", oneoff.Ask{})
	if _, v = o.see(); v.Busy {
		t.Fatal("опоздавший запуск выполнен")
	}
	o.start(pulseGate{0, 6}, "fast.invalid", oneoff.Ask{})
	if v = until(func(v *oneoff.Saved) bool { return !v.Busy }); v.Diff == nil || !strings.Contains(v.Letter, "По сравнению") {
		t.Fatalf("%+v", v)
	}
	o.start(pulseGate{0, 7}, "slow.invalid", oneoff.Ask{})
	if _, v = o.see(); v.Done != nil || v.Letter != "" {
		t.Fatal("у нового имени прежний итог")
	}
	o.clear()
	o.start(pulseGate{0, 8}, "fast.invalid", oneoff.Ask{})
	if _, v = o.see(); v != nil {
		t.Fatalf("после закрытия окна: %+v", v)
	}
}
