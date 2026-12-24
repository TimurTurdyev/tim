package domaudit

import (
	"cmp"
	"context"
	"slices"
	"strings"
	"time"

	"github.com/TimurTurdyev/tim/internal/dnsq"
	"github.com/TimurTurdyev/tim/internal/inspect"
	"github.com/TimurTurdyev/tim/internal/par"
	"github.com/TimurTurdyev/tim/internal/ui"
)

const recordsTimeout = 5 * time.Second

// records: почтовые серверы, серверы имён с адресами и TXT. Серверы имён есть у зоны, поэтому у поддомена - от
// регистрируемого домена.
func (c *collector) records() {
	ctx, cancel := context.WithTimeout(context.Background(), recordsTimeout)
	defer cancel()
	var mxErr, nsErr, txtErr error
	par.All(
		func() { c.rep.MX, mxErr = mailServers(ctx, c.domain) },
		func() { c.rep.NS, nsErr = nameServers(ctx, c.domain) },
		func() { c.rep.TXT, txtErr = texts(ctx, c.domain) },
		func() {
			if !c.opt.night {
				c.rep.Zone = zoneFacts(ctx, c.domain)
			}
		},
	)
	for _, q := range []struct {
		kind string
		got  int
		err  error
	}{{"MX", len(c.rep.MX), mxErr}, {"NS", len(c.rep.NS), nsErr}, {"TXT", len(c.rep.TXT), txtErr}} {
		if q.got == 0 && !asked(q.err) {
			c.rep.Unanswered = append(c.rep.Unanswered, q.kind)
		}
	}
	for _, s := range c.rep.MX {
		c.known[strings.ToLower(s.Name)] = s.IPs
		c.learn(s.Name, fromMX)
	}
	for _, s := range c.rep.NS {
		c.known[strings.ToLower(s.Name)] = s.IPs
		c.learn(s.Name, fromNS)
	}
	c.dnsNames()
}

func mailServers(ctx context.Context, domain string) ([]Server, error) {
	records, err := dnsq.Resolver().LookupMX(ctx, domain)
	var out []Server
	for _, r := range records {
		if host := strings.TrimSuffix(r.Host, "."); host != "" { // пустое имя - домен почту не принимает
			out = append(out, Server{Name: ui.Plain(host), Pref: int(r.Pref)})
		}
	}
	slices.SortStableFunc(out, func(a, b Server) int { return cmp.Or(cmp.Compare(a.Pref, b.Pref), strings.Compare(a.Name, b.Name)) })
	return withAddrs(out), err
}

func nameServers(ctx context.Context, domain string) ([]Server, error) {
	var last error
	for _, zone := range []string{domain, inspect.Registrable(domain)} {
		records, err := dnsq.Resolver().LookupNS(ctx, zone)
		if len(records) == 0 {
			last = err
			continue
		}
		var out []Server
		for _, r := range records {
			out = append(out, Server{Name: ui.Plain(strings.TrimSuffix(r.Host, "."))})
		}
		slices.SortFunc(out, func(a, b Server) int { return strings.Compare(a.Name, b.Name) })
		return withAddrs(out), nil
	}
	return nil, last
}

func texts(ctx context.Context, domain string) ([]string, error) {
	out, err := dnsq.Resolver().LookupTXT(ctx, domain)
	for i := range out {
		out[i] = ui.Plain(out[i])
	}
	slices.Sort(out)
	return out, err
}

func withAddrs(list []Server) []Server {
	return par.Map(list, dnsWidth, func(s Server) Server {
		ips, err := resolveName(s.Name)
		s.IPs, s.Unanswered = ips, err != nil
		return s
	})
}
