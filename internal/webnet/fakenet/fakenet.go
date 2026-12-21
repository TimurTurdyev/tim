// Package fakenet: подставные сайты для проверок tim. Настоящие рукопожатие и HTTP идут внутри программы, наружу
// не уходит ничего.
package fakenet

import (
	"bytes"
	"compress/gzip"
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"errors"
	"fmt"
	"io"
	"log"
	"math/big"
	"net"
	"net/http"
	"net/netip"
	"os"
	"slices"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/TimurTurdyev/tim/internal/webnet"
)

// Виды отказа. Пусто - шаг проходит.
const (
	Hang    = "hang"
	Refused = "refused"
	Cut     = "cut"
	Expired = "expired"
	Alien   = "alien" // сертификат на другое имя
	Fail    = "fail"
	Gone    = "gone" // DNS: такого имени нет
)

// local: адрес, с которого будто бы ушло соединение.
var local = netip.MustParseAddr("198.51.100.2")

// Site: как ведет себя сайт. Dead - адреса, до которых соединение не доходит.
type Site struct {
	Addrs    []string `json:"addrs"`
	Dead     []string `json:"dead,omitempty"`
	DNS      string   `json:"dns,omitempty"`
	TCP      string   `json:"tcp,omitempty"`
	TLS      string   `json:"tls,omitempty"`
	HTTP     string   `json:"http,omitempty"`
	Status   int      `json:"status,omitempty"`
	Location string   `json:"location,omitempty"`
	Days     int      `json:"days,omitempty"`   // сколько еще действует сертификат
	Serial   int      `json:"serial,omitempty"` // другой номер - другой сертификат с теми же данными

	// Тело ответа. BodyEnd - чем кончается его вторая половина: hang или cut.
	Body    string            `json:"body,omitempty"`
	BodyEnd string            `json:"body_end,omitempty"`
	Heads   map[string]string `json:"heads,omitempty"`
	Gzip    bool              `json:"gzip,omitempty"`

	// Остальное видно только прямым вопросам DNS. MX - "10 mx.example.", CAA - "issue ca.example" или с флагами впереди, Deaf - какой вопрос
	// чем кончается: hang, fail или gone.
	CNAME string            `json:"cname,omitempty"`
	MX    []string          `json:"mx,omitempty"`
	NS    []string          `json:"ns,omitempty"`
	TXT   []string          `json:"txt,omitempty"`
	CAA   []string          `json:"caa,omitempty"`
	Zone  string            `json:"zone,omitempty"`
	Deaf  map[string]string `json:"deaf,omitempty"`
	TTL   uint32            `json:"ttl,omitempty"`   // пусто - 60
	DMARC []string          `json:"dmarc,omitempty"` // TXT у _dmarc.<имя>; пусто - такого имени нет
}

// Wait останавливает шаг stage сайта host, пока проверка этого хочет; nil - не останавливать.
type Wait func(ctx context.Context, host, stage string) error

type fake struct {
	sites func() map[string]Site
	wait  Wait
	ca    *x509.Certificate
	key   *ecdsa.PrivateKey
	certs sync.Map // выданные: у сайта сертификат один, пока его не меняли
}

type conn struct {
	net.Conn
	from, to net.Addr
}

// one: слушатель на одно соединение.
type one struct {
	conn net.Conn
	once sync.Once
	done chan struct{}
}

// New: сеть, в которой есть только sites; о них спрашивают на каждом шаге заново.
func New(sites func() map[string]Site, wait Wait) (webnet.Net, error) {
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return webnet.Net{}, err
	}
	t := &x509.Certificate{SerialNumber: big.NewInt(1), Subject: pkix.Name{CommonName: "Fake CA"}, IsCA: true, BasicConstraintsValid: true,
		NotBefore: time.Now().Add(-1000 * 24 * time.Hour), NotAfter: time.Now().Add(1000 * 24 * time.Hour), KeyUsage: x509.KeyUsageCertSign}
	raw, err := x509.CreateCertificate(rand.Reader, t, t, key.Public(), key)
	if err != nil {
		return webnet.Net{}, err
	}
	ca, err := x509.ParseCertificate(raw)
	if err != nil {
		return webnet.Net{}, err
	}
	if wait == nil {
		wait = func(context.Context, string, string) error { return nil }
	}
	f := &fake{sites: sites, wait: wait, ca: ca, key: key}
	roots := x509.NewCertPool()
	roots.AddCert(ca)
	return webnet.Net{Dial: f.dial, Lookup: f.lookup, Roots: roots, DNS: f.answer}, nil
}

func (f *fake) lookup(ctx context.Context, host string) ([]netip.Addr, error) {
	if err := f.wait(ctx, host, "dns"); err != nil {
		return nil, err
	}
	s, ok := f.sites()[host]
	switch {
	case s.DNS == Hang:
		<-ctx.Done()
		return nil, &net.DNSError{Err: "i/o timeout", Name: host, IsTimeout: true}
	case s.DNS == Fail:
		return nil, &net.DNSError{Err: "server misbehaving", Name: host, IsTemporary: true}
	case !ok:
		return nil, &net.DNSError{Err: "no such host", Name: host, IsNotFound: true}
	}
	var out []netip.Addr
	for _, a := range s.Addrs {
		out = append(out, netip.MustParseAddr(a))
	}
	return out, nil
}

