package inspect

import (
	"context"
	"maps"
	"net"
	"strings"
	"sync"
	"testing"

	"golang.org/x/net/dns/dnsmessage"

	"github.com/TimurTurdyev/tim/internal/level"
)

func levels(fs []Finding) string {
	var out []string
	for _, f := range fs {
		word, _ := f.Level.MarshalText()
		out = append(out, string(word))
	}
	return strings.Join(out, ",")
}

func TestAnalyzeSPF(t *testing.T) {
	cases := []struct {
		txt  []string
		want string
	}{
		{nil, "bad"},
		{[]string{"google-site-verification=x", "v=spf1 include:_spf.google.com -all"}, "ok"},
		{[]string{"v=spf1 mx ~all"}, "ok"},
		{[]string{"v=spf1 +all"}, "bad"},
		{[]string{"v=spf1 a mx"}, "warn"},
		{[]string{"v=spf1 redirect=_spf.example.com"}, ""},
		{[]string{"v=spf1 -all", "v=spf1 ~all"}, "bad"},
		{[]string{"v=spf1 include:a include:b include:c include:d include:e include:f a mx include:g include:h include:i ~all"}, "ok,warn"},
	}
	for _, c := range cases {
		if _, fs := AnalyzeSPF(c.txt); levels(fs) != c.want {
			t.Errorf("%v: %s", c.txt, levels(fs))
		}
	}
}

func TestAnalyzeDMARC(t *testing.T) {
	cases := []struct {
		txt  []string
		want string
	}{
		{nil, "bad"},
		{[]string{"v=DMARC1; p=reject; rua=mailto:d@example.com"}, "ok"},
		{[]string{"v=DMARC1; p=none"}, "warn,info"},
		{[]string{"v=DMARC1; p=quarantine; pct=25; rua=mailto:x@y"}, "ok,warn"},
		{[]string{"v=DMARC1; rua=mailto:x@y"}, "bad"},
		{[]string{"v=DMARC1; p=reject; p=none"}, "bad"},
		{[]string{"v=DMARC10; p=reject"}, "bad"},
		{[]string{"v=DMARC1other", "v=DMARC1 ; p=reject; rua=mailto:x@y"}, "ok"},
		{[]string{"v=DMARC1; p=reject", "v=DMARC1; p=none"}, "bad"},
		{[]string{"verify=1", "v=DMARC1; p=reject; rua=mailto:x@y"}, "ok"},
	}
	for _, c := range cases {
		if _, fs := AnalyzeDMARC(c.txt); levels(fs) != c.want {
			t.Errorf("%v: %s", c.txt, levels(fs))
		}
	}
}

// dnsAnswer: ответ на вопрос query; коды и записи TXT - по имени, чего в них нет, того нет и в DNS.
func dnsAnswer(query []byte, codes map[string]dnsmessage.RCode, txt map[string]string) []byte {
	var p dnsmessage.Parser
	h, _ := p.Start(query)
	q, _ := p.Question()
	name := strings.TrimSuffix(q.Name.String(), ".")
	code := dnsmessage.RCodeSuccess
	if q.Type == dnsmessage.TypeTXT {
		if failed, ok := codes[name]; ok {
			code = failed
		} else if txt[name] == "" {
			code = dnsmessage.RCodeNameError
		}
	}
	b := dnsmessage.NewBuilder(nil, dnsmessage.Header{ID: h.ID, Response: true, RecursionAvailable: true, RCode: code})
	_ = b.StartQuestions()
	_ = b.Question(q)
	_ = b.StartAnswers()
	head := dnsmessage.ResourceHeader{Name: q.Name, Class: dnsmessage.ClassINET}
	switch {
	case code != dnsmessage.RCodeSuccess:
	case q.Type == dnsmessage.TypeMX:
		_ = b.MXResource(head, dnsmessage.MXResource{Pref: 10, MX: dnsmessage.MustNewName("mx.example.com.")})
	case q.Type == dnsmessage.TypeTXT:
		_ = b.TXTResource(head, dnsmessage.TXTResource{TXT: []string{txt[name]}})
	}
	msg, _ := b.Finish()
	return msg
}

// Регрессия: сбой DNS на TXT выглядел как "нет SPF". "Записи нет" - ответ, сбой - нет.
func TestMailCheckUnread(t *testing.T) {
	conn, err := net.ListenPacket("udp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = conn.Close() }()
	const zone, dmarc, dkim = "example.com", "_dmarc.example.com", "mail._domainkey.example.com"
	good := map[string]string{zone: "v=spf1 mx ~all", dmarc: "v=DMARC1; p=reject; rua=mailto:d@example.com", dkim: "v=DKIM1; p=AAAA"}
	without := func(names ...string) map[string]string {
		m := maps.Clone(good)
		for _, n := range names {
			delete(m, n)
		}
		return m
	}
	fail := func(name string) map[string]dnsmessage.RCode {
		return map[string]dnsmessage.RCode{name: dnsmessage.RCodeServerFailure}
	}
	cases := []struct {
		name    string
		codes   map[string]dnsmessage.RCode
		txt     map[string]string
		level   level.Level
		reasons string
	}{
		{"все есть", nil, good, level.OK, ""},
		{"SPF нет", nil, without(zone), level.Bad, "нет SPF"},
		{"SPF не ответил", fail(zone), good, level.Skip, "SPF не прочитан"},
		{"DMARC не ответил", fail(dmarc), good, level.Skip, "DMARC не прочитан"},
		{"DKIM не ответил", fail(dkim), good, level.Skip, "DKIM не прочитан"},
		{"DMARC не ответил, DKIM нет", fail(dmarc), without(dkim), level.Warn, "DKIM на частых селекторах не найден, DMARC не прочитан"},
	}
	var mu sync.Mutex
	now := cases[0]
	go func() {
		buf := make([]byte, 1500)
		for {
			n, from, err := conn.ReadFrom(buf)
			if err != nil {
				return
			}
			mu.Lock()
			_, _ = conn.WriteTo(dnsAnswer(buf[:n], now.codes, now.txt), from)
			mu.Unlock()
		}
	}()
	r := &net.Resolver{PreferGo: true, Dial: func(ctx context.Context, _, _ string) (net.Conn, error) {
		return (&net.Dialer{}).DialContext(ctx, "udp", conn.LocalAddr().String())
	}}
	for _, c := range cases {
		mu.Lock()
		now = c
		mu.Unlock()
		m := mailCheck(r, zone, []string{"mail"})
		if got, why := m.Verdict(); got != c.level || strings.Join(why, ", ") != c.reasons {
			t.Errorf("%s: %v %q, непрочитанное %v", c.name, got, why, m.Unread)
		}
	}
}
