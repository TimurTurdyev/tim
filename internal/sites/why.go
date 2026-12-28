package sites

import (
	"context"
	"crypto/rand"
	"errors"
	"net"
	"net/netip"
	"net/url"
	"runtime"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/TimurTurdyev/tim/internal/bindif"
	"github.com/TimurTurdyev/tim/internal/hostsfile"
	"github.com/TimurTurdyev/tim/internal/inspect"
	"github.com/TimurTurdyev/tim/internal/netinfo"
	"github.com/TimurTurdyev/tim/internal/oneoff"
	"github.com/TimurTurdyev/tim/internal/reach"
	"github.com/TimurTurdyev/tim/internal/servers"
	"github.com/TimurTurdyev/tim/internal/shellq"
	"github.com/TimurTurdyev/tim/internal/srvinfo"
	"github.com/TimurTurdyev/tim/internal/why"
	"github.com/TimurTurdyev/tim/report"
)

const (
	// whyHops: сколько раз идти за перенаправлением внутри сайта.
	whyHops = 3
	// whyPause: сколько ждать перед второй попыткой после обрыва.
	whyPause = time.Second
	// whyChoice: сколько серверов предложить на выбор.
	whyChoice = 8
)

// Why отвечает, почему сайт host или его страница page не открывается. server - алиас, если его назвал человек; tell - ход словами.
func Why(ctx context.Context, host, page, server string, tell func(string)) (why.Answer, error) {
	asked := page
	v, page := lookAround(ctx, host, asked, tell)
	if ctx.Err() != nil {
		return why.Answer{}, ctx.Err()
	}
	a, inside := why.Outside(v, time.Now())
	r := v.First
	if r.Host != host {
		a.Facts = append([]string{host + " отправляет на " + r.Host + ", дальше речь о нем"}, a.Facts...)
	} else if page != asked {
		what := "Главная"
		if asked != "/" {
			what = "Эта страница"
		}
		a.Facts = append([]string{what + " отправляет на другую страницу сайта, дальше речь о ней"}, a.Facts...)
	}
	if !inside {
		return a, nil
	}
	home := homeOf(ctx, v, server)
	if home.Alias == "" {
		a = why.NoServer(a, r, noHome(home), false)
		return elsewhere(a, home.Choice), nil
	}
	ask := question(v, page)
	tries := lookAgain(ctx, r, &ask)
	if tell("сервер " + home.Alias + ": читаю журналы"); ask.Look > 0 {
		tell("потом открою страницу еще раз и посмотрю, чем занят сервер")
	}
	w, reason, err := askHome(ctx, home, ask)
	again := tries()
	if ctx.Err() != nil {
		return why.Answer{}, ctx.Err()
	}
	if err != nil {
		var t *srvinfo.Trouble
		silent := errors.As(err, &t) && blocked(r) && inspect.TimedOut(r.Err) && t.Silent()
		if silent && v.Offline() {
			return why.NoNet(a), nil
		}
		a = why.NoServer(a, r, reason, silent)
		a.Server = home.Alias
		return a, nil
	}
	to := visit(ctx, home, r, w, a.Asked)
	to.Page, to.Tries = page, again
	if a.Key == why.SlowPage {
		a = why.Slowly(a, r, w, to)
	} else {
		a = why.Inside(a, r, w, to)
	}
	switch {
	case a.Key == "no-site":
		servers.ForgetHome(r.Host, home.Alias)
		a = elsewhere(a, servers.OtherThan(home.Alias))
	case a.Key == "moved", a.Key == "not-here":
		a = elsewhere(a, servers.OtherThan(home.Alias))
	case a.Reached:
		servers.KeepHome(r.Host, home.Alias)
	}
	return a, nil
}

// homeOf: сервер, который назвал человек, или найденный по адресу сайта.
func homeOf(ctx context.Context, v why.Views, server string) servers.Home {
	if server != "" {
		return servers.Home{Alias: server, Named: true}
	}
	return servers.HomeOf(ctx, v.First.Host, addrsIn(v))
}

// blocked: с сайтом не соединиться, и дело может быть в запрете.
func blocked(r *reach.Result) bool {
	return r.Stop == reach.TCP || r.Stop == reach.TLS && r.Leaf == nil
}

// question: о чем спросить сервер после взгляда снаружи.
func question(v why.Views, page string) srvinfo.WhyAsk {
	r := v.First
	return srvinfo.WhyAsk{Site: r.Host, Page: page, Mark: r.Mark, Addr: r.Peer, Status: r.Status, Blocked: blocked(r), BadCert: r.Leaf != nil && r.Stop == reach.TLS}
}

// askHome: один заход на сервер. reason - почему не вышло.
func askHome(ctx context.Context, home servers.Home, ask srvinfo.WhyAsk) (w srvinfo.Why, reason string, err error) {
	w, err = servers.AskWhy(ctx, home, ask)
	if t := (*srvinfo.Trouble)(nil); errors.As(err, &t) {
		return w, "на " + home.Alias + " не зайти, " + t.Text, err
	} else if err != nil {
		reason = err.Error()
	}
	return w, reason, err
}

// newMark: у каждого запроса своя метка, чтобы ошибку соседней страницы или прошлой проверки не принять за нынешнюю.
func newMark() string { return strings.ToLower(rand.Text()[:16]) }

// visit: заход, каким его видят правила. Took - от начала проверки снаружи до начала чтения на сервере.
func visit(ctx context.Context, home servers.Home, r *reach.Result, w srvinfo.Why, asked time.Time) why.Visit {
	took := asked.Sub(r.Started)
	if w.Spent >= 0 {
		took = time.Since(r.Started) - w.Spent
	}
	return why.Visit{Alias: home.Alias, Login: servers.AddrsOf(ctx, home.Alias), Took: took}
}

