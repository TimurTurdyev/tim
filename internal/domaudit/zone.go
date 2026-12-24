package domaudit

import (
	"context"
	"errors"
	"net"
	"net/netip"
	"slices"
	"strconv"
	"strings"
	"time"

	"golang.org/x/net/dns/dnsmessage"

	"github.com/TimurTurdyev/tim/internal/dnsbl"
	"github.com/TimurTurdyev/tim/internal/dnsq"
	"github.com/TimurTurdyev/tim/internal/inspect"
	"github.com/TimurTurdyev/tim/internal/netinfo"
	"github.com/TimurTurdyev/tim/internal/par"
	"github.com/TimurTurdyev/tim/internal/ui"
)

// Ответ на вопрос о настройке: "нет" и "не узнали" - разные вещи.
const (
	Yes    = "ok"
	No     = "none"
	Unsure = "fail"
)

const (
	typeDS    = dnsmessage.Type(43)
	typeHTTPS = dnsmessage.Type(65)

	maxListed = 6 // адресов ищем в черных списках
)

// Setting: одна настройка зоны.
type Setting struct {
	State  string   `json:"state"`
	Values []string `json:"values,omitempty"`
}

// Zone: чем защищены зона и почта домена. Serial - номер версии зоны, часто это дата последней правки.
type Zone struct {
	CAA    Setting `json:"caa"`
	DNSSEC Setting `json:"dnssec"`
	IPv6   Setting `json:"ipv6"`
	HTTPS  Setting `json:"https"`
	MTASTS Setting `json:"mta_sts"`
	TLSRPT Setting `json:"tls_rpt"`
	BIMI   Setting `json:"bimi"`
	Main   string  `json:"main,omitempty"`
	Serial string  `json:"serial,omitempty"`
}

// Changed: когда зону правили, если номер версии - дата, как принято.
func (z *Zone) Changed(now time.Time) time.Time {
	if len(z.Serial) != 10 {
		return time.Time{}
	}
	t, err := time.ParseInLocation("20060102", z.Serial[:8], now.Location())
	if err != nil || t.Year() < 1990 || t.After(now.AddDate(0, 0, 1)) {
		return time.Time{}
	}
	return t
}

// zoneFacts спрашивает публичный DNS о настройках домена и его зоны.
func zoneFacts(ctx context.Context, domain string) *Zone {
	z, top := &Zone{}, inspect.Registrable(domain)
	text := func(name, version string) Setting {
		return setting(ctx, name, dnsmessage.TypeTXT, func(r dnsmessage.Resource) string {
			t, ok := r.Body.(*dnsmessage.TXTResource)
			if !ok {
				return ""
			}
			if s := strings.TrimSpace(strings.Join(t.TXT, "")); strings.HasPrefix(strings.ToLower(s), version) {
				return s
			}
			return ""
		})
	}
	par.All(
		func() { z.CAA = caa(ctx, domain, top) },
		func() {
			z.DNSSEC = setting(ctx, top, typeDS, func(r dnsmessage.Resource) string {
				if r.Header.Type != typeDS {
					return ""
				}
				return "DS"
			})
		},
		func() {
			z.HTTPS = setting(ctx, domain, typeHTTPS, func(r dnsmessage.Resource) string {
				if r.Header.Type != typeHTTPS {
					return ""
				}
				return "HTTPS"
			})
		},
		func() {
			z.IPv6 = setting(ctx, domain, dnsmessage.TypeAAAA, func(r dnsmessage.Resource) string {
				if a, ok := r.Body.(*dnsmessage.AAAAResource); ok {
					return netip.AddrFrom16(a.AAAA).String()
				}
				return ""
			})
		},
		func() { z.MTASTS = text("_mta-sts."+domain, "v=stsv1") },
		func() { z.TLSRPT = text("_smtp._tls."+domain, "v=tlsrptv1") },
		func() { z.BIMI = text("default._bimi."+domain, "v=bimi1") },
		func() {
			r, err := dnsq.Ask(ctx, top, dnsmessage.TypeSOA)
			if err != nil {
				return
			}
			for _, rec := range r.Records {
				if soa, ok := rec.Body.(*dnsmessage.SOAResource); ok {
					z.Main, z.Serial = ui.Plain(strings.TrimSuffix(soa.NS.String(), ".")), strconv.FormatUint(uint64(soa.Serial), 10)
				}
			}
		},
	)
	return z
}

