package oneoff

import (
	"cmp"
	"context"
	"crypto/x509"
	"errors"
	"net/netip"
	"slices"
	"strconv"
	"strings"

	"golang.org/x/net/dns/dnsmessage"

	"github.com/TimurTurdyev/tim/internal/dnsq"
	"github.com/TimurTurdyev/tim/internal/ui"
)

// inner: сети, которых нет в интернете, кроме тех, что узнает netip. Адреса из документации сюда не входят: за ними
// никого нет.
var inner = prefixes("0.0.0.0/8", "100.64.0.0/10", "192.0.0.0/24", "198.18.0.0/15", "240.0.0.0/4", "fec0::/10", "100::/64")

// carriers: IPv6, внутри которого лежит IPv4, и с какого байта он начинается.
var carriers = map[netip.Prefix]int{netip.MustParsePrefix("64:ff9b::/96"): 12, netip.MustParsePrefix("2002::/16"): 2, netip.MustParsePrefix("::/96"): 12}

// absences: что значит отсутствие записи. Ни одно из них само по себе не поломка.
var absences = map[string]string{
	"A":     "адреса IPv4 нет",
	"AAAA":  "адреса IPv6 нет, это обычно и сайту не мешает",
	"CNAME": "нет, имя указывает на адреса само",
	"MX":    "явной записи MX нет",
	"NS":    "своих серверов DNS у имени нет",
	"TXT":   "нет",
	"CAA":   "у этого имени нет CAA, это обычно",
}

// proofs: начало TXT, которым сервис проверяет, чей это домен.
var proofs = []string{"-verification=", "-verification:", "_verify", "-verify", "domain-verification", "verification-code"}

func prefixes(list ...string) []netip.Prefix {
	out := make([]netip.Prefix, 0, len(list))
	for _, s := range list {
		out = append(out, netip.MustParsePrefix(s))
	}
	return out
}

// Public: адрес из интернета. На остальные проверка не ходит: чужой DNS не должен открывать ей внутреннюю сеть.
func Public(a netip.Addr) bool {
	a = a.Unmap()
	if !a.IsValid() || !a.IsGlobalUnicast() || a.IsPrivate() || a.Zone() != "" {
		return false
	}
	for p, at := range carriers {
		if p.Contains(a) {
			b := a.As16()
			return Public(netip.AddrFrom4([4]byte(b[at : at+4])))
		}
	}
	return !slices.ContainsFunc(inner, func(p netip.Prefix) bool { return p.Contains(a) })
}

func plain(s string) string { return ui.Plain(s) }

func bare(n dnsmessage.Name) string {
	return strings.ToLower(strings.TrimSuffix(plain(n.String()), "."))
}

func ask(ctx context.Context, host, kind string) (Record, dnsq.Reply) {
	ctx, cancel := context.WithTimeout(ctx, dnsLimit)
	defer cancel()
	reply, err := dnsq.Ask(ctx, host, questions[kind])
	out := Record{Type: kind}
	if err != nil {
		out.State, out.Why = Unknown, "DNS не ответил"
		if _, ok := errors.AsType[dnsq.CodeError](err); ok {
			out.refused, out.Why = true, "DNS ответил ошибкой вместо записей"
		}
		return out, reply
	}
	out.Values, out.Via = values(reply, host, kind)
	// За CNAME зону называет уже его цель.
	if owner(reply, host) != host || host != reply.Zone && !strings.HasSuffix(host, "."+reply.Zone) {
		reply.Zone = ""
	}
	out.State = Found
	if len(out.Values) == 0 {
		out.State, out.Why = Absent, absences[kind]
		out.missing = reply.Missing && owner(reply, host) == host
	}
	return out, reply
}

// owner идет по CNAME из того же ответа: дальше записи относятся уже к его цели.
func owner(r dnsq.Reply, host string) string {
	at := host
	for range r.Records {
		next := ""
		for _, rec := range r.Records {
			if c, ok := rec.Body.(*dnsmessage.CNAMEResource); ok && bare(rec.Header.Name) == at {
				next = bare(c.CNAME)
			}
		}
		if next == "" || next == host {
			break
		}
		at = next
	}
	return at
}

