package dnsq

import (
	"bytes"
	"context"
	"errors"
	"io"
	"net/http"
	"testing"
	"time"

	"golang.org/x/net/dns/dnsmessage"
)

type tripper func(*http.Request) (*http.Response, error)

func (f tripper) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

// Отказ одного резолвера спрашивается у другого, а два отказа, обрезанный ответ и переход - ошибка, а не "записи нет".
func TestAsk(t *testing.T) {
	type server func(r *http.Request, id uint16, q dnsmessage.Question) (*http.Response, error)
	reply := func(h dnsmessage.Header) server {
		return func(_ *http.Request, id uint16, q dnsmessage.Question) (*http.Response, error) {
			h.ID, h.Response = id, true
			b := dnsmessage.NewBuilder(nil, h)
			_ = b.StartQuestions()
			_ = b.Question(q)
			msg, err := b.Finish()
			return &http.Response{StatusCode: http.StatusOK, Header: http.Header{}, Body: io.NopCloser(bytes.NewReader(msg))}, err
		}
	}
	fail, none := reply(dnsmessage.Header{RCode: dnsmessage.RCodeServerFailure}), reply(dnsmessage.Header{RCode: dnsmessage.RCodeNameError})
	fine, cut := reply(dnsmessage.Header{}), reply(dnsmessage.Header{Truncated: true})
	away := func(*http.Request, uint16, dnsmessage.Question) (*http.Response, error) {
		return &http.Response{StatusCode: http.StatusTemporaryRedirect, Header: http.Header{"Location": {"https://other.invalid/"}}, Body: http.NoBody}, nil
	}
	silent := func(r *http.Request, _ uint16, _ dnsmessage.Question) (*http.Response, error) {
		<-r.Context().Done()
		return nil, r.Context().Err()
	}
	msg, err := wrap("client.invalid", dnsmessage.TypeA, true, true, false)
	if err != nil {
		t.Fatal(err)
	}
	ask := func(ctx context.Context, list ...server) (Reply, int, error) {
		asked := 0
		r, err := askAll(ctx, sameHost(tripper(func(r *http.Request) (*http.Response, error) {
			body, _ := io.ReadAll(r.Body)
			var p dnsmessage.Parser
			h, _ := p.Start(body)
			q, _ := p.Question()
			if r.URL.Host == "other.invalid" {
				t.Error("вопрос ушел на другой адрес")
			}
			asked++
			return list[asked-1](r, h.ID, q)
		})), msg)
		return r, asked, err
	}
	for _, c := range []struct {
		name                  string
		servers               []server
		missing, failed, code bool
	}{{"второй ответил", []server{fail, fine}, false, false, false}, {"имени нет", []server{none}, true, false, false}, {"оба отказали", []server{fail, fail}, false, true, true},
		{"отказ важнее обрыва", []server{fail, away}, false, true, true}, {"переход", []server{away, away}, false, true, false}, {"обрезан", []server{cut, cut}, false, true, false}} {
		r, asked, err := ask(t.Context(), c.servers...)
		_, code := errors.AsType[CodeError](err)
		if r.Missing != c.missing || code != c.code || (err != nil) != c.failed || asked != len(c.servers) {
			t.Errorf("%s: %+v %v, вопросов %d", c.name, r, err, asked)
		}
	}
	ctx, stop := context.WithCancel(t.Context())
	time.AfterFunc(50*time.Millisecond, stop)
	start := time.Now()
	if _, asked, err := ask(ctx, silent, silent); !errors.Is(err, context.Canceled) || asked != 1 || time.Since(start) > 500*time.Millisecond {
		t.Errorf("отмена: %v за %s", err, time.Since(start))
	}
}
