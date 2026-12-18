package httpreq

import (
	"bytes"
	"compress/gzip"
	"context"
	"crypto/x509"
	"errors"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"runtime"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"golang.org/x/net/http/httpproxy"

	"github.com/TimurTurdyev/tim/internal/kit"
)

func prepare(t *testing.T, one Template, list ...Var) *Ready {
	t.Helper()
	r, err := Prepare(one, list, nil, UsualTime)
	if err != nil {
		t.Fatal(err)
	}
	return r
}

func TestAddress(t *testing.T) {
	list := []Var{{Name: "base", Value: "http://api.test:8080/v1"}, {Name: "host", Value: "api.test"}, {Name: "id", Value: "a/b?c #%"},
		{Name: "evil", Value: "api.test/x@y"}, {Name: "s", Value: "top-secret", Secret: true}, {Name: "n", Value: "{{host}}"}}
	good := []struct{ in, wire, shown string }{
		{"{{base}}/orders/{{id}}", "http://api.test:8080/v1/orders/a%2Fb%3Fc%20%23%25", ""},
		{"https://{{host}}/a/../b//c?x=1&y=%2F&x=2&empty=&flag&p=a+b", "https://api.test:443/a/../b//c?x=1&y=%2F&x=2&empty=&flag&p=a+b", ""},
		{"http://API.test", "http://api.test:80/", ""},
		{"http://localhost:3000/\u043f\u0443\u0442\u044c?q=\u044f z", "http://localhost:3000/%D0%BF%D1%83%D1%82%D1%8C?q=%D1%8F%20z", ""},
		{"http://[::1]:81/?", "http://[::1]:81/?", ""},
		{"http://my_app:81/a#b", "http://my_app:81/a", ""},
		{"http://a.test/{{s}}?k={{s}}&a[]=1", "http://a.test:80/top-secret?k=top-secret&a[]=1", "/***?k=***&a[]=1"},
		{"http://a.test/{{n}}", "http://a.test:80/%7B%7Bhost%7D%7D", ""},
		{`http://a.test/\{{x`, "http://a.test:80/%7B%7Bx", ""},
	}
	for _, c := range good {
		r, err := Prepare(Template{Method: "GET", URL: c.in}, list, nil, UsualTime)
		if err != nil {
			t.Errorf("%s: %v", c.in, err)
			continue
		}
		if got := r.Origin() + r.url.RequestURI(); got != c.wire {
			t.Errorf("%s: %s, ждали %s", c.in, got, c.wire)
		}
		if c.shown != "" && r.Look().Path != c.shown {
			t.Errorf("%s: показано %s", c.in, r.Look().Path)
		}
	}
	for _, in := range []string{"api.test/x", "ftp://a.test", "http://u:p@a.test", "http://127.1/", "http://2130706433", "http://0x7f.0.0.1", "http://a.test\\@b.test/",
		"http://a.test:0", "http://a.test:99999", "http://a.test:080", "http://", "http://a b/", "http://a.test/%zz", "http://a.test/\nx", "http://{{evil}}/", "http://{{s}}.test/", "http://a.test/{{no}}", "http://a.test/{{", "http://a..b/"} {
		if r, err := Prepare(Template{Method: "GET", URL: in}, list, nil, UsualTime); err == nil {
			t.Errorf("%q принят: %s", in, r.Origin())
		} else if strings.Contains(err.Error(), "top-secret") {
			t.Errorf("%q: секрет в ошибке", in)
		}
	}
}

