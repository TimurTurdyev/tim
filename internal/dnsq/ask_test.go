package dnsq

import (
	"context"
	"errors"
	"net"
	"testing"
	"time"

	"golang.org/x/net/dns/dnsmessage"
)

// Отказ одного резолвера спрашивается у другого, а два отказа - ошибка, а не пустой ответ.
func TestAsk(t *testing.T) {
	serve := func(code dnsmessage.RCode, mute bool) string {
		conn, err := net.ListenPacket("udp", "127.0.0.1:0")
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = conn.Close() })
		go func() {
			buf := make([]byte, 1500)
			for {
				n, from, err := conn.ReadFrom(buf)
				if err != nil {
					return
				}
				var p dnsmessage.Parser
				h, _ := p.Start(buf[:n])
				q, _ := p.Question()
				b := dnsmessage.NewBuilder(nil, dnsmessage.Header{ID: h.ID, Response: true, RCode: code})
				_ = b.StartQuestions()
				_ = b.Question(q)
				if msg, _ := b.Finish(); !mute {
					_, _ = conn.WriteTo(msg, from)
				}
			}
		}()
		return conn.LocalAddr().String()
	}
	was, hijacked := Resolvers, plainHijacked
	plainHijacked = func() bool { return false }
	t.Cleanup(func() { Resolvers, plainHijacked = was, hijacked })
	fail, none, fine, silent := serve(dnsmessage.RCodeServerFailure, false), serve(dnsmessage.RCodeNameError, false), serve(dnsmessage.RCodeSuccess, false), serve(0, true)

	for _, c := range []struct {
		name          string
		servers       []string
		missing, code bool
	}{{"второй ответил", []string{fail, fine}, false, false}, {"имени нет", []string{none}, true, false}, {"оба отказали", []string{fail, fail}, false, true}, {"отказ важнее молчания", []string{fail, silent}, false, true}} {
		Resolvers = c.servers
		r, err := Ask(t.Context(), "client.invalid", dnsmessage.TypeA)
		_, code := errors.AsType[CodeError](err)
		if r.Missing != c.missing || code != c.code || (err != nil) != c.code {
			t.Errorf("%s: %+v %v", c.name, r, err)
		}
	}
	Resolvers = []string{silent, silent}
	ctx, stop := context.WithCancel(t.Context())
	time.AfterFunc(50*time.Millisecond, stop)
	start := time.Now()
	if _, err := Ask(ctx, "client.invalid", dnsmessage.TypeA); !errors.Is(err, context.Canceled) || time.Since(start) > 500*time.Millisecond {
		t.Errorf("отмена: %v за %s", err, time.Since(start))
	}
}