func (f *fake) dial(ctx context.Context, network, address string) (net.Conn, error) {
	name, port, err := net.SplitHostPort(address)
	if err != nil {
		return nil, err
	}
	deny := func(err error) error { return &net.OpError{Op: "dial", Net: network, Err: err} }
	for host, s := range f.sites() {
		at := name
		switch {
		case host == name && len(s.Addrs) > 0:
			// Как настоящий набор по имени: молчащий адрес уступает следующему.
			at = s.Addrs[max(0, slices.IndexFunc(s.Addrs, func(a string) bool { return !slices.Contains(s.Dead, a) }))]
		case !slices.Contains(s.Addrs, name):
			continue
		}
		if err := f.wait(ctx, host, "tcp"); err != nil {
			return nil, deny(err)
		}
		switch {
		case port != "443" || s.TCP == Refused:
			return nil, deny(os.NewSyscallError("connect", syscall.ECONNREFUSED))
		case s.TCP == Hang || slices.Contains(s.Dead, at):
			<-ctx.Done()
			return nil, deny(ctx.Err())
		}
		near, far, err := pair()
		if err != nil {
			return nil, deny(err)
		}
		go f.serve(host, s, far)
		return conn{near, addr(local, 50000), addr(netip.MustParseAddr(at), 443)}, nil
	}
	return nil, deny(os.NewSyscallError("connect", syscall.ENETUNREACH))
}

// pair: соединение внутри программы. В отличие от net.Pipe с буфером: обе стороны TLS пишут одновременно.
func pair() (near, far net.Conn, err error) {
	fds, err := syscall.Socketpair(syscall.AF_UNIX, syscall.SOCK_STREAM, 0)
	if err != nil {
		return nil, nil, err
	}
	var ends [2]net.Conn
	for i, fd := range fds {
		file := os.NewFile(uintptr(fd), "pair")
		c, fail := net.FileConn(file)
		_ = file.Close()
		ends[i], err = c, errors.Join(err, fail)
	}
	return ends[0], ends[1], err
}

func addr(a netip.Addr, port uint16) net.Addr {
	return net.TCPAddrFromAddrPort(netip.AddrPortFrom(a, port))
}

func (c conn) LocalAddr() net.Addr  { return c.from }
func (c conn) RemoteAddr() net.Addr { return c.to }

func (f *fake) serve(host string, s Site, raw net.Conn) {
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	if f.wait(ctx, host, "tls") != nil || s.TLS == Cut {
		_ = raw.Close()
		return
	}
	if s.TLS == Hang {
		buf := make([]byte, 4096)
		for {
			if _, err := raw.Read(buf); err != nil {
				return
			}
		}
	}
	cert, err := f.cert(host, s)
	if err != nil {
		_ = raw.Close()
		return
	}
	l := &one{conn: tls.Server(raw, &tls.Config{Certificates: []tls.Certificate{cert}, MinVersion: tls.VersionTLS12}), done: make(chan struct{})}
	server := &http.Server{ReadHeaderTimeout: time.Minute, ErrorLog: log.New(io.Discard, "", 0), ConnState: func(_ net.Conn, st http.ConnState) {
		if st == http.StateClosed || st == http.StateHijacked {
			l.once.Do(func() { close(l.done) })
		}
	}, Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if f.wait(r.Context(), host, "http") != nil || s.HTTP == Cut {
			panic(http.ErrAbortHandler)
		}
		if s.HTTP == Hang {
			<-r.Context().Done()
			return
		}
		if s.Location != "" {
			w.Header().Set("Location", s.Location)
		}
		s.write(w, r)
	})}
	_ = server.Serve(l)
}

func (s Site) write(w http.ResponseWriter, r *http.Request) {
	for k, v := range s.Heads {
		w.Header().Set(k, v)
	}
	body := []byte(s.Body)
	if s.Body != "" && w.Header().Get("Content-Type") == "" {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
	}
	if s.Gzip && strings.Contains(r.Header.Get("Accept-Encoding"), "gzip") {
		var b bytes.Buffer
		z := gzip.NewWriter(&b)
		_, _ = z.Write(body)
		_ = z.Close()
		body = b.Bytes()
		w.Header().Set("Content-Encoding", "gzip")
	}
	w.WriteHeader(max(s.Status, http.StatusOK))
	if s.BodyEnd == "" {
		_, _ = w.Write(body)
		return
	}
	_, _ = w.Write(body[:len(body)/2])
	_ = http.NewResponseController(w).Flush()
	if s.BodyEnd == Hang {
		<-r.Context().Done()
	}
	panic(http.ErrAbortHandler)
}

func (f *fake) cert(host string, s Site) (tls.Certificate, error) {
	days := s.Days
	if days == 0 {
		days = 60
	}
	if s.TLS == Expired {
		days = -12
	}
	if s.TLS == Alien {
		host = "alien.invalid"
	}
	id := fmt.Sprint(host, days, s.Serial)
	if c, ok := f.certs.Load(id); ok {
		return c.(tls.Certificate), nil
	}
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return tls.Certificate{}, err
	}
	t := &x509.Certificate{SerialNumber: big.NewInt(time.Now().UnixNano()), Subject: pkix.Name{CommonName: host}, DNSNames: []string{host},
		NotBefore: time.Now().Add(-90 * 24 * time.Hour), NotAfter: time.Now().Add(time.Duration(days)*24*time.Hour - time.Hour)}
	raw, err := x509.CreateCertificate(rand.Reader, t, f.ca, key.Public(), f.key)
	c, _ := f.certs.LoadOrStore(id, tls.Certificate{Certificate: [][]byte{raw}, PrivateKey: key})
	return c.(tls.Certificate), err
}

// Accept отдает соединение один раз, потом ждет, пока оно закроется.
func (l *one) Accept() (net.Conn, error) {
	if c := l.conn; c != nil {
		l.conn = nil
		return c, nil
	}
	<-l.done
	return nil, errors.New("соединение закрыто")
}

func (l *one) Close() error   { return nil }
func (l *one) Addr() net.Addr { return addr(local, 443) }
