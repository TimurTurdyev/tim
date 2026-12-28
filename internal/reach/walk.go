package reach

import (
	"bufio"
	"cmp"
	"context"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"fmt"
	"io"
	"maps"
	"mime"
	"net"
	"net/http"
	"net/http/httptrace"
	"net/netip"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"time"

	"github.com/TimurTurdyev/tim/internal/guard"
	"github.com/TimurTurdyev/tim/internal/inspect"
	"github.com/TimurTurdyev/tim/internal/ui"
	"github.com/TimurTurdyev/tim/internal/webnet"
	"github.com/TimurTurdyev/tim/report"
)

// simplePage: адрес страницы, который можно без оглядки повторить в запросе и искать в журнале.
var simplePage = regexp.MustCompile(`^/[A-Za-z0-9._~/%-]{0,200}(?:\?[A-Za-z0-9._~/%=&+,:;@!*-]{0,300})?$`)

// SimplePage: такую страницу Options.Path примет, и ее же можно искать в журнале сервера.
func SimplePage(page string) bool { return simplePage.MatchString(page) }

// walk: один проход по шагам.
type walk struct {
	ctx context.Context
	o   Options
	r   *Result
}

// tries: чем кончились попытки соединиться с каждым адресом.
type tries struct {
	mu   sync.Mutex
	errs map[string]error
	open func(ctx context.Context, network, address string) (net.Conn, error)
}

func (w *walk) all() {
	defer func() { w.r.Ended = time.Now() }()
	if webnet.ProxyFor("https://"+w.r.Host) != nil {
		w.proxied()
		return
	}
	list := w.lookup()
	if list == nil {
		return
	}
	raw := w.connect(list)
	if raw == nil {
		return
	}
	defer func() { _ = raw.Close() }()
	if conn := w.shake(raw); conn != nil {
		w.request(conn)
	}
}

// proxied: имя, соединение и маршрут за прокси отсюда не видны, а идти мимо него человек не просил.
func (w *walk) proxied() {
	w.r.Proxy, w.r.Text = true, "По шагам не проверить: для этого адреса задан прокси"
	w.r.Fix = "Запрос не отправлялся. Через прокси сайт проверяет обычная проверка"
	for _, id := range Order {
		w.tell(id, func(s *Step) {
			s.State, s.Text = Skipped, "Не проверено: запросы к адресу идут через прокси"
		})
	}
}

func (w *walk) tell(id string, change func(*Step)) {
	s := w.r.Step(id)
	change(s)
	w.o.OnStep(*s)
}

func (w *walk) ask(id string) {
	w.tell(id, func(s *Step) { s.State = Asking })
}

// done: шаг пройден за took.
func (w *walk) done(id string, took time.Duration, l report.Level, text, note string) {
	w.tell(id, func(s *Step) {
		s.State, s.Level, s.Text, s.Note, s.Ms, s.At = Done, l, text, note, took.Milliseconds(), time.Now()
	})
}

// stop: дальше этого шага проверка не пошла.
func (w *walk) stop(id string, took time.Duration, err error, text, note, total, brief, fix string) {
	w.r.Err = err
	if w.ctx.Err() != nil {
		w.r.Canceled, w.r.Stop, w.r.Text = true, id, "Проверка остановлена"
		w.tell(id, func(s *Step) { s.State, s.Text = Skipped, "Остановлено, ответа не ждали" })
	} else {
		w.r.Stop, w.r.Level, w.r.Text, w.r.Brief, w.r.Fix = id, report.Bad, total, brief, fix
		w.tell(id, func(s *Step) {
			s.State, s.Level, s.Text, s.Note, s.Ms, s.At = Failed, report.Bad, text, note, took.Milliseconds(), time.Now()
			if inspect.TimedOut(err) {
				s.State = Late
			}
		})
	}
	for _, s := range w.r.Steps {
		if s.State == Waiting || s.State == Asking {
			w.tell(s.ID, func(s *Step) {
				s.State, s.Text = Skipped, "Пропущен"
				if s.ID == TCP {
					s.Text = "Пропущено"
				}
			})
		}
	}
}

