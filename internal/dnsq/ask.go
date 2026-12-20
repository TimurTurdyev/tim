package dnsq

import (
	"bytes"
	"context"
	"errors"
	"io"
	"net"
	"net/http"
	"strings"
	"sync"
	"time"

	"golang.org/x/net/dns/dnsmessage"

	"github.com/TimurTurdyev/tim/internal/webnet"
)

// askLimit: срок одного резолвера; второй должен успеть ответить в тот же общий срок.
const askLimit = 2 * time.Second

// askServers: те же резолверы, что в Resolvers. Адреса постоянные, чтобы ради них самих не спрашивать DNS.
var askServers = []struct{ url, name, addr string }{
	{"https://cloudflare-dns.com/dns-query", "cloudflare-dns.com:443", "1.1.1.1:443"},
	{"https://dns.google/dns-query", "dns.google:443", "8.8.8.8:443"},
}

var askClient = sync.OnceValue(func() *http.Client {
	t := http.DefaultTransport.(*http.Transport).Clone()
	t.DialContext = func(ctx context.Context, network, addr string) (net.Conn, error) {
		for _, s := range askServers {
			if s.name == addr {
				addr = s.addr
			}
		}
		return open(Control())(tcpWait).DialContext(ctx, network, addr)
	}
	return sameHost(t)
})

// Reply: ответ публичного DNS на один вопрос. Пустой Records - записи нет, и это тоже ответ.
type Reply struct {
	Missing bool   // такого имени нет вовсе
	Zone    string // в какой зоне живет имя; известна, только если записи нет
	Records []dnsmessage.Resource
}

// CodeError: резолвер ответил, но не записями, а отказом.
type CodeError struct{ Code dnsmessage.RCode }

func (e CodeError) Error() string {
	return "DNS ответил ошибкой " + strings.TrimPrefix(e.Code.String(), "RCode")
}

// Ask спрашивает публичные резолверы по очереди, всегда поверх HTTPS: порт 53 может быть перехвачен, а проба на
// перехват - лишний запрос. В отличие от Query, отказ здесь ошибка, а не пустой ответ, и ctx обрывает вопрос сразу.
func Ask(ctx context.Context, name string, t dnsmessage.Type) (Reply, error) {
	msg, err := wrap(name, t, true, true, false)
	if err != nil {
		return Reply{}, err
	}
	if fake := webnet.FakeDNS(); fake != nil {
		return readAnswer(fake(ctx, msg))
	}
	return askAll(ctx, askClient(), msg)
}

func askAll(ctx context.Context, client *http.Client, msg []byte) (Reply, error) {
	var refusal, last error
	for _, s := range askServers {
		r, err := readAnswer(post(ctx, client, s.url, msg))
		if err == nil {
			return r, nil
		}
		if ctx.Err() != nil {
			return Reply{}, ctx.Err()
		}
		if _, ok := errors.AsType[CodeError](err); ok {
			refusal = err
		}
		last = err
	}
	if refusal != nil {
		return Reply{}, refusal
	}
	return Reply{}, last
}

// sameHost: вопрос уходит только резолверу, на другой адрес его не переслать.
func sameHost(t http.RoundTripper) *http.Client {
	return &http.Client{Transport: t, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
}

func post(ctx context.Context, client *http.Client, url string, msg []byte) ([]byte, error) {
	ctx, cancel := context.WithTimeout(ctx, askLimit)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(msg))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/dns-message")
	req.Header.Set("Accept", "application/dns-message")
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return nil, errors.New("резолвер: " + resp.Status)
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, 64<<10))
	if err == nil && !matches(msg, body) {
		err = errors.New("пришел ответ на другой вопрос")
	}
	return body, err
}

func readAnswer(msg []byte, err error) (Reply, error) {
	if err != nil {
		return Reply{}, err
	}
	var p dnsmessage.Parser
	h, err := p.Start(msg)
	if err != nil {
		return Reply{}, err
	}
	if h.RCode != dnsmessage.RCodeSuccess && h.RCode != dnsmessage.RCodeNameError {
		return Reply{}, CodeError{h.RCode}
	}
	if h.Truncated {
		return Reply{}, errors.New("ответ DNS обрезан")
	}
	if err := p.SkipAllQuestions(); err != nil {
		return Reply{}, err
	}
	out := Reply{Missing: h.RCode == dnsmessage.RCodeNameError}
	if out.Records, err = p.AllAnswers(); err != nil {
		return Reply{}, err
	}
	authority, _ := p.AllAuthorities()
	for _, r := range authority {
		if r.Header.Type == dnsmessage.TypeSOA {
			out.Zone = lower(r.Header.Name)
		}
	}
	return out, nil
}
