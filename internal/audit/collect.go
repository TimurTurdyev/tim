package audit

import (
	"crypto/rand"
	"crypto/tls"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/TimurTurdyev/tim/internal/guard"
	"github.com/TimurTurdyev/tim/internal/level"
	"github.com/TimurTurdyev/tim/internal/par"
	"github.com/TimurTurdyev/tim/internal/webnet"
)

const (
	timeout   = 8 * time.Second
	bodyLimit = 256 << 10
	userAgent = "Mozilla/5.0 (Macintosh) tim-audit"
)

// checks: проверки аудита по порядку. Новая проверка - строка здесь: имя для "проверено" и правило от
// собранных фактов; сеть, если нужна, - внутри run. Проверки идут параллельно.
var checks = []check{
	{name: "заголовки", run: func(s *site) []Finding { return Headers(s.home.header, s.https) }},
	{name: "куки", run: func(s *site) []Finding { return Cookies(s.home.header.Values("Set-Cookie"), s.https) }},
	{name: "переход с http", front: true, https: true, run: func(s *site) []Finding { return one(plainHTTP(s.base)) }},
	{name: "TLS", front: true, https: true, run: func(s *site) []Finding { return TLSFindings(collectTLS(s.host, s.port), time.Now()) }},
	{name: "версии", run: func(s *site) []Finding {
		sw := ParseSoftware(s.home.header.Get("Server"), s.home.header.Get("X-Powered-By"), s.home.body)
		return VersionFindings(sw, releasesOf(sw, s.opts.CacheDir))
	}},
	{name: "порты баз", front: true, intrusive: true, run: func(s *site) []Finding { return PortFindings(scanPorts(s.host)) }},
	{name: strconv.Itoa(len(ProbePaths())) + " путей", intrusive: true, run: exposedFiles},
	{name: "страница ошибки", run: errorPage},
	{name: "индексация", run: indexing},
	{name: "www", run: canonicalHost},
	{name: "разметка", run: func(s *site) []Finding { return PageFindings(s.page) }},
	{name: "ссылки", run: brokenLinks},
	{name: "доставка", run: delivery},
	{name: "скорость", run: speed},
	{name: "dns", front: true, run: dns},
	{name: "передача зоны", front: true, intrusive: true, run: zoneTransfer},
	{name: "поддомены", front: true, run: takeovers},
	{name: "движок", run: engine},
	{name: "вход", run: login},
}

// check: одна проверка аудита; https - только для сайтов на https; intrusive - запросы, которых обычный
// посетитель не делает (пути .env, порты баз, передача зоны): только с Options.Intrusive; front - страницы сайта ей не
// нужны, поэтому она годится и тогда, когда вместо них отвечает защита.
type check struct {
	name                    string
	https, intrusive, front bool
	run                     func(s *site) []Finding
}

// Options: Intrusive - проверять и пути вроде /.env, порты баз и передачу зоны, это для владельца сайта;
// CacheDir - где хранить сроки версий с endoflife.date, пусто - каталог состояния tim.
type Options struct {
	Intrusive bool
	CacheDir  string
}

// site: что известно о сайте до проверок. insecure - главная открылась только без проверки сертификата:
// дальше ходим так же, а про сертификат скажет проверка TLS.
type site struct {
	opts                     Options
	target, base, host, port string
	https, insecure          bool
	home                     response
	page                     Page
}

// response: что ответил сайт на один запрос.
type response struct {
	url    string
	status int
	proto  string
	header http.Header
	body   string
	err    error
}

// Run проверяет сайт по адресу: главная, потом все проверки из таблицы.
func Run(target string, o Options) (*Report, error) {
	s, err := open(target)
	if err != nil {
		return nil, err
	}
	s.opts = o
	r := &Report{Target: target, Final: s.home.url, Status: s.home.status}
	if !s.https {
		r.Findings = append(r.Findings, Finding{Area: "https", Level: level.Bad, Text: "сайт открывается без https",
			Why: "пароли и куки идут открытым текстом, браузер помечает сайт как небезопасный",
			Fix: "сертификат Let's Encrypt (certbot --nginx) и 301 с http на https"})
	}
	r.Guard = guard.Look(s.home.status, s.home.header, []byte(s.home.body[:min(len(s.home.body), guard.Limit)]))
	if r.Guard != nil {
		r.Findings = append(r.Findings, Finding{Area: "защита", Level: level.Info, Text: r.Guard.Said(),
			Why: "страниц самого сайта проверка не видела, поэтому заголовки, куки, разметка, движок и скорость не проверялись",
			Fix: "добавить свой адрес в исключения защиты и повторить аудит"})
	} else if s.home.status >= 400 {
		r.Findings = append(r.Findings, Finding{Area: "https", Level: level.Info, Text: fmt.Sprintf("главная ответила %d", s.home.status),
			Why: "заголовки и куки ниже могут быть от заглушки, защиты от ботов или страницы обслуживания, а не от сайта",
			Fix: "проверить главную в браузере и повторить аудит, когда сайт отвечает 200"})
	}
	skip := func(c check) bool {
		return c.https && !s.https || c.intrusive && !o.Intrusive || r.Guard != nil && !c.front
	}
	results := par.Map(checks, len(checks), func(c check) []Finding {
		if skip(c) {
			return nil
		}
		return c.run(s)
	})
	for i, c := range checks {
		if skip(c) {
			continue
		}
		r.Findings = append(r.Findings, results[i]...)
		r.Checked = append(r.Checked, c.name)
	}
	sortFindings(r.Findings)
	return r, nil
}

