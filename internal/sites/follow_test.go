package sites

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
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

// Защита отвечает и за упавший сайт: ее страница не поднимает его и не роняет.
func TestFollowBehindGuard(t *testing.T) {
	t.Setenv("TIM_STATE_DIR", t.TempDir())
	t.Setenv("PATH", t.TempDir())
	gate := fakenet.Site{Status: 503, Body: `<script src="/__qrator/qauth.js"></script>`}
	answers := []fakenet.Site{gate, gate, gate, {Status: 502}, {Status: 502}, gate, {Status: 200}}
	want := []watch.State{watch.Unknown, watch.Unknown, watch.Unknown, watch.Unknown, watch.Down, watch.Down, watch.Up}
	var i atomic.Int32
	n, err := fakenet.New(func() map[string]fakenet.Site {
		site := answers[min(int(i.Load()), len(answers)-1)]
		site.Addrs = []string{"192.0.2.17"}
		return map[string]fakenet.Site{"shop.invalid": site}
	}, nil)
	if err != nil {
		t.Fatal(err)
	}
	webnet.Use(n)
	defer webnet.Use(webnet.Net{})
	ctx, stop := context.WithCancel(context.Background())
	Follow(ctx, "shop.invalid", time.Millisecond, time.Now(), func(f Followed) {
		at := int(i.Load())
		if f.State != want[at] || (f.Level == report.Info) != (answers[at].Body != "") {
			t.Errorf("%d: %+v", at, f)
		}
		if i.Add(1); at+1 == len(answers) {
			stop()
		}
	})
	if list, err := history.List("shop.invalid"); err != nil || len(list) != 2 {
		t.Errorf("%v %+v", err, list)
	}
}

// Кусок чужого адреса из ошибки не попадает ни в журнал, ни в уведомление.
func TestFollowKeepsSecrets(t *testing.T) {
	t.Setenv("TIM_STATE_DIR", t.TempDir())
	bin := t.TempDir()
	for _, name := range []string{"osascript", "notify-send"} {
		_ = os.WriteFile(filepath.Join(bin, name), []byte("#!/bin/sh\necho \"$@\" > \"$(dirname \"$0\")/told\"\n"), 0o755)
	}
	t.Setenv("PATH", bin+":/usr/bin:/bin")
	t.Setenv("DISPLAY", ":0")
	for host, site := range map[string]fakenet.Site{
		"location.invalid": {Status: 302, Location: "https://a b/%zz?token=secret"},
		"port.invalid":     {Status: 302, Location: "https://shop.invalid:secret/"},
		"scheme.invalid":   {Status: 302, Location: "secret://token"},
		"loop.invalid":     {Status: 302, Location: "https://loop.invalid/?token=secret"},
		"cut.invalid":      {HTTP: fakenet.Cut},
	} {
		site.Addrs = []string{"192.0.2.17"}
		n, err := fakenet.New(func() map[string]fakenet.Site { return map[string]fakenet.Site{host: site} }, nil)
		if err != nil {
			t.Fatal(err)
		}
		webnet.Use(n)
		ctx, stop := context.WithCancel(context.Background())
		Follow(ctx, host, time.Millisecond, time.Now(), func(f Followed) {
			if f.State == watch.Down {
				stop()
			}
		})
		list, err := history.List(host)
		saved, _ := json.Marshal(list)
		var told []byte
		for range 200 {
			if told, _ = os.ReadFile(filepath.Join(bin, "told")); strings.Contains(string(told), host) {
				break
			}
			time.Sleep(10 * time.Millisecond)
		}
		if err != nil || len(list) != 1 || !strings.Contains(string(told), host) || strings.Contains(string(saved)+string(told), "secret") || strings.Contains(string(saved)+string(told), "token") {
			t.Errorf("%s: %v\n%s\n%s", host, err, saved, told)
		}
	}
	webnet.Use(webnet.Net{})
}
