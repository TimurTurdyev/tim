package fakenet

import (
	"cmp"
	"context"
	"net/netip"
	"strconv"
	"strings"

	"golang.org/x/net/dns/dnsmessage"
)

const typeCAA dnsmessage.Type = 257

var kinds = map[dnsmessage.Type]string{dnsmessage.TypeA: "A", dnsmessage.TypeAAAA: "AAAA", dnsmessage.TypeCNAME: "CNAME", dnsmessage.TypeMX: "MX",
	dnsmessage.TypeNS: "NS", dnsmessage.TypeTXT: "TXT", typeCAA: "CAA"}

// answer: публичный DNS. Шаг называется ask-<запись>, у _dmarc.<имя> - ask-DMARC при самом имени.
func (f *fake) answer(ctx context.Context, query []byte) ([]byte, error) {
	var p dnsmessage.Parser
	h, err := p.Start(query)
	if err != nil {
		return nil, err
	}
	q, err := p.Question()
	if err != nil {
		return nil, err
	}
	host, kind := strings.TrimSuffix(q.Name.String(), "."), kinds[q.Type]
	s, ok := f.sites()[host]
	if parent, is := strings.CutPrefix(host, "_dmarc."); is && !ok {
		if s, ok = f.sites()[parent]; ok {
			host, kind = parent, "DMARC"
			s, ok = Site{TXT: s.DMARC, TTL: s.TTL, Deaf: s.Deaf}, len(s.DMARC) > 0
		}
	}
	if err := f.wait(ctx, host, "ask-"+kind); err != nil {
		return nil, err
	}
	code := dnsmessage.RCodeSuccess
	switch {
	case s.Deaf[kind] == Hang:
		<-ctx.Done()
		return nil, ctx.Err()
	case s.Deaf[kind] == Fail:
		code = dnsmessage.RCodeServerFailure
	case !ok || s.Deaf[kind] == Gone:
		code = dnsmessage.RCodeNameError
	}
	b := dnsmessage.NewBuilder(nil, dnsmessage.Header{ID: h.ID, Response: true, RecursionDesired: true, RecursionAvailable: true, RCode: code})
	_ = b.StartQuestions()
	_ = b.Question(q)
	_ = b.StartAnswers()
	if code == dnsmessage.RCodeSuccess {
		s.records(&b, q)
	}
	_ = b.StartAuthorities()
	if zone := s.Zone; zone != "" && code == dnsmessage.RCodeSuccess {
		root := dnsmessage.MustNewName(zone + ".")
		_ = b.SOAResource(dnsmessage.ResourceHeader{Name: root, Class: q.Class}, dnsmessage.SOAResource{NS: root, MBox: root})
	}
	return b.Finish()
}

func (s Site) records(b *dnsmessage.Builder, q dnsmessage.Question) {
	head := dnsmessage.ResourceHeader{Name: q.Name, Class: q.Class, TTL: cmp.Or(s.TTL, 60)}
	if s.CNAME != "" {
		to := dnsmessage.MustNewName(s.CNAME + ".")
		_ = b.CNAMEResource(head, dnsmessage.CNAMEResource{CNAME: to})
		head.Name = to
	}
	switch q.Type {
	case dnsmessage.TypeA, dnsmessage.TypeAAAA:
		for _, text := range s.Addrs {
			switch a := netip.MustParseAddr(text); {
			case a.Is4() && q.Type == dnsmessage.TypeA:
				_ = b.AResource(head, dnsmessage.AResource{A: a.As4()})
			case a.Is6() && q.Type == dnsmessage.TypeAAAA:
				_ = b.AAAAResource(head, dnsmessage.AAAAResource{AAAA: a.As16()})
			}
		}
	case dnsmessage.TypeMX:
		for _, text := range s.MX {
			pref, host, _ := strings.Cut(text, " ")
			n, _ := strconv.ParseUint(pref, 10, 16)
			_ = b.MXResource(head, dnsmessage.MXResource{Pref: uint16(n), MX: dnsmessage.MustNewName(host)})
		}
	case dnsmessage.TypeNS:
		for _, host := range s.NS {
			_ = b.NSResource(head, dnsmessage.NSResource{NS: dnsmessage.MustNewName(host)})
		}
	case dnsmessage.TypeTXT:
		for _, text := range s.TXT {
			var parts []string
			for ; len(text) > 255; text = text[255:] {
				parts = append(parts, text[:255])
			}
			_ = b.TXTResource(head, dnsmessage.TXTResource{TXT: append(parts, text)})
		}
	case typeCAA:
		for _, text := range s.CAA {
			tag, value, _ := strings.Cut(text, " ")
			flags, err := strconv.ParseUint(tag, 10, 8)
			if err == nil {
				tag, value, _ = strings.Cut(value, " ")
			}
			_ = b.UnknownResource(head, dnsmessage.UnknownResource{Type: typeCAA, Data: append([]byte{byte(flags), byte(len(tag))}, tag+value...)})
		}
	}
}