func TestQueryRows(t *testing.T) {
	r := prepare(t, Template{Method: "GET", URL: "http://a.test/?z=1", Query: []Pair{{Name: "a", Value: "1 2+3"}, {Name: "b", Value: "&="}, {Name: "a", Value: ""}, {Name: "flag", Bare: true},
		{Name: "off", Value: "1", Off: true}, {Name: "k", Value: "{{s}}"}, {Name: "p", Value: "x", Secret: true}}}, Var{Name: "s", Value: "zz", Secret: true})
	if got := r.url.RequestURI(); got != "/?z=1&a=1%202%2B3&b=%26%3D&a=&flag&k=zz&p=x" {
		t.Error(got)
	}
	if got := r.Look().Path; got != "/?z=1&a=1%202%2B3&b=%26%3D&a=&flag&k=***&p=***" {
		t.Error(got)
	}
}

func TestBodyVars(t *testing.T) {
	list := []Var{{Name: "t", Value: "a\"\\\n<\u044f>"}, {Name: "n", Value: "9007199254740993"}, {Name: "w", Value: "word"}}
	r := prepare(t, Template{Method: "POST", URL: "http://a.test", BodyKind: BodyJSON, Body: `{"a": "x{{t}}", "n":{{n}}, "n": 1.2300, "e":1e+10, "l":"\{{q}}", "u":"\u0041\\"}`}, list...)
	if want := "{\"a\": \"xa\\\"\\\\\\n<\u044f>\", \"n\":9007199254740993, \"n\": 1.2300, \"e\":1e+10, \"l\":\"{{q}}\", \"u\":\"\\u0041\\\\\"}"; string(r.body) != want {
		t.Errorf("%s\nждали\n%s", r.body, want)
	}
	for _, bad := range []string{`{"a":{{w}}}`, `{"a":}`, `{"a":{{no}}}`, `{"a":"{{ no }"}`, ``} {
		if _, err := Prepare(Template{Method: "POST", URL: "http://a.test", BodyKind: BodyJSON, Body: bad}, list, nil, UsualTime); err == nil {
			t.Errorf("%s принято", bad)
		}
	}
	r = prepare(t, Template{Method: "POST", URL: "http://a.test", BodyKind: BodyText, Body: "{{t}}\r\n"}, list...)
	if string(r.body) != "a\"\\\n<\u044f>\r\n" {
		t.Errorf("%q", r.body)
	}
	r = prepare(t, Template{Method: "POST", URL: "http://a.test", BodyKind: BodyJSON, Body: `{"k":"{{v}}"}`}, Var{Name: "v", Value: "{{literal text}}"})
	if string(r.body) != `{"k":"{{literal text}}"}` {
		t.Errorf("%s", r.body)
	}
	if empty, none := prepare(t, Template{Method: "POST", URL: "http://a.test", BodyKind: BodyText}), prepare(t, Template{Method: "POST", URL: "http://a.test"}); !empty.has || none.has {
		t.Error("пустое тело не отличается от отсутствия")
	}
}

// Отказ нужен до того, как подстановка займет память: собранное целиком весило бы гигабайты.
func TestVarsRoom(t *testing.T) {
	list := []Var{{Name: "x", Value: strings.Repeat("a", MaxSecret)}}
	many := strings.Repeat("{{x}}", 100_000)
	rows := slices.Repeat([]Pair{{Name: "X-A", Value: strings.Repeat("{{x}}", 5)}}, MaxRows)
	for name, one := range map[string]Template{
		"text":    {BodyKind: BodyText, Body: many},
		"json":    {BodyKind: BodyJSON, Body: `{"a":"` + many + `"}`},
		"query":   {Query: []Pair{{Name: "a", Value: many[:50_000]}}},
		"headers": {Headers: rows},
		"rows":    {Query: rows},
	} {
		one.Method, one.URL = "POST", "http://a.test"
		var before, after runtime.MemStats
		runtime.ReadMemStats(&before)
		_, err := Prepare(one, list, nil, UsualTime)
		runtime.ReadMemStats(&after)
		if used := after.TotalAlloc - before.TotalAlloc; err == nil || used > 300<<20 {
			t.Errorf("%s: %v, памяти %d МБ", name, err, used>>20)
		}
	}
}

