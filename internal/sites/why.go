package sites

import (
	"context"
	"errors"
	"net"
	"net/netip"
	"net/url"
	"runtime"
	"slices"
	"sync"
	"time"

	"github.com/TimurTurdyev/tim/internal/bindif"
	"github.com/TimurTurdyev/tim/internal/inspect"
	"github.com/TimurTurdyev/tim/internal/netinfo"
	"github.com/TimurTurdyev/tim/internal/oneoff"
	"github.com/TimurTurdyev/tim/internal/reach"
	"github.com/TimurTurdyev/tim/internal/servers"
	"github.com/TimurTurdyev/tim/internal/srvinfo"
	"github.com/TimurTurdyev/tim/internal/why"
)

const (
	// whyHops: сколько раз идти за перенаправлением внутри сайта.
	whyHops = 3
	// whyChoice: сколько серверов предложить на выбор.
	whyChoice = 8
)

// Why отвечает, почему сайт host не открывается. server - алиас, если его назвал человек; tell - ход словами.
func Why(ctx context.Context, host, server string, tell func(string)) (why.Answer, error) {
	v, page := lookAround(ctx, host, tell)
	if ctx.Err() != nil {
		return why.Answer{}, ctx.Err()
	}
	a, inside := why.Outside(v, time.Now())
	r := v.First
	if r.Host != host {
		a.Facts = append([]string{host + " отправляет на " + r.Host + ", дальше речь о нем"}, a.Facts...)
	} else if page != "/" {
		a.Facts = append([]string{"Главная отправляет на другую страницу сайта, дальше речь о ней"}, a.Facts...)
	}
	if !inside {
		return a, nil
	}
	home := servers.Home{Alias: server, Named: true}
	if server == "" {
		home = servers.HomeOf(ctx, r.Host, addrsIn(v))
	}
	if home.Alias == "" {
		reason := "неизвестно, на каком он сервере"
		if len(home.Choice) == 0 {
			reason = "серверов в ~/.ssh/config нет"
		}
		a = why.NoServer(a, r, reason, false)
		return elsewhere(a, home.Choice), nil
	}
	tell("сервер " + home.Alias + ": читаю журналы")
	blocked := r.Stop == reach.TCP || r.Stop == reach.TLS && r.Leaf == nil
	w, err := servers.AskWhy(ctx, home, srvinfo.WhyAsk{Site: r.Host, Page: page, Status: r.Status, Blocked: blocked})
	if ctx.Err() != nil {
		return why.Answer{}, ctx.Err()
	}
	if err != nil {
		var t *srvinfo.Trouble
		reason, silent := err.Error(), false
		if errors.As(err, &t) {
			silent = blocked && inspect.TimedOut(r.Err) && t.Silent()
			reason = "на " + home.Alias + " не зайти, " + t.Text
		}
		a = why.NoServer(a, r, reason, silent)
		a.Server = home.Alias
		return a, nil
	}
	a = why.Inside(a, r, w, home.Alias)
	switch {
	case a.Key == "no-site":
		servers.ForgetHome(r.Host, home.Alias)
		a = elsewhere(a, servers.OtherThan(home.Alias))
	case a.Key == "moved":
		a = elsewhere(a, servers.OtherThan(home.Alias))
	case a.Reached:
		servers.KeepHome(r.Host, home.Alias)
	}
	return a, nil
}

// elsewhere: где еще может быть сайт.
func elsewhere(a why.Answer, aliases []string) why.Answer {
	for _, c := range aliases[:min(whyChoice, len(aliases))] {
		a.Todo = append(a.Todo, why.Step{Text: "если он на " + c, Command: "tim why " + a.Site + " --server " + c})
	}
	return a
}

// lookAround: взгляды снаружи. Главная часто только отправляет на www или на свою же страницу, смотрим уже ее.
func lookAround(ctx context.Context, host string, tell func(string)) (v why.Views, page string) {
	page = "/"
	first, cookie := reach.Run(ctx, host, reach.Options{}), false
	been := map[string]bool{host + page: true}
	for hop := 0; ctx.Err() == nil; hop++ {
		to := ownHost(host, first)
		if to == "" || first.Next == "" {
			break
		}
		cookie = cookie || first.Cookie
		if v.Loop, v.Long = been[to+first.Next], hop == whyHops; v.Loop || v.Long {
			first.Cookie = cookie
			break
		}
		page = first.Next
		been[to+page] = true
		first = reach.Run(ctx, to, reach.Options{Path: page})
	}
	asked := first.Host
	v.Site, v.First = host, first
	tell("снаружи: " + first.Text)
	if first.Stop == "" && first.Status < 400 || first.Proxy || ctx.Err() != nil {
		return v, page
	}
	direct := directDial(first)
	var wg sync.WaitGroup
	wg.Go(func() {
		if l, ok := oneoff.Run(ctx, asked, func(oneoff.Look) {}); ok {
			v.Public = &why.Public{Verdict: l.Verdict, Addrs: l.Addrs(), GoodCert: l.Cert != nil && l.Cert.Good}
		}
	})
	if direct != nil && len(first.Addrs) > 0 {
		wg.Go(func() {
			list := make([]netip.Addr, 0, len(first.Addrs))
			for _, s := range first.Addrs {
				if a, err := netip.ParseAddr(s); err == nil {
					list = append(list, a)
				}
			}
			v.Direct = reach.Run(ctx, asked, reach.Options{Path: page, Dial: direct, Lookup: func(context.Context, string) ([]netip.Addr, error) { return list, nil }})
		})
	}
	wg.Wait()
	if v.Direct != nil && v.Direct.Stop == "" && v.Direct.Status < 400 && ctx.Err() == nil {
		tell("мимо VPN открывается, проверяю еще раз через него")
		v.Again = reach.Run(ctx, asked, reach.Options{Path: page})
	}
	return v, page
}

// ownHost: куда отправил ответ, если это то же имя, с www или без.
func ownHost(host string, r *reach.Result) string {
	u, err := url.Parse(r.Redirect)
	if err != nil || u.Scheme != "https" || u.Port() != "" || r.Stop != "" {
		return ""
	}
	if to := u.Hostname(); to == host || to == "www."+host || "www."+to == host {
		return to
	}
	return ""
}

// directDial: соединение мимо VPN, если сайт сейчас идет через него; nil - второго пути нет.
func directDial(r *reach.Result) func(ctx context.Context, network, address string) (net.Conn, error) {
	if runtime.GOOS != "darwin" || len(r.Addrs) == 0 {
		return nil
	}
	tunnel := r.Way != nil && r.Way.Tunnel
	if a, err := netip.ParseAddr(r.Addrs[0]); err == nil && r.Way == nil {
		tunnel = reach.SystemWay(netip.Addr{}, a).Tunnel
	}
	svc, _ := netinfo.PhysIface()
	if !tunnel || svc.Device == "" {
		return nil
	}
	control, err := bindif.Control(svc.Device)
	if err != nil {
		return nil
	}
	return (&net.Dialer{Control: control}).DialContext
}

func addrsIn(v why.Views) []netip.Addr {
	var out []netip.Addr
	for _, s := range v.First.Addrs {
		if a, err := netip.ParseAddr(s); err == nil {
			out = append(out, a.Unmap())
		}
	}
	if v.Public != nil {
		for _, a := range v.Public.Addrs {
			if !slices.Contains(out, a) {
				out = append(out, a)
			}
		}
	}
	return out
}
