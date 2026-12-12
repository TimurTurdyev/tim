// Package inspect: проверки сертификата, DNS, портов, регистрации домена и сайта; только чтение по сети.
package inspect

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"fmt"
	"net"
	"sort"
	"strings"
	"time"

	"github.com/TimurTurdyev/tim/internal/dnsq"
	"github.com/TimurTurdyev/tim/internal/ui"
	"github.com/TimurTurdyev/tim/internal/webnet"
)

const Timeout = 5 * time.Second

type CertInfo struct {
	Version   string
	Chain     []*x509.Certificate
	VerifyErr error
}

func (c *CertInfo) Leaf() *x509.Certificate { return c.Chain[0] }

// Cert снимает сертификат; при ошибке проверки цепочки повторяет без проверки, чтобы показать, что там.
func Cert(host, port string) (*CertInfo, error) {
	addr := net.JoinHostPort(host, port)
	st, err := handshake(host, addr, false)
	var verifyErr error
	if err != nil {
		var cv *tls.CertificateVerificationError
		if !errors.As(err, &cv) {
			return nil, err
		}
		verifyErr = err
		if st, err = handshake(host, addr, true); err != nil {
			return nil, err
		}
	}
	return &CertInfo{Version: tls.VersionName(st.Version), Chain: st.PeerCertificates, VerifyErr: verifyErr}, nil
}

// handshake: соединение и рукопожатие вместе укладываются в Timeout.
func handshake(host, addr string, insecure bool) (tls.ConnectionState, error) {
	ctx, cancel := context.WithTimeout(context.Background(), Timeout)
	defer cancel()
	raw, err := webnet.DialContext(ctx, "tcp", addr)
	if err != nil {
		return tls.ConnectionState{}, err
	}
	conn := tls.Client(raw, webnet.TLS(host, insecure))
	defer func() { _ = conn.Close() }()
	if err := conn.HandshakeContext(ctx); err != nil {
		return tls.ConnectionState{}, err
	}
	return conn.ConnectionState(), nil
}

// TimedOut: ответа не дождались - что на той стороне, неизвестно.
func TimedOut(err error) bool {
	var ne net.Error
	return errors.Is(err, context.DeadlineExceeded) || errors.As(err, &ne) && ne.Timeout()
}

// CertReason: почему сертификат не прошёл проверку, словами.
func CertReason(err error) string {
	var inv x509.CertificateInvalidError
	var host x509.HostnameError
	var unknown x509.UnknownAuthorityError
	switch {
	case errors.As(err, &inv) && inv.Reason == x509.Expired:
		return "истёк"
	case errors.As(err, &host):
		return "выдан не на этот домен"
	case errors.As(err, &unknown):
		return "выдан неизвестным центром, похоже на самоподписанный"
	}
	return "не прошёл проверку: " + ui.Plain(ui.ShortErr(err))
}

type Record struct {
	Type  string
	Value string
}

// DNS собирает A, AAAA, CNAME, MX, NS, TXT; server - "1.1.1.1" или пусто для системного резолвера.
func DNS(host, server string) []Record {
	r := dnsq.Resolver()
	if server != "" {
		if !strings.Contains(server, ":") {
			server += ":53"
		}
		r = &net.Resolver{PreferGo: true, Dial: func(ctx context.Context, network, _ string) (net.Conn, error) {
			return (&net.Dialer{Timeout: Timeout}).DialContext(ctx, network, server)
		}}
	}
	ctx, cancel := context.WithTimeout(context.Background(), Timeout)
	defer cancel()
	var out []Record
	if ips, err := r.LookupIPAddr(ctx, host); err == nil {
		for _, ip := range ips {
			t := "A"
			if ip.IP.To4() == nil {
				t = "AAAA"
			}
			out = append(out, Record{t, ip.IP.String()})
		}
	}
	if cn, err := r.LookupCNAME(ctx, host); err == nil && strings.TrimSuffix(cn, ".") != strings.TrimSuffix(host, ".") {
		out = append(out, Record{"CNAME", strings.TrimSuffix(cn, ".")})
	}
	if mx, err := r.LookupMX(ctx, host); err == nil {
		for _, m := range mx {
			h := strings.TrimSuffix(m.Host, ".")
			if h == "" {
				out = append(out, Record{"MX", "почты нет (null MX)"})
				continue
			}
			out = append(out, Record{"MX", fmt.Sprintf("%s %d", h, m.Pref)})
		}
	}
	if ns, err := r.LookupNS(ctx, host); err == nil {
		for _, n := range ns {
			out = append(out, Record{"NS", strings.TrimSuffix(n.Host, ".")})
		}
	}
	if txt, err := r.LookupTXT(ctx, host); err == nil {
		for _, t := range txt {
			out = append(out, Record{"TXT", ui.Plain(t)})
		}
	}
	order := map[string]int{"A": 0, "AAAA": 1, "CNAME": 2, "MX": 3, "NS": 4, "TXT": 5}
	sort.SliceStable(out, func(i, j int) bool { return order[out[i].Type] < order[out[j].Type] })
	return out
}
