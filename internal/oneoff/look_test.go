package oneoff

import (
	"context"
	"net/netip"
	"strings"
	"testing"
	"time"

	"github.com/TimurTurdyev/tim/internal/webnet"
	"github.com/TimurTurdyev/tim/internal/webnet/fakenet"
	"github.com/TimurTurdyev/tim/report"
)

const host = "client.invalid"

func network(t *testing.T, s *fakenet.Site, asked *[]string) {
	t.Helper()
	n, err := fakenet.New(func() map[string]fakenet.Site {
		if s == nil {
			return nil
		}
		return map[string]fakenet.Site{host: *s}
	}, func(_ context.Context, name, stage string) error {
		if asked != nil && !strings.HasPrefix(stage, "ask-") {
			*asked = append(*asked, stage)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	webnet.Use(n)
	t.Cleanup(func() { webnet.Use(webnet.Net{}) })
}

func look(t *testing.T, s *fakenet.Site) Look {
	t.Helper()
	network(t, s, nil)
	l, ok := Run(t.Context(), host, Ask{}, func(Look) {})
	if !ok {
		t.Fatal("проверка не дошла до конца")
	}
	return l
}

func TestVerdict(t *testing.T) {
	addrs := []string{"192.0.2.17"}
	cases := []struct {
		name  string
		site  *fakenet.Site
		key   string
		level report.Level
		sure  bool
	}{
		{"имени нет", nil, "missing", report.Bad, true},
		{"адреса нет", &fakenet.Site{}, "noaddr", report.Bad, true},
		{"CNAME в пустоту", &fakenet.Site{CNAME: "gone.invalid"}, "cname", report.Bad, true},
		{"адреса внутренние", &fakenet.Site{Addrs: []string{"10.1.2.3", "fd00::1"}}, "inner", report.Bad, true},
		{"DNS молчит", &fakenet.Site{Deaf: map[string]string{"A": "fail"}}, "dns-error", report.Warn, false},
		{"адрес есть, AAAA не ответил", &fakenet.Site{Addrs: addrs, Deaf: map[string]string{"AAAA": "fail"}}, "open 200", report.OK, true},
		{"имя то есть, то нет", &fakenet.Site{Deaf: map[string]string{"A": "gone"}}, "split", report.Warn, false},
		{"противоречие не прячет ответ сайта", &fakenet.Site{Addrs: addrs, Deaf: map[string]string{"MX": "gone"}}, "open 200", report.OK, true},
		{"порт закрыт", &fakenet.Site{Addrs: addrs, TCP: "refused"}, "refused", report.Bad, true},
		{"сертификат просрочен", &fakenet.Site{Addrs: addrs, TLS: "expired"}, "cert-expired", report.Bad, true},
		{"чужой сертификат", &fakenet.Site{Addrs: addrs, TLS: "alien"}, "cert-name", report.Bad, true},
		{"503", &fakenet.Site{Addrs: addrs, Status: 503}, "error 503", report.Bad, true},
		{"404", &fakenet.Site{Addrs: addrs, Status: 404}, "nopage 404", report.Warn, true},
		{"451", &fakenet.Site{Addrs: addrs, Status: 451}, "rejected 451", report.Warn, true},
		{"на http", &fakenet.Site{Addrs: addrs, Status: 301, Location: "http://" + host + "/"}, "plain " + host, report.Warn, true},
		{"на внутренний", &fakenet.Site{Addrs: addrs, Status: 302, Location: "https://192.168.1.5/admin?key=x"}, "home 192.168.1.5", report.Bad, true},
		{"на другой порт", &fakenet.Site{Addrs: addrs, Status: 301, Location: "https://" + host + ":8443/"}, "moved https " + host + ":8443", report.OK, true},
		{"на внешний IPv6 с портом", &fakenet.Site{Addrs: addrs, Status: 301, Location: "https://[2001:db8::1]:8443/"}, "moved https [2001:db8::1]:8443", report.OK, true},
		{"на внешний IPv6", &fakenet.Site{Addrs: addrs, Status: 301, Location: "https://[2001:db8::1:8443]/"}, "moved https 2001:db8::1:8443", report.OK, true},
		{"на обычный порт", &fakenet.Site{Addrs: addrs, Status: 301, Location: "https://" + host + ":443/a"}, "moved https " + host, report.OK, true},
		{"внутренний адрес, AAAA не ответил", &fakenet.Site{Addrs: []string{"10.0.0.8"}, Deaf: map[string]string{"AAAA": "fail"}}, "unknown", report.Warn, false},
		{"проверка на робота", &fakenet.Site{Addrs: addrs, Status: 401, Body: `<script src="/__qrator/qauth.js"></script>`}, "guard Qrator", report.Info, true},
		{"проверка на робота кодом 200", &fakenet.Site{Addrs: addrs, Heads: map[string]string{"X-Sp-Crid": "1:1"}, Body: "<js-challenge-loader></js-challenge-loader>"}, "guard Servicepipe", report.Info, true},
		{"отказ защиты", &fakenet.Site{Addrs: addrs, Status: 403, Body: "<title>Attention Required! | Cloudflare</title>"}, "wall Cloudflare", report.Warn, true},
		{"на www", &fakenet.Site{Addrs: addrs, Status: 301, Location: "https://www." + host + "/?key=x"}, "moved https www." + host, report.OK, true},
	}
	for _, c := range cases {
		l := look(t, c.site)
		if v := l.Verdict; v.Key != c.key || v.Level != c.level || v.Sure != c.sure {
			t.Errorf("%s: %+v", c.name, v)
		}
		if plainWords[l.Verdict.class()].said == "" {
			t.Errorf("%s: клиенту нечего сказать", c.name)
		}
	}
}

// Внутренний адрес рядом с внешним: соединение идет только с внешним.
func TestOnlyPublic(t *testing.T) {
	network(t, &fakenet.Site{Addrs: []string{"192.0.2.17", "192.168.0.9"}, Dead: []string{"192.0.2.17"}, TCP: "refused"}, nil)
	l, _ := Run(t.Context(), host, Ask{}, func(Look) {})
	if len(l.Notes) != 1 || len(l.web.Addrs) != 1 || l.web.Addrs[0] != "192.0.2.17" {
		t.Fatalf("%+v %v", l.Notes, l.web.Addrs)
	}
	for addr, want := range map[string]bool{"192.0.2.17": true, "2001:db8::1": true, "127.0.0.1": false, "10.0.0.1": false, "100.64.0.1": false, "169.254.1.1": false,
		"0.0.0.0": false, "198.18.0.1": false, "::1": false, "fe80::1": false, "fd00::1": false, "::ffff:10.0.0.1": false, "64:ff9b::a00:1": false, "2002:a00:1::": false, "224.0.0.1": false} {
		if Public(netip.MustParseAddr(addr)) != want {
			t.Errorf("%s: %v", addr, !want)
		}
	}
}

func TestCompare(t *testing.T) {
	base := fakenet.Site{Addrs: []string{"192.0.2.17", "192.0.2.18"}, MX: []string{"10 a.post.invalid.", "20 b.post.invalid."}, CAA: []string{"issue ca.invalid"}, TXT: []string{"v=spf1 ~all"}}
	names := func(d *Diff) string {
		var out []string
		for _, c := range d.Changes {
			out = append(out, c.Name)
		}
		return strings.Join(out, " ")
	}
	was := look(t, &base)
	// Каждый запуск fakenet выпускает новый сертификат, здесь он ни при чем.
	again := func(change func(*fakenet.Site)) *Diff {
		s := base
		change(&s)
		now := look(t, &s)
		if now.Cert != nil {
			now.Cert = was.Cert
		}
		return Compare(was, now)
	}
	cases := []struct {
		name            string
		change          func(*fakenet.Site)
		changes, unsure string
	}{
		{"порядок", func(s *fakenet.Site) {
			s.Addrs, s.MX = []string{"192.0.2.18", "192.0.2.17"}, []string{"20 b.post.invalid.", "10 A.post.invalid."}
		}, "", ""},
		{"приоритет MX", func(s *fakenet.Site) { s.MX = []string{"0 a.post.invalid.", "20 b.post.invalid."} }, "MX", ""},
		{"флаги CAA", func(s *fakenet.Site) { s.CAA = []string{"128 issue ca.invalid"} }, "CAA", ""},
		{"DNS молчит", func(s *fakenet.Site) { s.Deaf = map[string]string{"MX": "fail"} }, "", "MX: ответа не было сейчас"},
		{"ошибка сервера", func(s *fakenet.Site) { s.Status = 500 }, "Сайт", ""},
	}
	for _, c := range cases {
		d := again(c.change)
		if names(d) != c.changes || strings.Join(d.Unsure, "; ") != c.unsure {
			t.Errorf("%s: %q %q", c.name, names(d), d.Unsure)
		}
	}
	other := was
	other.Host = "other.invalid"
	if Compare(was, other) != nil {
		t.Error("сравнились разные имена")
	}
	if d := again(func(s *fakenet.Site) { s.Addrs = []string{"192.0.2.99"} }); strings.Contains(Letter(was, d), "настройк") || !strings.Contains(Letter(was, d), "DNS назвал другой адрес") {
		t.Error(Letter(was, d))
	}
}

// Зона цели CNAME и ответ, которого через прокси не было, проверяемому имени не приписываются.
func TestPartsKeepToName(t *testing.T) {
	l := look(t, &fakenet.Site{Addrs: []string{"192.0.2.17"}, CNAME: "edge.provider.invalid", Zone: "provider.invalid"})
	if dns := l.Parts[2]; l.Zone != "" || strings.Contains(dns.Title+dns.Note, "provider") {
		t.Errorf("%q %+v", l.Zone, dns)
	}
	l.web.Proxy, l.web.Stop = true, ""
	if site := l.sitePart(); strings.Contains(strings.Join(site.Lines, "\n"), "отвечает") {
		t.Errorf("%+v", site)
	}
}

func TestCompareCertSameDay(t *testing.T) {
	till := time.Date(2027, 2, 22, 9, 0, 0, 0, time.Local)
	was := look(t, &fakenet.Site{Addrs: []string{"192.0.2.17"}})
	now := was
	was.Cert, now.Cert = &Cert{Till: till, Issuer: "Fake CA"}, &Cert{Till: till.Add(40 * time.Second), Issuer: "Fake CA"}
	for _, c := range Compare(was, now).Changes {
		if c.Name == certName && c.Was[0] != c.Now[0] {
			return
		}
	}
	t.Error("новый сертификат с тем же днем не отличить от прежнего")
}

func TestLetterKeepsSecrets(t *testing.T) {
	was := look(t, &fakenet.Site{Addrs: []string{"192.0.2.17", "10.0.0.8"}, TLS: "expired", TXT: []string{"site-verification=SECRET"}, NS: []string{"ns1.names.invalid."}})
	now := look(t, &fakenet.Site{Addrs: []string{"192.0.2.18"}, MX: []string{"10 mx.post.invalid."}, Status: 302, Location: "https://TOKEN.invalid/SECRET", TXT: []string{"v=spf1 a", "v=spf1 b SECRET"}})
	text := Letter(now, Compare(was, now))
	for _, no := range []string{"SECRET", "token", "192.0.2", "10.0.0", "post.invalid", "names.invalid", "302", "VPN", "utun"} {
		if strings.Contains(text, no) {
			t.Errorf("%q в тексте клиенту:\n%s", no, text)
		}
	}
	for _, yes := range []string{host, "просрочен", "было: Сертификат", "письма"} {
		if !strings.Contains(text, yes) {
			t.Errorf("нет %q:\n%s", yes, text)
		}
	}
}

// Остановленная проверка кончается сразу и итога не дает.
func TestStopped(t *testing.T) {
	network(t, &fakenet.Site{Deaf: map[string]string{"A": "hang"}}, nil)
	ctx, stop := context.WithCancel(t.Context())
	time.AfterFunc(50*time.Millisecond, stop)
	start := time.Now()
	if _, ok := Run(ctx, host, Ask{}, func(Look) {}); ok || time.Since(start) > time.Second {
		t.Fatal("остановка не сработала")
	}
}