// noHome: почему не ясно, куда заходить.
func noHome(h servers.Home) string {
	if len(h.Choice) == 0 {
		return "серверов в ~/.ssh/config нет"
	}
	return "неизвестно, на каком он сервере"
}

// elsewhere: где еще может быть сайт.
func elsewhere(a why.Answer, aliases []string) why.Answer {
	todo, more := whereElse(a.Site+a.Path, "", aliases)
	a.Todo = append(a.Todo, todo...)
	if more != "" {
		a.Facts = append(a.Facts, more)
	}
	return a
}

func whereElse(site, flag string, aliases []string) (todo []why.Step, more string) {
	n := min(whyChoice, len(aliases))
	for _, c := range aliases[:n] {
		todo = append(todo, why.Step{Text: "если он на " + c, Command: "tim why " + shellq.Join([]string{site}) + flag + " --server " + c})
	}
	if n < len(aliases) {
		more = "Так же с --server можно назвать и другой: " + strings.Join(aliases[n:], ", ")
	}
	return todo, more
}

// follow: первый взгляд на страницу asked. Главная часто только отправляет на www или на свою же страницу, смотрим уже ее.
func follow(ctx context.Context, host, asked string, tell func(string)) (v why.Views, page string) {
	page = asked
	if asked != "/" {
		v.Path = asked
	}
	retried := false
	ask := func(host, page string) *reach.Result {
		r := reach.Run(ctx, host, reach.Options{Refusal: true, Path: page, Mark: newMark()})
		if retried || !why.Broken(r) || ctx.Err() != nil {
			return r
		}
		retried = true
		tell("снаружи: " + r.Text + ", пробую еще раз")
		select {
		case <-ctx.Done():
		case <-time.After(whyPause):
		}
		again := reach.Run(ctx, host, reach.Options{Refusal: true, Path: page, Mark: newMark()})
		if ctx.Err() != nil {
			return r
		}
		if !why.Broken(again) {
			v.Blip = r.Text
		}
		return again
	}
	first, cookie := ask(host, page), false
	been := map[string]bool{host + page: true}
	for hop := 0; ctx.Err() == nil; hop++ {
		to := ownHost(host, first)
		if to == "" {
			break
		}
		if first.Next == "" { // своя страница, а повторить ее адрес нельзя
			v.Long = true
			break
		}
		cookie = cookie || first.Cookie
		if v.Loop, v.Long = been[to+first.Next], hop == whyHops; v.Loop || v.Long {
			first.Cookie = cookie
			break
		}
		page = first.Next
		been[to+page] = true
		first = ask(to, page)
	}
	v.Site, v.First = host, first
	return v, page
}

// lookAround: взгляды снаружи - обычный, через публичный DNS и мимо VPN.
func lookAround(ctx context.Context, host, asked string, tell func(string)) (v why.Views, page string) {
	v, page = follow(ctx, host, asked, tell)
	first, name := v.First, v.First.Host
	v.Pinned = pinned(name)
	tell("снаружи: " + first.Text)
	if first.Stop == "" && first.Status < 400 || first.Proxy || ctx.Err() != nil {
		return v, page
	}
	direct := directDial(first)
	var wg sync.WaitGroup
	known := make(chan []netip.Addr, 1)
	wg.Go(func() {
		defer close(known)
		told := false
		if l, ok := oneoff.Run(ctx, name, oneoff.Ask{}, func(l oneoff.Look) {
			if !told && l.Located() {
				told = true
				known <- l.Addrs()
			}
		}); ok {
			v.Public = &why.Public{Verdict: l.Verdict, Addrs: l.Addrs(), Peer: l.Peer(), GoodCert: l.Cert != nil && l.Cert.Good}
		}
	})
	if direct != nil && len(first.Addrs) > 0 {
		wg.Go(func() {
			// VPN бывает со своим DNS и отвечает внутренним адресом, а мимо него нужен внешний.
			list := <-known
			if len(list) == 0 {
				list = addrsIn(why.Views{First: first})
			} else if a, err := netip.ParseAddr(first.Peer); err == nil && slices.Contains(list, a) {
				list = []netip.Addr{a} // у сайта несколько адресов, а сравнивать надо дорогу к одному
			}
			v.Direct = reach.Run(ctx, name, reach.Options{Refusal: true, Path: page, Dial: direct, Lookup: func(context.Context, string) ([]netip.Addr, error) { return list, nil }})
		})
	}
	wg.Wait()
	v.Inner = page != "/"
	if p := v.Public; first.Stop == reach.DNS && p != nil && len(p.Addrs) > 0 && p.Verdict.Level != report.OK && ctx.Err() == nil {
		// Свой DNS молчит, но сайт сломан и без этого: разбираем его по адресу из публичного.
		if r := reach.Run(ctx, name, reach.Options{Refusal: true, Path: page, Mark: newMark(), Lookup: func(context.Context, string) ([]netip.Addr, error) { return p.Addrs, nil }}); r.Stop != "" || r.Status >= 400 {
			v.First, v.NoName = r, true
		}
	}
	if v.Direct != nil && v.Direct.Stop == "" && v.Direct.Status < 400 && ctx.Err() == nil {
		tell("мимо VPN открывается, проверяю еще раз через него")
		v.Again = reach.Run(ctx, name, reach.Options{Refusal: true, Path: page})
	}
	return v, page
}

// pinned: адрес имени задан в файле hosts этого компьютера.
func pinned(host string) bool {
	text, _, err := hostsfile.Load()
	return err == nil && slices.ContainsFunc(strings.Split(text, "\n"), func(l string) bool {
		l, _, _ = strings.Cut(l, "#")
		f := strings.Fields(strings.ToLower(l))
		return len(f) > 1 && slices.Contains(f[1:], host)
	})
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
