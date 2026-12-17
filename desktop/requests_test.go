package main

import (
	"context"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"
	"time"

	"github.com/TimurTurdyev/tim/internal/httpreq"
)

func TestRequestsLate(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("HOME", dir)
	t.Setenv("XDG_STATE_HOME", filepath.Join(dir, "state"))
	t.Setenv("TIM_CONFIG", filepath.Join(dir, "config.toml"))
	hits := make(chan struct{}, 9)
	srv := httptest.NewServer(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		hits <- struct{}{}
		if r.URL.Path == "/slow" {
			<-r.Context().Done()
		}
	}))
	defer srv.Close()
	ask := func(path string, seq int64) draft {
		return draft{Template: httpreq.Template{Method: "GET", URL: srv.URL + path, Auth: httpreq.Auth{Kind: "bearer", Value: "x"}}, Bound: srv.URL, Seconds: 9, Seq: seq}
	}
	empty := func(d *desktopRequests, when string) {
		t.Helper()
		if d.ticket != nil || d.flying != nil || d.last != nil || d.pinned != nil || d.busy() {
			t.Errorf("%s: осталось %+v", when, d)
		}
	}

	d := &desktopRequests{}
	d.clearTo(5)
	if p := d.prepare(ask("/", 4)); !p.Gone {
		t.Error("подготовка до очистки принята")
	}
	d.note(order{Seq: 3, Dirty: true})
	empty(d, "опоздавшие после очистки")

	old := d.prepare(ask("/", 6))
	if fresh := d.prepare(ask("/", 8)); old.Ticket == "" || fresh.Ticket == "" || !d.prepare(ask("/", 7)).Gone {
		t.Error("побеждает не последняя подготовка")
	}
	if r := d.send(context.Background(), old.Ticket); r.Error == "" {
		t.Error("замененный запрос отправлен")
	}
	d.stop(9)
	empty(d, "остановка до отправки")
	if len(hits) != 0 {
		t.Fatal("отмененное ушло на сервер")
	}

	p := d.prepare(ask("/", 10))
	d.stop(9)
	d.clearTo(9)
	if r := d.send(context.Background(), p.Ticket); r.Answer == nil || d.last == nil {
		t.Fatalf("старая остановка тронула новый запрос: %+v", r)
	}
	<-hits
	if d.send(context.Background(), p.Ticket).Error == "" || len(hits) != 0 {
		t.Error("один номер отправлен дважды")
	}

	slow := make(chan arrived, 1)
	p = d.prepare(ask("/slow", 11))
	go func() { slow <- d.send(context.Background(), p.Ticket) }()
	<-hits
	d.note(order{Seq: 12, Dirty: true})
	d.clear()
	empty(d, "закрытие окна во время запроса")
	select {
	case r := <-slow:
		if !r.Gone {
			t.Errorf("поздний ответ вернулся: %+v", r)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("закрытие не остановило запрос")
	}
	empty(d, "после позднего ответа")

	// Очистка наперегонки с подготовкой: чем бы ни кончилось, снимка с секретом не остается.
	for i := range int64(200) {
		seq, ready := 100+2*i, make(chan struct{})
		go func() { d.prepare(ask("/", seq)); close(ready) }()
		d.clearTo(seq + 1)
		<-ready
		empty(d, "гонка подготовки и очистки")
	}
}