func (w *walk) lookup() []netip.Addr {
	w.ask(DNS)
	ctx, cancel := context.WithTimeout(w.ctx, w.o.Limits.DNS)
	defer cancel()
	start := time.Now()
	found, err := w.o.Lookup(ctx, w.r.Host)
	took := time.Since(start)
	var de *net.DNSError
	switch {
	case err == nil && len(found) > 0:
	case err != nil && inspect.TimedOut(err):
		w.stop(DNS, took, err, "Ответа нет "+ui.Short(w.o.Limits.DNS), "", "DNS не ответил", "DNS молчит", "Дело может быть в DNS этой машины: tim net check")
		return nil
	case err == nil || errors.As(err, &de) && de.IsNotFound:
		w.stop(DNS, took, err, "Адресов у имени нет", "", "Имя не нашлось в DNS", "нет в DNS", "Записи домена: tim dns "+w.r.Host)
		return nil
	default:
		w.stop(DNS, took, err, "DNS вернул ошибку: "+ui.Plain(ui.ShortErr(err)), "", "DNS ответил ошибкой", "ошибка DNS", "Записи домена: tim dns "+w.r.Host)
		return nil
	}
	list := mix(found)
	for _, a := range list {
		w.r.Addrs = append(w.r.Addrs, a.String())
	}
	text, note := list[0].String(), ""
	if len(list) > 1 {
		text, note = ui.Count(len(list), "адрес", "адреса", "адресов"), strings.Join(w.r.Addrs, ", ")
	}
	w.done(DNS, took, report.OK, text+" за "+ms(took), note)
	return list
}

// mix чередует IPv6 и IPv4, начиная с того, что резолвер поставил первым.
func mix(list []netip.Addr) []netip.Addr {
	var first, second, out []netip.Addr
	for _, a := range list {
		if a = a.Unmap(); a.Is4() == list[0].Unmap().Is4() {
			first = append(first, a)
		} else {
			second = append(second, a)
		}
	}
	for i := range max(len(first), len(second)) {
		if i < len(first) {
			out = append(out, first[i])
		}
		if i < len(second) {
			out = append(out, second[i])
		}
	}
	return out
}

func (w *walk) connect(list []netip.Addr) net.Conn {
	w.ask(TCP)
	w.ask(Route)
	ctx, cancel := context.WithTimeout(w.ctx, w.o.Limits.TCP)
	defer cancel()
	seen := &tries{errs: map[string]error{}, open: w.o.Dial}
	start := time.Now()
	conn, err := webnet.DialAny(ctx, seen.dial, "tcp", w.r.Addrs, "443")
	took := time.Since(start)
	if err != nil {
		if w.ctx.Err() == nil {
			w.unrouted(list[0], len(list))
		}
		text, total, brief := refusal(err, w.o.Limits.TCP)
		w.stop(TCP, took, err, text, seen.lost(), total, brief, "")
		return nil
	}
	local, peer := addrOf(conn.LocalAddr()), addrOf(conn.RemoteAddr())
	w.r.Peer = peer.String()
	note := ""
	if len(list) > 1 {
		note = "Адрес соединения: " + w.r.Peer
		if lost := seen.lost(); lost != "" {
			note += ". " + lost
		}
	}
	w.done(TCP, took, report.OK, "TCP 443 за "+ms(took), note)
	w.route(local, peer)
	return conn
}

func (w *walk) route(local, peer netip.Addr) {
	way := w.o.Way(local, peer)
	w.r.Way = &way
	l := report.Info
	if way.Iface == "" {
		l = report.Skip
	}
	w.r.Step(Route).Rule = w.o.Rule(peer)
	w.done(Route, 0, l, way.words(), way.Note)
}

// unrouted: без соединения фактического маршрута нет, есть только запись таблицы для одного из адресов.
func (w *walk) unrouted(a netip.Addr, all int) {
	note := "Таблица маршрутов ничего не говорит про " + a.String()
	if way := w.o.Way(netip.Addr{}, a); way.Iface != "" {
		note = "Только запись таблицы для " + a.String()
		if all > 1 {
			note += fmt.Sprintf(", одного из %d адресов", all)
		}
		note += ": " + way.words()
	}
	w.tell(Route, func(s *Step) {
		s.State, s.Text, s.Note = Skipped, "Неизвестен: соединения не было", note
	})
}

func (w Way) words() string {
	switch {
	case w.Iface == "":
		return "Система не сказала, куда ушло соединение"
	case w.Tunnel:
		return "через VPN, " + w.Iface
	}
	return "напрямую, " + w.Iface
}

func (t *tries) dial(ctx context.Context, network, address string) (net.Conn, error) {
	conn, err := t.open(ctx, network, address)
	if err != nil && !errors.Is(err, context.Canceled) {
		host, _, _ := net.SplitHostPort(address)
		t.mu.Lock()
		t.errs[host] = err
		t.mu.Unlock()
	}
	return conn, err
}

// lost: адреса, которые не ответили сами, а не были отменены более быстрым.
func (t *tries) lost() string {
	t.mu.Lock()
	defer t.mu.Unlock()
	if len(t.errs) == 0 {
		return ""
	}
	var list []string
	for a := range t.errs {
		list = append(list, a)
	}
	return "Не ответили: " + strings.Join(sorted(list), ", ")
}