// Обычная переменная в секретном месте пережила бы смену цели.
func TestSecretPlaces(t *testing.T) {
	for i, one := range []Template{{Auth: Auth{Kind: AuthBearer, Value: "{{x}}"}}, {Auth: Auth{Kind: AuthBasic, User: "{{x}}", Value: "p"}}, {Auth: Auth{Kind: AuthKey, Value: "{{x}}"}},
		{Headers: []Pair{{Name: "Cookie", Value: "a={{x}}"}}}, {Headers: []Pair{{Name: "X-Mark", Value: "{{x}}", Secret: true}}}, {Query: []Pair{{Name: "q", Value: "{{x}}", Secret: true}}}} {
		one.Method, one.URL = "GET", "http://a.test"
		if _, err := Prepare(one, []Var{{Name: "x", Value: "v"}}, nil, UsualTime); err == nil {
			t.Errorf("%d: обычная переменная принята", i)
		}
		if r, err := Prepare(one, []Var{{Name: "x", Value: "v", Secret: true}}, nil, UsualTime); err != nil || !r.Look().Secret {
			t.Errorf("%d: %v", i, err)
		}
	}
}

func TestFormatJSON(t *testing.T) {
	got, err := FormatJSON(`{"b":{{ id }},"a":[9007199254740993,1.2300,1e+10],"b":"\u0041 {{x}} \{{y \" {","\u044f":{}}`)
	want := "{\n  \"b\": {{ id }},\n  \"a\": [\n    9007199254740993,\n    1.2300,\n    1e+10\n  ],\n  \"b\": \"\\u0041 {{x}} \\{{y \\\" {\",\n  \"\\u044f\": {}\n}"
	if err != nil || got != want {
		t.Errorf("%v\n%s\nждали\n%s", err, got, want)
	}
	if again, _ := FormatJSON(got); again != got {
		t.Error("второе форматирование что-то меняет")
	}
}

func TestHeaders(t *testing.T) {
	bad := [][]Pair{{{Name: "Host", Value: "b.test"}}, {{Name: "content-length", Value: "1"}}, {{Name: "Proxy-Authorization", Value: "x"}}, {{Name: "X A", Value: "1"}},
		{{Name: "X-A", Value: "1\r\nX-B: 2"}}, {{Name: "X-A", Value: "{{crlf}}"}}, {{Name: "X-A", Value: "1\r\n"}}, {{Name: "X-A\n", Value: "1"}}, {{Name: "Authorization", Value: "x"}}, {{Name: "Cookie", Value: "a"}, {Name: "cookie", Value: "b"}}, {{Name: "", Value: "b"}}}
	for _, rows := range bad {
		_, err := Prepare(Template{Method: "GET", URL: "http://a.test", Headers: rows, Auth: Auth{Kind: AuthBearer, Value: "tok"}}, []Var{{Name: "crlf", Value: "a\r\nb"}}, nil, UsualTime)
		if err == nil {
			t.Errorf("%v приняты", rows)
		}
	}
	r := prepare(t, Template{Method: "GET", URL: "http://a.test", Auth: Auth{Kind: AuthBasic, User: "\u0438\u043c\u044f", Value: "pa:ss"}, Headers: []Pair{{Name: "x-session", Value: "SEEN"}, {Name: "X-Mark", Value: "SEEN", Secret: true}, {Name: "X-Ref", Value: "a{{s}}"}}}, Var{Name: "s", Value: "SEEN", Secret: true})
	for _, h := range r.Look().Headers {
		if strings.Contains(h.Value, "SEEN") || h.Name == "Authorization" && h.Value != hiddenMark {
			t.Errorf("секрет показан: %+v", h)
		}
	}
	if !slices.Contains(r.headers, Field{Name: "Authorization", Value: "Basic 0LjQvNGPOnBhOnNz", Secret: true}) {
		t.Errorf("%+v", r.headers)
	}
}

