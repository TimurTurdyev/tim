package oneoff

import (
	"context"
	"fmt"
	"slices"
	"testing"
	"time"

	"github.com/TimurTurdyev/tim/internal/webnet"
	"github.com/TimurTurdyev/tim/internal/webnet/fakenet"
)

// Имя помнит свой первый итог, пока идут другие, а остановленное, забытое и вытесненное поздним ответом не оживает.
func TestShelf(t *testing.T) {
	sites := map[string]fakenet.Site{"slow.invalid": {Addrs: []string{"192.0.2.1"}}, "b.invalid": {Addrs: []string{"192.0.2.2"}}}
	for i := range shelfSize + 1 {
		sites[fmt.Sprintf("n%d.invalid", i)] = fakenet.Site{}
	}
	free := make(chan struct{})
	n, err := fakenet.New(func() map[string]fakenet.Site { return sites }, func(_ context.Context, host, _ string) error {
		if host == "slow.invalid" {
			<-free // отмену не замечает, как соединение, которое уже отвечает
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	webnet.Use(n)
	t.Cleanup(func() { webnet.Use(webnet.Net{}) })
	s := &Shelf{}
	finish := func(host string) *Saved {
		t.Helper()
		s.Start(host, Ask{})
		for range 500 {
			if v := s.Get(host); v != nil && !v.Busy {
				return v
			}
			time.Sleep(10 * time.Millisecond)
		}
		t.Fatal("не дождались " + host)
		return nil
	}
	s.Start("slow.invalid", Ask{})
	if v := finish("b.invalid"); v.Diff != nil || v.Done == nil {
		t.Fatalf("%+v", v)
	}
	if v := s.Get("slow.invalid"); !v.Halted || v.Live != nil {
		t.Fatalf("прежняя проверка не остановлена: %+v", v)
	}
	first := s.Get("b.invalid").Done.Ended
	s.Forget("slow.invalid")
	close(free)
	time.Sleep(100 * time.Millisecond)
	if s.Get("slow.invalid") != nil {
		t.Fatal("забытое имя вернулось")
	}
	finish("n0.invalid")
	if v := finish("b.invalid"); v.Diff == nil || !v.Diff.Since.Equal(first) {
		t.Fatalf("A -> B -> A: база потеряна, %+v", v.Diff)
	}
	s.Rebase("b.invalid", s.Get("b.invalid").Done.Ended.Add(-time.Second))
	if s.Get("b.invalid").Diff == nil {
		t.Error("образцом стал итог, которого на экране не было")
	}
	s.Rebase("b.invalid", s.Get("b.invalid").Done.Ended)
	if v := finish("b.invalid"); v.Diff.Since.Equal(first) {
		t.Fatal("база не заменилась")
	}
	for i := range shelfSize {
		finish(fmt.Sprintf("n%d.invalid", i+1))
	}
	if len(s.Recent()) != shelfSize || s.Get("b.invalid") != nil {
		t.Fatalf("память не ограничена: %d", len(s.Recent()))
	}
	s.Start("b.invalid", Ask{})
	s.Clear()
	time.Sleep(200 * time.Millisecond)
	if len(s.Recent()) != 0 {
		t.Fatal("после очистки ответ вернулся")
	}
	s.Star("a.invalid")
	s.Star("gone.invalid")
	if got := s.Stars([]string{"a.invalid"}); !slices.Equal(got, []string{"a.invalid"}) || len(s.Stars([]string{"a.invalid", "gone.invalid"})) != 1 {
		t.Fatal(got)
	}
}