// caa: запись ищется у самого имени, а потом у зоны: так же ее ищут центры сертификации.
func caa(ctx context.Context, names ...string) Setting {
	out := Setting{State: No}
	for _, name := range slices.Compact(names) {
		out = setting(ctx, name, dnsq.TypeCAA, func(r dnsmessage.Resource) string {
			u, ok := r.Body.(*dnsmessage.UnknownResource)
			if !ok || r.Header.Type != dnsq.TypeCAA {
				return ""
			}
			tag, value, ok := dnsq.ParseCAA(u.Data)
			if !ok {
				return ""
			}
			return tag + " " + value
		})
		if out.State != No {
			return out
		}
	}
	return out
}

// setting: value достает из записи значение, пустое не в счет.
func setting(ctx context.Context, name string, t dnsmessage.Type, value func(dnsmessage.Resource) string) Setting {
	r, err := dnsq.Ask(ctx, name, t)
	if err != nil {
		return Setting{State: Unsure}
	}
	out := Setting{State: No}
	for _, rec := range r.Records {
		if v := ui.Plain(value(rec)); v != "" && !slices.Contains(out.Values, v) {
			out.State, out.Values = Yes, append(out.Values, v)
		}
	}
	return out
}

// mailAddrs: адреса, с которых домен шлет почту: ведет ли их обратное имя обратно, как требуют получатели, и нет ли их
// в черных списках. Списки - сторонние сервисы, Quiet их не спрашивает. Адреса выбираются сразу, а спрашивает о них
// возвращенная функция: ее можно пустить рядом со сбором.
func (c *collector) mailAddrs() func() {
	var list []*Addr
	for _, s := range c.rep.MX {
		for _, ip := range s.IPs {
			if a := c.addrs[ip]; a != nil && !a.Internal && netinfo.IsIPv4(ip) && !slices.Contains(list, a) {
				list = append(list, a)
			}
		}
	}
	for _, a := range c.addrs {
		if a.Own && a.PTR != "" && netinfo.IsIPv4(a.IP) && !slices.Contains(list, a) && len(list) < maxListed {
			list = append(list, a)
		}
	}
	list = list[:min(len(list), maxListed)]
	return func() {
		group := par.NewGroup(maxListed)
		for _, a := range list {
			group.Go(func() { a.Back = backs(a) })
			if !c.opt.Quiet {
				group.Go(func() { a.Lists = dnsbl.Check(a.IP) })
			}
		}
		group.Wait()
	}
}

// backs: ведет ли обратное имя адреса на него же.
func backs(a *Addr) string {
	switch {
	case a.mute:
		return Unsure
	case a.PTR == "":
		return No
	}
	ips, err := resolveName(a.PTR)
	switch {
	case err != nil:
		return Unsure
	case slices.Contains(ips, a.IP):
		return Yes
	}
	return No
}

// Listed: в каких черных списках адрес; unknown - списки, которые не ответили.
func (a Addr) Listed() (in, unknown []string) {
	for _, r := range a.Lists {
		switch {
		case r.Listed:
			in = append(in, r.Zone)
		case r.Unknown != "":
			unknown = append(unknown, r.Zone)
		}
	}
	return in, unknown
}

// asked: ошибка DNS, а не "записей нет".
func asked(err error) bool {
	if err == nil {
		return true
	}
	e, ok := errors.AsType[*net.DNSError](err)
	return ok && e.IsNotFound
}