func TestKeep(t *testing.T) {
	one := Template{Method: "POST", URL: "http://a.test/?token=lit&a={{b}}", Auth: Auth{Kind: AuthBasic, User: "SEEN", Value: "{{pass}}"}, BodyKind: BodyText, Body: "{{b}}",
		Query:   []Pair{{Name: "api_token", Value: "x"}, {Name: "sig", Value: "SEEN", Secret: true}},
		Headers: []Pair{{Name: "Cookie", Value: "SEEN=1"}, {Name: "X-Token", Value: "Bearer {{t}}"}, {Name: "X-Api-Key", Value: "SEEN{{t}}"}, {Name: "X-Plain", Value: "SEEN", Secret: true}, {Name: "Accept", Value: "a/b"}}}
	safe, dropped := Keep(one)
	all := strings.Join([]string{safe.Auth.User, safe.Query[1].Value, safe.Headers[0].Value, safe.Headers[2].Value, safe.Headers[3].Value}, "")
	if all != "" || len(dropped) != 5 || safe.Auth.Value != "{{pass}}" || safe.Headers[1].Value != "Bearer {{t}}" || safe.Headers[4].Value != "a/b" {
		t.Errorf("%+v\n%v", safe, dropped)
	}
	if one.Headers[0].Value != "SEEN=1" {
		t.Error("исходный шаблон изменен")
	}
	if got := Doubts(one); !slices.Equal(got, []string{"api_token", "token"}) {
		t.Error(got)
	}
	for _, u := range []string{"http://u:p@a.test", "u:p@a.test/x", "http://{{u}}:{{p}}@a.test"} {
		if CheckKept(Template{Method: "GET", URL: u}) == nil {
			t.Errorf("%s принят", u)
		}
	}
}

func TestProxy(t *testing.T) {
	calls := 0
	manual := systemProxy{http: "sys.test:1", https: "sys.test:2", except: []string{"*.local", "169.254/16", "skip.test"}}
	from := func(p systemProxy, err error) func() (systemProxy, error) {
		return func() (systemProxy, error) { calls++; return p, err }
	}
	cases := []struct {
		name, target string
		env          httpproxy.Config
		all          string
		system       systemProxy
		fail         error
		want         string // "" - напрямую, "!" - отказ
	}{
		{"только http в окружении, https из системы", "https://a.test", httpproxy.Config{HTTPProxy: "http://env.test:3"}, "", manual, nil, "http://sys.test:2"},
		{"своя переменная", "http://a.test", httpproxy.Config{HTTPProxy: "http://env.test:3"}, "", manual, nil, "http://env.test:3"},
		{"ALL_PROXY", "https://a.test", httpproxy.Config{HTTPProxy: "http://env.test:3"}, "socks5://all.test:4", manual, nil, "socks5://all.test:4"},
		{"NO_PROXY сильнее системы", "https://a.test", httpproxy.Config{NoProxy: "a.test"}, "", manual, nil, ""},
		{"исключение системы", "https://b.local", httpproxy.Config{}, "", manual, nil, ""},
		{"сеть-исключение", "http://169.254.1.1", httpproxy.Config{}, "", manual, nil, ""},
		{"битая переменная", "https://a.test", httpproxy.Config{HTTPSProxy: "ftp://x"}, "", systemProxy{}, nil, "!"},
		{"PAC", "https://a.test", httpproxy.Config{}, "", systemProxy{pac: true}, nil, "!"},
		{"PAC и localhost", "http://localhost:80", httpproxy.Config{}, "", systemProxy{pac: true}, nil, ""},
		{"PAC и NO_PROXY", "https://a.test", httpproxy.Config{NoProxy: "*"}, "", systemProxy{pac: true}, nil, ""},
		{"система не ответила", "https://a.test", httpproxy.Config{}, "", systemProxy{}, errSystem, "!"},
		{"система не ответила, 127.0.0.1", "http://127.0.0.1:9", httpproxy.Config{}, "", systemProxy{}, errSystem, ""},
		{"записан не целиком", "https://a.test", httpproxy.Config{}, "", systemProxy{https: brokenProxy}, nil, "!"},
		{"только socks", "https://a.test", httpproxy.Config{}, "", systemProxy{socks: "s.test:5"}, nil, "socks5h://s.test:5"},
		{"ничего", "https://a.test", httpproxy.Config{}, "", systemProxy{}, nil, ""},
	}
	for _, c := range cases {
		u, _ := url.Parse(c.target)
		p, err := chooseProxy(u, &c.env, c.all, from(c.system, c.fail))
		got := ""
		if err != nil {
			got = "!"
		} else if p != nil {
			got = p.String()
		}
		if got != c.want {
			t.Errorf("%s: %q, ждали %q", c.name, got, c.want)
		}
	}
	p, err := parseSystemProxy("<dictionary> {\n  ExceptionsList : <array> {\n    0 : *.local\n    1 : 10.0/16\n  }\n  HTTPEnable : 1\n  HTTPPort : 3128\n  HTTPProxy : 10.0.0.1\n  HTTPSEnable : 1\n  ProxyAutoConfigEnable : 0\n}\n")
	if err != nil || p.http != "10.0.0.1:3128" || p.https != brokenProxy || p.pac || len(p.except) != 2 {
		t.Errorf("%+v %v", p, err)
	}
	if _, err := parseSystemProxy("что-то"); err == nil {
		t.Error("непонятный ответ принят")
	}
}