// values: только записи самого имени или цели его CNAME, по порядку, который не зависит от ответа.
func values(r dnsq.Reply, host, kind string) (out []Value, via string) {
	at := owner(r, host)
	if at != host && kind != "CNAME" {
		via = at
	}
	for _, rec := range r.Records {
		name := bare(rec.Header.Name)
		if kind == "CNAME" && name != host || kind != "CNAME" && name != at {
			continue
		}
		v, ok := valueOf(rec, kind)
		v.TTL = rec.Header.TTL
		v.key = cmp.Or(v.key, v.Text)
		if ok && !slices.ContainsFunc(out, func(o Value) bool { return o.key == v.key }) {
			out = append(out, v)
		}
	}
	slices.SortStableFunc(out, func(a, b Value) int {
		if a.addr.IsValid() {
			return a.addr.Compare(b.addr)
		}
		if a.pref != b.pref {
			return int(a.pref) - int(b.pref)
		}
		return strings.Compare(a.key, b.key)
	})
	return out, via
}

func valueOf(rec dnsmessage.Resource, kind string) (Value, bool) {
	switch b := rec.Body.(type) {
	case *dnsmessage.AResource:
		return address(netip.AddrFrom4(b.A)), kind == "A"
	case *dnsmessage.AAAAResource:
		return address(netip.AddrFrom16(b.AAAA)), kind == "AAAA"
	case *dnsmessage.CNAMEResource:
		return Value{Text: bare(b.CNAME), host: bare(b.CNAME)}, kind == "CNAME"
	case *dnsmessage.NSResource:
		return Value{Text: bare(b.NS), host: bare(b.NS)}, kind == "NS"
	case *dnsmessage.MXResource:
		to := bare(b.MX)
		if to == "" {
			return Value{Text: ".", Note: "почту не принимает, так указано явно", pref: b.Pref, key: strconv.Itoa(int(b.Pref)) + " ."}, kind == "MX"
		}
		return Value{Text: to, Note: "приоритет " + strconv.Itoa(int(b.Pref)), host: to, pref: b.Pref, key: strconv.Itoa(int(b.Pref)) + " " + to}, kind == "MX"
	case *dnsmessage.TXTResource:
		raw := strings.Join(b.TXT, "")
		v := Value{Text: plain(raw), key: raw}
		if v.Note = purpose(v.Text); v.Text != raw {
			v.Note = strings.TrimPrefix(v.Note+"; непечатные символы убраны", "; ")
		}
		return v, kind == "TXT"
	case *dnsmessage.UnknownResource:
		tag, value, ok := dnsq.ParseCAA(b.Data)
		if !ok {
			return Value{}, false
		}
		v := Value{Text: plain(tag + " " + value), key: string(b.Data)}
		if flags := b.Data[0]; flags != 0 {
			v.Note = "флаги " + strconv.Itoa(int(flags))
		}
		return v, kind == "CAA" && rec.Header.Type == dnsq.TypeCAA
	}
	return Value{}, false
}

func address(a netip.Addr) Value {
	v := Value{Text: a.String(), addr: a}
	if !Public(a) {
		v.Note = "внутренний адрес, из интернета недоступен"
	}
	return v
}

// purpose: зачем обычно кладут такую TXT.
func purpose(text string) string {
	low := strings.ToLower(text)
	switch {
	case strings.HasPrefix(low, "v=spf1"):
		return "SPF: кому можно слать почту от этого имени"
	case slices.ContainsFunc(proofs, func(p string) bool { return strings.Contains(low, p) }):
		return "подтверждение домена для внешнего сервиса"
	}
	return ""
}

func issuer(c *x509.Certificate) string {
	if len(c.Issuer.Organization) > 0 {
		return plain(c.Issuer.Organization[0])
	}
	return plain(c.Issuer.CommonName)
}
