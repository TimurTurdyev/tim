package servers

import (
	"context"
	"net/netip"
	"slices"
	"strings"
	"time"

	"github.com/TimurTurdyev/tim/internal/cache"
	"github.com/TimurTurdyev/tim/internal/paths"
	"github.com/TimurTurdyev/tim/internal/runner"
	"github.com/TimurTurdyev/tim/internal/srvinfo"
	"github.com/TimurTurdyev/tim/internal/sshx"
	"github.com/TimurTurdyev/tim/internal/webnet"
)

// whyLook: сколько ждать адреса одного сервера, записанного именем.
const whyLook = 3 * time.Second

// Home: где живет сайт. Alias пуст - неизвестно, и тогда Choice - из чего выбирать.
type Home struct {
	Alias  string
	Choice []string
	Named  bool // сервер назвал человек
}

// homeLink: на каком сервере tim уже видел свой запрос к этому сайту. Вход сменился - запись не действует.
type homeLink struct{ Alias, Login string }

func keptPath() string { return paths.State("why-server", "servers.json") }

// HomeOf ищет сервер сайта без захода по ssh: по адресу, по прошлому разбору, по сохраненным обходам.
func HomeOf(ctx context.Context, site string, addrs []netip.Addr) Home {
	list := List()
	past, _ := cache.Load[map[string]homeLink](keptPath())
	if confirm(ctx, list, addrs, past.Value[site].Alias) {
		list = List()
	}
	var all, same []string
	for _, l := range list {
		all = append(all, l.Alias)
		if slices.ContainsFunc(addrsOf(ctx, l.Login), func(a netip.Addr) bool { return slices.Contains(addrs, a) }) {
			same = append(same, l.Alias)
		}
	}
	if len(same) == 0 {
		if k := past.Value[site]; slices.ContainsFunc(list, func(l Listed) bool { return l.Alias == k.Alias && l.Login == k.Login }) {
			same = []string{k.Alias}
		}
	}
	if len(same) == 0 {
		for _, l := range list {
			if e, _, ok := machineExplore(l.Alias); ok && knows(e.Sites, site) {
				same = append(same, l.Alias)
			}
		}
	}
	if len(same) == 1 {
		return Home{Alias: same[0]}
	}
	if len(same) > 1 {
		all = same
	}
	return Home{Choice: all}
}

// confirm спрашивает ssh о входах, похожих на нужный: когда в конфиге есть Include или Match, своему чтению адреса tim
// не верит, а прежние ответы ssh после любой правки конфига забывает. Без похожих - false.
func confirm(ctx context.Context, list []Listed, addrs []netip.Addr, kept string) (asked bool) {
	for _, l := range list {
		if l.Login == "" && (l.Alias == kept || slices.ContainsFunc(addrsOf(ctx, "@"+l.near), func(a netip.Addr) bool { return slices.Contains(addrs, a) })) {
			resolve(l.Alias)
			asked = true
		}
	}
	return asked
}

// AddrsOf: адреса, на которые ведет вход alias.
func AddrsOf(ctx context.Context, alias string) []netip.Addr {
	return addrsOf(ctx, loginAt(resolve(alias)))
}

func addrsOf(ctx context.Context, login string) []netip.Addr {
	_, host, _ := strings.Cut(login, "@")
	if i := strings.LastIndexByte(host, ':'); i > 0 {
		host = strings.Trim(host[:i], "[]")
	}
	if host == "" {
		return nil
	}
	if a, err := netip.ParseAddr(host); err == nil {
		return []netip.Addr{a.Unmap()}
	}
	ctx, cancel := context.WithTimeout(ctx, whyLook)
	defer cancel()
	out, _ := webnet.Lookup(ctx, host)
	for i := range out {
		out[i] = out[i].Unmap()
	}
	return out
}

// knows: среди server_name сервера есть сам сайт или маска над ним.
func knows(sites []srvinfo.Site, site string) bool {
	names, wild := siteNames(sites, nil)
	_, parent, _ := strings.Cut(site, ".")
	return slices.Contains(names, site) || slices.Contains(wild, parent)
}

// AskWhy заходит на сервер один раз и спрашивает про сайт.
func AskWhy(ctx context.Context, h Home, ask srvinfo.WhyAsk) (srvinfo.Why, error) {
	switch {
	case !plainHost(ask.Site):
		return srvinfo.Why{}, &srvinfo.Trouble{Text: "с таким именем сайта на сервер не захожу"}
	case !sshx.IsAlias(h.Alias):
		return srvinfo.Why{}, &srvinfo.Trouble{Text: "в ~/.ssh/config нет записи " + h.Alias}
	case h.Named:
		warnOff([]string{h.Alias})
	case Off(h.Alias):
		return srvinfo.Why{}, &srvinfo.Trouble{Text: "вход " + h.Alias + " отключен в tim"}
	}
	q, err := sshx.OpenQuiet()
	if err != nil {
		return srvinfo.Why{}, err
	}
	defer q.Close()
	to, ok := q.Where(ctx, h.Alias)
	if !ok {
		return srvinfo.Why{}, &srvinfo.Trouble{Text: "ssh не сказал, куда ведет " + h.Alias}
	}
	return srvinfo.AskWhy(ctx, q, h.Alias, to, srvinfo.WhyScript(ask))
}

// OtherThan: остальные серверы списка.
func OtherThan(alias string) []string {
	var out []string
	for _, l := range List() {
		if l.Alias != alias {
			out = append(out, l.Alias)
		}
	}
	return out
}

// KeepHome запоминает, что запрос к сайту виден на сервере alias; ForgetHome - что сайта там нет.
func KeepHome(site, alias string) {
	if t := resolve(alias); t.Host != "" {
		remember(site, func(homeLink) homeLink { return homeLink{alias, loginAt(t)} })
	}
}

func ForgetHome(site, alias string) {
	remember(site, func(was homeLink) homeLink {
		if was.Alias == alias {
			return homeLink{}
		}
		return was
	})
}

func remember(site string, next func(was homeLink) homeLink) {
	if runner.DryRun {
		return
	}
	defer cache.Lock(paths.State("why-server"))()
	all := map[string]homeLink{}
	if e, ok := cache.Load[map[string]homeLink](keptPath()); ok && e.Value != nil {
		all = e.Value
	}
	k := next(all[site])
	if k == all[site] {
		return
	}
	if all[site] = k; k.Alias == "" {
		delete(all, site)
	}
	_ = cache.Store(keptPath(), all, 0o600)
}