func refusal(err error, limit time.Duration) (text, total, brief string) {
	switch {
	case errors.Is(err, syscall.ECONNREFUSED):
		return "Порт 443 закрыт: сервер отказал в соединении", "Сервер отказал в соединении", "порт закрыт"
	case inspect.TimedOut(err):
		return "Сервер не ответил за " + ui.Short(limit), "Таймаут соединения", "таймаут TCP"
	case errors.Is(err, syscall.ENETUNREACH), errors.Is(err, syscall.EHOSTUNREACH):
		return "До адреса нет пути с этой машины", "До сервера нет пути", "нет пути"
	}
	return "Соединиться не вышло: " + ui.Plain(ui.ShortErr(err)), "Соединения нет", "нет TCP"
}

func (w *walk) shake(raw net.Conn) *tls.Conn {
	w.ask(TLS)
	ctx, cancel := context.WithTimeout(w.ctx, w.o.Limits.TLS)
	defer cancel()
	cfg := webnet.TLS(w.r.Host, false)
	cfg.NextProtos = []string{"h2", "http/1.1"}
	conn := tls.Client(raw, cfg)
	start := time.Now()
	err := conn.HandshakeContext(ctx)
	took := time.Since(start)
	if err != nil {
		text, total, brief := w.tlsTrouble(err)
		w.stop(TLS, took, err, text, "", total, brief, "Подробнее: tim cert "+w.r.Host)
		return nil
	}
	st := conn.ConnectionState()
	w.r.Leaf, w.r.CertTill = st.PeerCertificates[0], st.PeerCertificates[0].NotAfter
	days := ui.DaysUntil(w.r.CertTill, time.Now())
	w.done(TLS, took, report.OK, "Сертификат принят за "+ms(took), fmt.Sprintf("%s, действует еще %d дн", tls.VersionName(st.Version), days))
	return conn
}

func (w *walk) tlsTrouble(err error) (text, total, brief string) {
	var bad *tls.CertificateVerificationError
	var inv x509.CertificateInvalidError
	switch {
	case inspect.TimedOut(err):
		return "Сертификат не получен за " + ui.Short(w.o.Limits.TLS), "Таймаут TLS", "таймаут TLS"
	case errors.As(err, &bad) && len(bad.UnverifiedCertificates) > 0:
		w.r.Leaf, w.r.CertTill = bad.UnverifiedCertificates[0], bad.UnverifiedCertificates[0].NotAfter
		if errors.As(err, &inv) && inv.Reason == x509.Expired {
			return "Сертификат просрочен: действовал до " + w.r.CertTill.Local().Format("2006-01-02"), "Сертификат просрочен", "сертификат"
		}
		return "Сертификат " + inspect.CertReason(err), "Сертификат не принят", "сертификат"
	case errors.Is(err, io.EOF), errors.Is(err, syscall.ECONNRESET), errors.Is(err, syscall.EPIPE):
		return "Сервер оборвал рукопожатие", "Сервер оборвал TLS", "TLS оборван"
	}
	return "Рукопожатие не вышло: " + ui.Plain(ui.ShortErr(err)), "Ошибка TLS", "ошибка TLS"
}

func (w *walk) request(conn *tls.Conn) {
	w.ask(HTTP)
	ctx, cancel := context.WithTimeout(w.ctx, w.o.Limits.HTTP)
	defer cancel()
	var once sync.Once
	t := &http.Transport{ForceAttemptHTTP2: true, DisableKeepAlives: true, DialTLSContext: func(context.Context, string, string) (net.Conn, error) {
		var out net.Conn
		once.Do(func() { out = conn })
		if out == nil {
			return nil, errors.New("сервер закрыл соединение")
		}
		return out, nil
	}}
	defer t.CloseIdleConnections()
	var first time.Time
	var sent atomic.Int64 // пишут и читают соединение разные горутины
	ctx = httptrace.WithClientTrace(ctx, &httptrace.ClientTrace{GotFirstResponseByte: func() { first = time.Now() },
		WroteRequest: func(httptrace.WroteRequestInfo) { sent.CompareAndSwap(0, time.Now().UnixNano()) }})
	start := time.Now()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, "https://"+w.r.Host+cmp.Or(w.o.Path, "/"), nil)
	var resp *http.Response
	if err == nil {
		webnet.Dress(req.Header)
		maps.Copy(req.Header, w.o.Header)
		if w.o.Mark != "" { // как переход внутри сайта: чужой referer часть сайтов не принимает
			req.Header.Set("Referer", "https://"+w.r.Host+"/?tim="+w.o.Mark)
		}
		resp, err = t.RoundTrip(req)
	}
	if err != nil {
		text, total, brief := "Сервер закрыл соединение без ответа", "Сервер не дал ответа", "HTTP оборван"
		if inspect.TimedOut(err) {
			text, total, brief = "Ответа нет "+ui.Short(w.o.Limits.HTTP), "Сайт не ответил на запрос", "таймаут HTTP"
		}
		w.stop(HTTP, time.Since(start), err, text, "Соединение и TLS в порядке, дело в самом сайте или его сервере", total, brief, "")
		return
	}
	defer func() { _ = resp.Body.Close() }()
	took := first.Sub(start)
	w.r.First = took
	if at := sent.Load(); at > 0 {
		w.r.First = max(0, min(took, first.Sub(time.Unix(0, at))))
	}
	stop := time.AfterFunc(pageLimit, cancel)
	defer stop.Stop()
	if guard.Worth(resp.StatusCode, resp.Header) {
		body := bufio.NewReaderSize(resp.Body, guard.Limit)
		head, _ := body.Peek(guard.Limit)
		w.r.Guard = guard.Look(resp.StatusCode, resp.Header, head)
		resp.Body = &peeked{body, resp.Body}
	}
	w.answer(resp, took)
	if w.o.Refusal && resp.StatusCode/100 == 4 {
		w.r.Refusal = readRefusal(resp)
	}
	if w.o.Page > 0 {
		w.r.Page = readPage(resp, w.o.Page)
	}
}