// raw отвечает на каждое соединение сам; seen - сколько запросов пришло на деле.
func raw(t *testing.T, seen *atomic.Int32, answer func(c net.Conn, req *http.Request, body []byte)) string {
	t.Helper()
	srv := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		seen.Add(1)
		body, _ := io.ReadAll(r.Body)
		c, _, err := http.NewResponseController(w).Hijack()
		if err != nil {
			t.Error(err)
			return
		}
		answer(c, r, body)
		_ = c.Close()
	}))
	srv.Start()
	t.Cleanup(srv.Close)
	return srv.URL
}

func TestSendOnce(t *testing.T) {
	var seen atomic.Int32
	where := raw(t, &seen, func(net.Conn, *http.Request, []byte) {}) // обрыв сразу после тела
	for _, method := range []string{"GET", "POST"} {
		seen.Store(0)
		r := prepare(t, Template{Method: method, URL: where, BodyKind: BodyText, Body: "x", Headers: []Pair{{Name: "Idempotency-Key", Value: "1"}, {Name: "X-Idempotency-Key", Value: "1"}}})
		_, f := r.Send(t.Context())
		if f == nil || f.Kind != "closed" || !f.Sent || seen.Load() != 1 {
			t.Errorf("%s: %+v, запросов %d", method, f, seen.Load())
		}
	}
}

func TestSendExact(t *testing.T) {
	var got struct {
		uri, body, host string
		h               http.Header
		length          int64
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		got.uri, got.body, got.host, got.h, got.length = r.RequestURI, string(b), r.Host, r.Header, r.ContentLength
		w.Header().Set("Location", "/next")
		w.Header().Add("Set-Cookie", "a=1")
		w.Header().Add("Set-Cookie", "b=2")
		w.WriteHeader(http.StatusFound)
	}))
	defer srv.Close()
	body := "{\"n\": 9007199254740993,\"n\":1.2300,  \"s\":\"\\u0041\"}\n"
	r := prepare(t, Template{Method: "POST", URL: srv.URL + "/a%2Fb?x=1&&y", BodyKind: BodyJSON, Body: body, Headers: []Pair{{Name: "X-A", Value: "2"}, {Name: "x-a", Value: "1"}}})
	res, f := r.Send(t.Context())
	if f != nil || res.Status != 302 || res.Value("Location") != "/next" {
		t.Fatalf("%+v %+v", res, f)
	}
	if got.uri != "/a%2Fb?x=1&&y" || got.body != body || got.length != int64(len(body)) || strings.Join(got.h["X-A"], ",") != "2,1" || got.h.Get("Cookie") != "" || got.h.Get("Content-Type") != "application/json" {
		t.Errorf("%+v", got)
	}
	if res, _ = r.Send(t.Context()); res.Status != 302 || got.h.Get("Cookie") != "" {
		t.Error("cookie ушла со вторым запросом")
	}
}

