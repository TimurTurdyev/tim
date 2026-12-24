package domaudit

import (
	"cmp"
	"slices"
	"strings"

	"github.com/TimurTurdyev/tim/internal/asn"
	"github.com/TimurTurdyev/tim/internal/netinfo"
	"github.com/TimurTurdyev/tim/internal/par"
)

const (
	maxMoved  = 8
	maxCities = 8 // сетей спрашиваем, в каком городе их серверы
)

// moved: адреса, на которых сторонний сервис видел имена раньше, а сейчас домена там нет. Другой узел того же CDN -
// не переезд.
func (c *collector) moved(seen map[string]string) []Moved {
	if c.opt.night {
		return nil
	}
	names := map[string][]string{}
	for name, ip := range seen {
		if h := c.hosts[name]; h != nil && len(h.IPs) > 0 && c.addrs[ip] == nil {
			names[ip] = append(names[ip], name)
		}
	}
	var ips []string
	for ip := range names {
		slices.Sort(names[ip])
		ips = append(ips, ip)
	}
	slices.SortFunc(ips, func(a, b string) int { return cmp.Or(len(names[b])-len(names[a]), strings.Compare(a, b)) })
	ips = ips[:min(len(ips), maxMoved)]
	if len(ips) == 0 {
		return nil
	}
	owners := c.owners(ips)
	edges := map[string]bool{}
	for _, a := range c.addrs {
		if a.CDN {
			edges[a.AS.ASN] = true
		}
	}
	var out []Moved
	for _, m := range par.Map(ips, maxMoved, func(ip string) Moved {
		m := Moved{IP: ip, Names: names[ip], Source: sourceHackertarget, AS: owners[ip]}
		m.PTR, _ = ptr(ip)
		if where, ok := asn.Where(ip); ok {
			m.Country = where
		}
		return m
	}) {
		if m.AS.ASN == "" || !edges[m.AS.ASN] {
			out = append(out, m)
		}
	}
	return out
}

// cities: в каких городах стоят серверы, по данным MaxMind через RIPEstat. Адреса выбираются сразу, спрашивает о них
// возвращенная функция.
func (c *collector) cities() func() {
	type stand struct {
		addr   *Addr
		prefix string
	}
	var list []stand
	var nets []string
	for _, a := range c.addrs {
		if c.opt.Quiet || a.CDN || a.Internal || a.AS.Prefix == "" || !netinfo.IsIPv4(a.IP) {
			continue
		}
		list = append(list, stand{a, a.AS.Prefix})
		if !slices.Contains(nets, a.AS.Prefix) {
			nets = append(nets, a.AS.Prefix)
		}
	}
	slices.Sort(nets)
	nets = nets[:min(len(nets), maxCities)]
	return func() {
		found := par.Map(nets, maxCities, func(net string) []asn.Place {
			places, _ := asn.Places(net)
			return places
		})
		for _, s := range list {
			if i := slices.Index(nets, s.prefix); i >= 0 {
				s.addr.place = asn.PlaceOf(found[i], s.addr.IP)
			}
		}
	}
}

// settled: город показываем, только если обе базы сошлись в стране.
func (a Addr) settled() string {
	if a.CDN || a.place.Country == "" || a.place.Country != a.Country {
		return ""
	}
	return a.place.City
}