// peeked: тело, начало которого уже подсмотрели.
type peeked struct {
	io.Reader
	io.Closer
}

// readPage: тело длиннее limit или оборванное остается с пометкой, что это только начало.
func readPage(resp *http.Response, limit int64) *Page {
	p := &Page{Type: resp.Header.Get("Content-Type"), Robots: resp.Header.Values("X-Robots-Tag")}
	kind, _, _ := mime.ParseMediaType(p.Type)
	p.HTML = resp.StatusCode/100 == 2 && resp.Header.Get("Content-Encoding") == "" && (kind == "text/html" || kind == "application/xhtml+xml")
	if !p.HTML {
		return p
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, limit+1))
	// 206 - кусок страницы, хотя его не просили.
	p.Cut = err != nil || int64(len(data)) > limit || resp.StatusCode == http.StatusPartialContent
	p.Data = data[:min(int64(len(data)), limit)]
	return p
}

func (w *walk) answer(resp *http.Response, took time.Duration) {
	w.r.Status, w.r.Brief = resp.StatusCode, strconv.Itoa(resp.StatusCode)
	w.r.Cookie = len(resp.Header.Values("Set-Cookie")) > 0
	if loc, err := resp.Location(); err == nil && resp.StatusCode/100 == 3 {
		w.r.Redirect = (&url.URL{Scheme: loc.Scheme, Host: loc.Host}).String()
		page := cmp.Or(loc.EscapedPath(), "/")
		if loc.RawQuery != "" {
			page += "?" + loc.RawQuery
		}
		if simplePage.MatchString(page) {
			w.r.Next = page
		}
	}
	text, note := fmt.Sprintf("%d за %s", resp.StatusCode, ms(took)), ""
	switch {
	case w.r.Guard != nil:
		w.r.Level, w.r.Text, w.r.Brief = report.Info, w.r.Guard.Said(), "защита "+w.r.Guard.Name
		w.r.Fix = "Сам сайт за ней отсюда не виден, открыть его в браузере"
		note = "Ответила защита от роботов, а не сайт"
		if w.r.Guard.Wall {
			w.r.Level = report.Warn
		}
	case resp.StatusCode >= 500:
		w.r.Level, w.r.Text = report.Bad, fmt.Sprintf("Сервер отвечает ошибкой %d", resp.StatusCode)
		w.r.Fix = "Сеть и сертификат в порядке, причина на сервере: tim why " + w.r.Host
	case resp.StatusCode >= 400:
		w.r.Level, w.r.Text = report.Warn, fmt.Sprintf("Сайт отвечает, но кодом %d", resp.StatusCode)
	case w.r.Redirect != "":
		w.r.Level, w.r.Text = report.OK, "Отвечает и отправляет на "+w.r.Redirect
		note = "Проверка туда не ходила: шаги выше только про " + w.r.Host
	default:
		w.r.Level, w.r.Text = report.OK, fmt.Sprintf("Открывается, ответ %d", resp.StatusCode)
	}
	w.done(HTTP, took, w.r.Level, text, note)
}

func ms(d time.Duration) string {
	if d >= 10*time.Second {
		return ui.Short(d)
	}
	return fmt.Sprintf("%d мс", max(d.Milliseconds(), 1))
}
