package sites

import (
	"context"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/TimurTurdyev/tim/internal/history"
	"github.com/TimurTurdyev/tim/internal/watch"
	"github.com/TimurTurdyev/tim/internal/webnet"
	"github.com/TimurTurdyev/tim/internal/webnet/fakenet"
	"github.com/TimurTurdyev/tim/report"
)

// Ошибка видна сразу, падение - со второй подряд, в журнале только смены, убранный сайт в нем не появляется.
func TestFollow(t *testing.T) {
	t.Setenv("TIM_STATE_DIR", t.TempDir())
	t.Setenv("PATH", t.TempDir()) // уведомлять нечем
	var mu sync.Mutex
	status := 200
	n, err := fakenet.New(func() map[string]fakenet.Site {
		mu.Lock()
		defer mu.Unlock()
		return map[string]fakenet.Site{"shop.invalid": {Addrs: []string{"192.0.2.17"}, Status: status}}
	}, nil)
	if err != nil {
		t.Fatal(err)
	}
	webnet.Use(n)
	defer webnet.Use(webnet.Net{})
	answers := []int{200, 503, 404, 503, 503, 503, 200}
	want := []struct {
		level report.Level
		state watch.State
	}{{report.OK, watch.Up}, {report.Bad, watch.Up}, {report.Warn, watch.Up}, {report.Bad, watch.Up}, {report.Bad, watch.Down}, {report.Bad, watch.Down}, {report.OK, watch.Up}}
	listed := time.Now()
	ctx, stop := context.WithCancel(context.Background())
	i := 0
	Follow(ctx, "shop.invalid", time.Millisecond, listed, func(f Followed) {
		if f.Err != nil || f.Level != want[i].level || f.State != want[i].state || !strings.HasPrefix(f.Text, []string{"200", "503", "404", "503", "503", "503", "200"}[i]) {
			t.Errorf("%d: %+v", i, f)
		}
		if i++; i == len(answers) {
			stop()
			return
		}
		mu.Lock()
		status = answers[i]
		mu.Unlock()
	})
	list, err := history.List("shop.invalid")
	if err != nil || len(list) != 3 || !strings.HasPrefix(list[0].Items[0].Text, "работает, 200, лежал") || list[1].Items[0].Text != "лежит, 503" {
		t.Fatalf("%v %+v", err, list)
	}
	if err := Forget("shop.invalid"); err != nil {
		t.Fatal(err)
	}
	ctx, stop = context.WithCancel(context.Background())
	Follow(ctx, "shop.invalid", time.Millisecond, listed, func(Followed) { stop() })
	if after, _ := history.List("shop.invalid"); len(after) != 3 {
		t.Errorf("убранный сайт попал в журнал: %d", len(after))
	}
}