func TestSendLimits(t *testing.T) {
	var zipped bytes.Buffer
	z := gzip.NewWriter(&zipped)
	_, _ = z.Write(make([]byte, MaxAnswer+100))
	_ = z.Close()
	hold := make(chan struct{})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/bomb":
			w.Header().Set("Content-Encoding", "gzip")
			_, _ = w.Write(zipped.Bytes())
		case "/short":
			w.Header().Set("Content-Length", "100")
			_, _ = w.Write([]byte("\u0434\xd0"))
		case "/slow":
			_, _ = w.Write([]byte("part"))
			_ = http.NewResponseController(w).Flush()
			<-hold
		case "/big":
			w.Header().Set("X-Big", strings.Repeat("a", maxAnswerTop+1))
		case "/500":
			w.WriteHeader(500)
			_, _ = w.Write([]byte("oops"))
		case "/204":
			w.WriteHeader(204)
		}
	}))
	defer srv.Close()
	defer close(hold)
	ask := func(path string) (*Response, *Failure) {
		r, err := Prepare(Template{Method: "GET", URL: srv.URL + path}, nil, nil, time.Second)
		if err != nil {
			t.Fatal(err)
		}
		return r.Send(t.Context())
	}
	if r, f := ask("/bomb"); f != nil || !r.Cut || len(r.Body) != MaxAnswer || r.Wire > 100_000 || !strings.HasPrefix(r.FileName(), "response-part") {
		t.Errorf("распаковка: %+v", f)
	}
	if r, f := ask("/short"); f != nil || r.Whole() || r.Read().Text != "\u0434" {
		t.Errorf("обрыв: %+v %+v", r, f)
	}
	if r, f := ask("/slow"); f != nil || r.Whole() || string(r.Body) != "part" || !strings.Contains(r.Broken, "1 с") {
		t.Errorf("срок: %+v %+v", r, f)
	}
	if _, f := ask("/big"); f == nil || f.Kind != "protocol" {
		t.Errorf("заголовки: %+v", f)
	}
	if r, f := ask("/500"); f != nil || r.Status != 500 || r.Read().Text != "oops" {
		t.Errorf("500: %+v", f)
	}
	if r, f := ask("/204"); f != nil || r.Read().Kind != KindNone {
		t.Errorf("204: %+v", f)
	}
	ctx, cancel := context.WithCancel(t.Context())
	time.AfterFunc(100*time.Millisecond, cancel)
	if r, f := prepare(t, Template{Method: "GET", URL: srv.URL + "/slow"}).Send(ctx); r != nil || f == nil || f.Kind != "stopped" || !f.Sent {
		t.Errorf("остановка: %+v %+v", r, f)
	}
}

func TestSendTLS(t *testing.T) {
	var seen atomic.Int32
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { seen.Add(1) }))
	defer srv.Close()
	srv.Config.ErrorLog = nil
	r := prepare(t, Template{Method: "GET", URL: srv.URL, Auth: Auth{Kind: AuthBearer, Value: "SEEN"}})
	if _, f := r.Send(t.Context()); f == nil || f.Kind != "tls" || f.Sent || seen.Load() != 0 {
		t.Errorf("чужой сертификат: %+v", f)
	}
	pool := x509.NewCertPool()
	pool.AddCert(srv.Certificate())
	if res, f := r.send(t.Context(), pool); f != nil || res.Status != 200 || res.Proto != "HTTP/1.1" {
		t.Errorf("свой: %+v", f)
	}
	plain := prepare(t, Template{Method: "GET", URL: strings.Replace(srv.URL, "https", "http", 1) + "/?q=SEEN"})
	if res, f := plain.Send(t.Context()); f == nil && res.Status != 400 || f != nil && strings.Contains(f.Text, "SEEN") {
		t.Errorf("%+v %+v", res, f)
	}
}