// open: главная по редиректам. Битый сертификат - не повод бросать аудит: главная открывается без
// проверки, а находку про сертификат даст проверка TLS.
func open(target string) (*site, error) {
	s := &site{target: target}
	s.home = s.get(target, true)
	var certErr *tls.CertificateVerificationError
	if errors.As(s.home.err, &certErr) {
		s.insecure = true
		s.home = s.get(target, true)
	}
	if s.home.err != nil {
		return nil, fmt.Errorf("главная не открылась: %w", s.home.err)
	}
	s.base, s.host, s.port = origin(s.home.url), hostOf(s.home.url), portOf(s.home.url)
	s.https = strings.HasPrefix(s.home.url, "https://")
	if u, err := url.Parse(s.home.url); err == nil {
		s.page = ParsePage(s.home.body, u)
	}
	return s, nil
}

// get: GET с ограничением тела; follow - идти по редиректам, иначе ответ на сам путь.
func (s *site) get(u string, follow ...bool) response {
	client := webnet.Client(timeout, s.insecure)
	if len(follow) == 0 || !follow[0] {
		client.CheckRedirect = webnet.NoRedirect
	}
	req, err := http.NewRequest(http.MethodGet, u, nil)
	if err != nil {
		return response{err: err}
	}
	req.Header.Set("User-Agent", userAgent)
	resp, err := client.Do(req)
	if err != nil {
		return response{err: err}
	}
	defer func() { _ = resp.Body.Close() }()
	body, _ := io.ReadAll(io.LimitReader(resp.Body, bodyLimit))
	return response{url: resp.Request.URL.String(), status: resp.StatusCode, proto: resp.Proto, header: resp.Header, body: string(body)}
}

// errorPage: несуществующий путь должен отвечать 404 без отладки; 200 на всё - "мягкая 404", поисковик
// индексирует мусор, а битые ссылки не видны.
func errorPage(s *site) []Finding {
	a := s.get(s.base + "/" + missingPath())
	out := one(DebugPage(a.body))
	if a.status == 200 {
		out = append(out, Finding{Area: "индексация", Level: level.Warn, Text: "несуществующая страница отвечает 200",
			Why: "поисковик считает мусорные адреса страницами, а битые ссылки не отличить от живых",
			Fix: "отдавать 404 с кодом, а не только с текстом; у SPA - на сервере, а не в роутере"})
	}
	return out
}

// exposedFiles: пути из списка параллельно; одна находка на вид файла, даже если открылись оба пути.
func exposedFiles(s *site) []Finding {
	paths := ProbePaths()
	answers := par.Map(paths, 8, func(p string) response { return s.get(s.base + p) })
	seen := map[string]bool{}
	var out []Finding
	for i, a := range answers {
		if f, ok := Exposed(paths[i], a.status, a.body); ok && !seen[f.Text] {
			seen[f.Text] = true
			f.Intrusive = true
			out = append(out, f)
		}
	}
	return out
}

// plainHTTP: сайт по http отдаёт страницу, а не уводит на https.
func plainHTTP(base string) (Finding, bool) {
	a := (&site{}).get("http://" + strings.TrimPrefix(base, "https://") + "/")
	if a.err != nil || a.status != 200 {
		return Finding{}, false
	}
	return Finding{Area: "https", Level: level.Warn, Text: "по http сайт открывается без перехода на https",
		Why: "кто набрал адрес без https, работает по открытому каналу", Fix: "в nginx на 80-м порту: return 301 https://$host$request_uri;"}, true
}

func one(f Finding, ok bool) []Finding {
	if !ok {
		return nil
	}
	return []Finding{f}
}

// portOf: порт из адреса, без него - 443: аудит идёт только по https.
func portOf(u string) string {
	if p, err := url.Parse(u); err == nil && p.Port() != "" {
		return p.Port()
	}
	return "443"
}

func hostOf(u string) string {
	p, err := url.Parse(u)
	if err != nil {
		return ""
	}
	return p.Hostname()
}

func origin(u string) string {
	p, err := url.Parse(u)
	if err != nil {
		return strings.TrimRight(u, "/")
	}
	return p.Scheme + "://" + p.Host
}

// missingPath: заведомо несуществующий путь - чтобы увидеть страницу ошибки, а не чью-то страницу.
func missingPath() string {
	b := make([]byte, 6)
	_, _ = rand.Read(b)
	return "tim-audit-" + hex.EncodeToString(b)
}
