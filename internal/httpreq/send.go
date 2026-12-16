package httpreq

import (
	"bufio"
	"bytes"
	"compress/gzip"
	"context"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"io"
	"net"
	"net/http"
	"net/http/httptrace"
	"net/url"
	"slices"
	"strings"
	"sync/atomic"
	"time"
)

var errLate = errors.New("время вышло")

// Response: что пришло. Broken - почему тело не целиком: обрыв, срок или Cut - предел размера.
type Response struct {
	Method  string    `json:"method"`
	At      time.Time `json:"at"`
	Status  int       `json:"status"`
	Reason  string    `json:"reason"`
	Proto   string    `json:"proto"`
	Headers []Field   `json:"headers"`
	Took    int64     `json:"took_ms"`
	Wire    int64     `json:"wire_bytes"` // сколько тела пришло по сети
	Body    []byte    `json:"-"`          // после распаковки
	HasBody bool      `json:"has_body"`
	Broken  string    `json:"broken,omitempty"`
	Cut     bool      `json:"cut,omitempty"`
	Packed  string    `json:"packed,omitempty"` // сжатие, которое tim не снял
}

// Failure: ответа нет. Sent - запрос успел уйти, сервер мог его выполнить.
type Failure struct {
	Kind string `json:"kind"` // stopped, timeout, dns, refused, network, tls, proxy, closed, protocol
	Text string `json:"text"`
	Sent bool   `json:"sent"`
	Took int64  `json:"took_ms"`
}

func (f *Failure) Error() string { return f.Text }

// counter считает байты, пришедшие по сети.
type counter struct {
	r io.Reader
	n int64
}

func (c *counter) Read(p []byte) (int, error) {
	n, err := c.r.Read(p)
	c.n += int64(n)
	return n, err
}

// Whole: ответ пришел целиком.
func (r *Response) Whole() bool { return r.Broken == "" && !r.Cut }

// Send отправляет ровно один запрос: своим транспортом, без повторов, переходов, cookies и общих соединений.
func (r *Ready) Send(parent context.Context) (*Response, *Failure) { return r.send(parent, nil) }

func (r *Ready) send(parent context.Context, roots *x509.CertPool) (*Response, *Failure) {
	ctx, cancel := context.WithTimeoutCause(parent, r.limit, errLate)
	defer cancel()
	var connected, sent atomic.Bool
	ctx = httptrace.WithClientTrace(ctx, &httptrace.ClientTrace{
		GotConn:      func(httptrace.GotConnInfo) { connected.Store(true) },
		WroteHeaders: func() { sent.Store(true) },
	})
	t := transport(r.proxy, roots)
	defer t.CloseIdleConnections()
	start := time.Now()
	res, err := t.RoundTrip(r.request(ctx))
	if err != nil {
		f := r.explainError(ctx, err, connected.Load())
		f.Sent, f.Took = sent.Load(), time.Since(start).Milliseconds()
		return nil, f
	}
	defer func() { _ = res.Body.Close() }()
	out := &Response{Method: r.method, At: start, Status: res.StatusCode, Reason: strings.TrimSpace(strings.TrimPrefix(res.Status, res.Status[:min(3, len(res.Status))])),
		Proto: res.Proto, Headers: fields(res.Header)}
	out.read(ctx, res, r.limit)
	out.Took = time.Since(start).Milliseconds()
	if errors.Is(context.Cause(ctx), context.Canceled) && parent.Err() != nil {
		return nil, &Failure{Kind: "stopped", Text: "Остановлено, пока приходил ответ", Sent: true, Took: out.Took}
	}
	return out, nil
}

// transport: HTTP/1.1 и одно соединение на один запрос. Повторять отправку net/http умеет только на старом соединении.
func transport(proxy *url.URL, roots *x509.CertPool) *http.Transport {
	t := &http.Transport{
		DialContext:            (&net.Dialer{}).DialContext,
		DisableKeepAlives:      true,
		DisableCompression:     true,
		MaxResponseHeaderBytes: maxAnswerTop,
		TLSClientConfig:        &tls.Config{RootCAs: roots, MinVersion: tls.VersionTLS12},
		Protocols:              new(http.Protocols),
	}
	t.Protocols.SetHTTP1(true)
	if proxy != nil {
		t.Proxy = http.ProxyURL(proxy)
	}
	return t
}

func (r *Ready) request(ctx context.Context) *http.Request {
	req := (&http.Request{Method: r.method, URL: r.url, Host: r.url.Host, Header: http.Header{}, Proto: "HTTP/1.1", ProtoMajor: 1, ProtoMinor: 1}).WithContext(ctx)
	for _, h := range r.headers {
		req.Header[h.Name] = append(req.Header[h.Name], h.Value)
	}
	req.Header["Accept-Encoding"] = []string{"gzip"}
	if r.has {
		req.Body, req.ContentLength = http.NoBody, int64(len(r.body))
		if len(r.body) > 0 {
			req.Body = io.NopCloser(bytes.NewReader(r.body))
		}
	}
	return req
}

func (r *Response) read(ctx context.Context, res *http.Response, limit time.Duration) {
	if r.Method == http.MethodHead || r.Status == http.StatusNoContent || r.Status == http.StatusNotModified || r.Status < 200 {
		return
	}
	r.HasBody = true
	wire := &counter{r: res.Body}
	defer func() { r.Wire = wire.n }()
	var body io.Reader = wire
	switch packed := strings.ToLower(strings.TrimSpace(strings.Join(res.Header["Content-Encoding"], ","))); packed {
	case "", "identity":
	case "gzip", "x-gzip":
		plain := bufio.NewReader(wire)
		if _, err := plain.Peek(1); errors.Is(err, io.EOF) {
			return // сжатие названо, а тела нет
		}
		z, err := gzip.NewReader(plain)
		if err != nil {
			r.Broken = "Сервер назвал сжатие gzip, но тело не распаковать"
			if ctx.Err() != nil {
				r.Broken = lateText(limit)
			}
			return
		}
		body = z
	default:
		r.Packed = packed
	}
	var err error
	r.Body, err = io.ReadAll(io.LimitReader(body, MaxAnswer+1))
	switch {
	case len(r.Body) > MaxAnswer:
		r.Body, r.Cut = r.Body[:MaxAnswer], true
	case err == nil:
	case errors.Is(context.Cause(ctx), errLate):
		r.Broken = lateText(limit)
	case errors.Is(err, gzip.ErrChecksum) || errors.Is(err, gzip.ErrHeader):
		r.Broken = "Тело сжато с ошибкой, распаковано не все"
	default:
		r.Broken = "Соединение оборвалось, тело пришло не все"
	}
}

func lateText(limit time.Duration) string {
	return "Тело не пришло целиком за " + seconds(limit)
}

// fields: заголовки по имени; у одного имени порядок значений - как прислал сервер.
func fields(h http.Header) []Field {
	names := make([]string, 0, len(h))
	for name := range h {
		names = append(names, name)
	}
	slices.Sort(names)
	out := []Field{}
	for _, name := range names {
		for _, v := range h[name] {
			out = append(out, Field{Name: name, Value: strings.ToValidUTF8(v, "?"), Secret: SecretName(name)})
		}
	}
	return out
}
