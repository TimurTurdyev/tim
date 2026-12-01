package dnsq

import (
	"errors"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"slices"
	"testing"
	"time"

	"golang.org/x/net/dns/dnsmessage"
)

// Сбой DoH на TXT не должен выглядеть как "записи нет": по этому признаку почта отличает одно от другого.
func TestTXTOverHTTPS(t *testing.T) {
	var code dnsmessage.RCode
	var status int
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		query, _ := io.ReadAll(r.Body)
		var p dnsmessage.Parser
		h, _ := p.Start(query)
		q, _ := p.Question()
		b := dnsmessage.NewBuilder(nil, dnsmessage.Header{ID: h.ID, Response: true, RecursionAvailable: true, RCode: code})
		_ = b.StartQuestions()
		_ = b.Question(q)
		if code == dnsmessage.RCodeSuccess {
			_ = b.StartAnswers()
			_ = b.TXTResource(dnsmessage.ResourceHeader{Name: q.Name, Class: q.Class}, dnsmessage.TXTResource{TXT: []string{"v=spf1 -all"}})
		}
		msg, _ := b.Finish()
		w.WriteHeader(status)
		_, _ = w.Write(msg)
	}))
	defer srv.Close()
	was := dohServers
	defer func() { dohServers = was }()

	for _, c := range []struct {
		name    string
		servers []string
		code    dnsmessage.RCode
		status  int
		found   bool
		missing bool
	}{
		{"запись есть", []string{srv.URL}, dnsmessage.RCodeSuccess, 200, true, false},
		{"имени нет", []string{srv.URL}, dnsmessage.RCodeNameError, 200, false, true},
		{"резолвер отказал", []string{srv.URL, srv.URL}, dnsmessage.RCodeServerFailure, 200, false, false},
		{"ошибка HTTP", []string{srv.URL}, dnsmessage.RCodeSuccess, 503, false, false},
		{"нет связи", []string{"http://127.0.0.1:1"}, dnsmessage.RCodeSuccess, 200, false, false},
	} {
		dohServers, code, status = c.servers, c.code, c.status
		began := time.Now()
		txt, err := dohResolver.LookupTXT(t.Context(), "example.com.")
		dnsErr, _ := errors.AsType[*net.DNSError](err)
		if slices.Contains(txt, "v=spf1 -all") != c.found || (err == nil) != c.found || (dnsErr != nil && dnsErr.IsNotFound) != c.missing {
			t.Errorf("%s: %v %v за %v", c.name, txt, err, time.Since(began))
		}
	}
}