func TestSnapshotAndCompare(t *testing.T) {
	one := &Response{Method: "GET", Status: 200, HasBody: true, Body: []byte(`{"a":1,"b":[1,2]}`), Headers: []Field{{Name: "Content-Type", Value: "application/json"}, {Name: "X-A", Value: "1"}}}
	data, err := one.Snapshot()
	if err != nil {
		t.Fatal(err)
	}
	back, err := ReadSnapshot(data)
	if err != nil || !Compare(t.Context(), one, back, true).Same {
		t.Errorf("%v %+v", err, back)
	}
	two := *one
	two.Status, two.Body, two.Headers = 500, []byte(`{"a":1,"b":[1,3]}`), []Field{{Name: "Content-Type", Value: "application/json"}, {Name: "X-A", Value: "1"}, {Name: "X-A", Value: "2"}}
	d := Compare(t.Context(), one, &two, true)
	if d.Same || d.Body != "diff" || len(d.Headers) != 1 || d.Now != 500 || !slices.ContainsFunc(d.Rows, func(r kit.Row) bool { return r.Kind == "~" && r.A == 5 }) {
		t.Errorf("%+v", d)
	}
	bin := &Response{Status: 200, HasBody: true, Body: []byte{0, 255, 1}, Cut: true}
	data, _ = bin.Snapshot()
	if back, err = ReadSnapshot(data); err != nil || !bytes.Equal(back.Body, bin.Body) || back.Whole() || back.Read().Kind != KindBinary {
		t.Errorf("%v %+v", err, back)
	}
	if Compare(t.Context(), bin, back, false).Same {
		t.Error("неполные ответы названы одинаковыми")
	}
	for _, s := range []string{"", "{}", `{"schema":"tim.response/2"}`, strings.Replace(string(data), "base64", "other", 1)} {
		if _, err := ReadSnapshot([]byte(s)); err == nil {
			t.Errorf("%q принят", s)
		}
	}
	for _, unit := range []string{"<", "\x01", "\"", "\u2028"} {
		big := &Response{Status: 200, HasBody: true, Body: []byte(strings.Repeat(unit, MaxAnswer/len(unit)))}
		data, _ = big.Snapshot()
		if back, err = ReadSnapshot(data); err != nil || !bytes.Equal(back.Body, big.Body) {
			t.Errorf("большой ответ из %q не прочитан: %v", unit, err)
		}
	}
	win := &Response{Status: 200, HasBody: true, Body: []byte{0xcf, 0xf0, 0xe8}, Headers: []Field{{Name: "Content-Type", Value: "text/plain; charset=windows-1251"}}}
	if r := win.Read(); r.Text != "\u041f\u0440\u0438" {
		t.Errorf("%+v", r)
	}
}

func TestMain(m *testing.M) {
	for _, n := range []string{"HTTP_PROXY", "HTTPS_PROXY", "ALL_PROXY", "NO_PROXY", "http_proxy", "https_proxy", "all_proxy", "no_proxy"} {
		_ = os.Unsetenv(n)
	}
	_ = os.Setenv("NO_PROXY", "*")
	os.Exit(m.Run())
}

func TestFaultText(t *testing.T) {
	_, err := Prepare(Template{Method: "GET", URL: "http://a.test/{{one}}", Headers: []Pair{{Name: "X", Value: "{{two}}"}}}, nil, nil, UsualTime)
	f, ok := errors.AsType[*Fault](err)
	if !ok || !slices.Equal(f.Missing, []string{"one", "two"}) {
		t.Errorf("%v", err)
	}
}
