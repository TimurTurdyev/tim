// Package watch: состояние "работает или лежит" по последовательным опросам, без дребезга.
package watch

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"time"

	"github.com/TimurTurdyev/tim/internal/guard"
	"github.com/TimurTurdyev/tim/internal/webnet"
)

// DownAfter: сколько неудач подряд считать падением. Одна - это ещё сеть моргнула.
const DownAfter = 2

// State: что известно о сайте сейчас.
type State int

const (
	Unknown State = iota
	Up
	Down
)

// Tracker копит опросы и сообщает только о смене состояния.
type Tracker struct {
	State State
	Since time.Time
	fails int
}

// Event: смена состояния. Was - сколько длилось прежнее.
type Event struct {
	From, To State
	Was      time.Duration
	At       time.Time
}

// Observe учитывает опрос и возвращает событие, если состояние сменилось.
func (t *Tracker) Observe(ok bool, at time.Time) (Event, bool) {
	next := t.State
	if ok {
		t.fails = 0
		next = Up
	} else {
		t.fails++
		if t.fails >= DownAfter {
			next = Down
		}
	}
	if next == t.State {
		return Event{}, false
	}
	ev := Event{From: t.State, To: next, At: at}
	if !t.Since.IsZero() {
		ev.Was = at.Sub(t.Since)
	}
	t.State, t.Since = next, at
	return ev, true
}

// Answer: чем кончился один опрос. Final - адрес, который ответил после переходов.
type Answer struct {
	Status int
	Final  *url.URL
	Took   time.Duration
	Guard  *guard.Seen // вместо сайта ответила его защита от роботов
}

// OK: ответил кодом ниже 500.
func (a Answer) OK() bool { return a.Status < 500 }

func (a Answer) String() string { return fmt.Sprintf("%d за %v", a.Status, a.Took) }

// Ask: один опрос за отведенное клиенту время.
func Ask(ctx context.Context, client *http.Client, address string) (Answer, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, address, nil)
	if err != nil {
		return Answer{}, err
	}
	webnet.Dress(req.Header)
	start := time.Now()
	resp, err := client.Do(req)
	took := time.Since(start).Round(time.Millisecond)
	if err != nil {
		return Answer{}, err
	}
	head, _ := io.ReadAll(io.LimitReader(resp.Body, guard.Limit))
	// Дочитать тело, чтобы соединение вернулось в пул: иначе каждый опрос - новый TLS.
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 64<<10))
	_ = resp.Body.Close()
	return Answer{resp.StatusCode, resp.Request.URL, took, guard.Look(resp.StatusCode, resp.Header, head)}, nil
}

// Probe: работает ли; detail - код и время или ошибка.
func Probe(client *http.Client, address string) (ok bool, detail string, err error) {
	a, err := Ask(context.Background(), client, address)
	if err != nil {
		return false, "", err
	}
	return a.OK(), a.String(), nil
}
