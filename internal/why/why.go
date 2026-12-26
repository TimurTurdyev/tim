// Package why: почему сайт не открывается. Только решения по уже собранному: взглядам снаружи и ответу сервера.
// Причина называется уверенно, если есть улика, вызванная нашим же запросом; остальное - обстоятельства.
package why

import (
	"errors"
	"net/netip"
	"slices"
	"syscall"
	"time"

	"github.com/TimurTurdyev/tim/internal/inspect"
	"github.com/TimurTurdyev/tim/internal/oneoff"
	"github.com/TimurTurdyev/tim/internal/reach"
	"github.com/TimurTurdyev/tim/internal/ui"
	"github.com/TimurTurdyev/tim/report"
)

// Насколько ответ надежен.
const (
	Seen    = "seen"    // есть улика
	Near    = "near"    // только сосед по времени
	Unknown = "unknown" // причина не найдена
)

// У кого сайт не открывается.
const (
	All    = "all"
	Others = "others"
	Part   = "part"
	Me     = "me"
	Nobody = "unknown"
)

// Чем кончился взгляд снаружи.
const (
	fine    = "ok"
	noName  = "dns"
	noPath  = "path"
	refused = "refused"
	late    = "late" // не соединились или не дождались рукопожатия
	cut     = "cut"  // соединение оборвано без ответа
	hang    = "hang" // запрос принят, ответа нет
	badCert = "cert"
	code    = "code"
	proxied = "proxy"
)

// Answer: ответ на "почему".
type Answer struct {
	Site    string       `json:"site"`
	Asked   time.Time    `json:"asked"`
	Key     string       `json:"key"`
	Level   report.Level `json:"level"`
	Text    string       `json:"text"`
	Sure    string       `json:"sure"`
	Outside string       `json:"outside"` // что видно снаружи
	Who     string       `json:"who"`
	Server  string       `json:"server,omitempty"`
	Outage  *Outage      `json:"outage,omitempty"`
	Proof   *Proof       `json:"proof,omitempty"`
	Near    []Neighbor   `json:"near,omitempty"`
	Facts   []string     `json:"facts,omitempty"`
	Todo    []Step       `json:"todo,omitempty"`
	Unread  []string     `json:"unread,omitempty"`
	Letter  string       `json:"letter,omitempty"`
	Reached bool         `json:"-"` // запрос tim виден в журналах сервера
}

// Outage: текущий сбой. Before пусто - хороших ответов до него журнал не помнит.
type Outage struct {
	From   time.Time `json:"from"`
	Before time.Time `json:"last_ok,omitzero"`
	Bad    int       `json:"bad"`
	Good   int       `json:"good"`
	Codes  string    `json:"codes,omitempty"`
}

// Proof: строка журнала, которая доказывает ответ.
type Proof struct {
	Line   string    `json:"line"`
	Source string    `json:"source"`
	At     time.Time `json:"at"`
}

// Neighbor: что произошло на сервере незадолго до первой ошибки.
type Neighbor struct {
	At      time.Time `json:"at"`
	Seconds int       `json:"seconds_before"`
	Text    string    `json:"text"`
}

type Step struct {
	Text    string `json:"text"`
	Command string `json:"command"`
}

// Views: взгляды снаружи. Direct - мимо VPN, Again - еще раз прежним путем после него, Public - через публичный DNS.
// Loop - перенаправления вернулись на уже открытую страницу, Long - их больше, чем tim готов пройти.
type Views struct {
	Site                 string
	First, Direct, Again *reach.Result
	Public               *Public
	Loop, Long           bool
}

// Public: что показала проверка через публичный DNS.
type Public struct {
	Verdict  oneoff.Verdict
	Addrs    []netip.Addr
	GoodCert bool
}

// kind: чем кончилась проверка.
func kind(r *reach.Result) string {
	switch {
	case r.Proxy:
		return proxied
	case r.Stop == "" && r.Status > 0 && r.Status < 400:
		return fine
	case r.Stop == "":
		return code
	case r.Stop == reach.DNS:
		return noName
	case errors.Is(r.Err, syscall.ENETUNREACH), errors.Is(r.Err, syscall.EHOSTUNREACH):
		return noPath
	case errors.Is(r.Err, syscall.ECONNREFUSED):
		return refused
	case r.Stop == reach.TLS && r.Leaf != nil:
		return badCert
	case r.Stop == reach.HTTP && inspect.TimedOut(r.Err):
		return hang
	case inspect.TimedOut(r.Err):
		return late
	}
	return cut
}

// Outside решает по взглядам снаружи. inside=true - причину надо искать на сервере.
func Outside(v Views, now time.Time) (a Answer, inside bool) {
	r := v.First
	a = Answer{Site: v.Site, Asked: now, Outside: r.Text, Who: Nobody, Sure: Unknown, Level: report.Bad}
	public := v.Public != nil && (r.Stop == reach.DNS || len(v.Public.Addrs) > 0)
	open := public && v.Public.Verdict.Level == report.OK
	say := func(key, text, who, sure string) (Answer, bool) {
		a.Key, a.Text, a.Who, a.Sure = key, text, who, sure
		return a, false
	}
	switch k := kind(r); {
	case k == fine && v.Loop && !r.Cookie:
		say("loop", "Сайт перенаправляет сам на себя по кругу", Nobody, Seen)
		a.Letter = letter(a, k, func() (string, string) { return told["loop"][0], told["loop"][1] })
		return a, false
	case k == fine && (v.Loop || v.Long):
		a.Level = report.Warn
		if v.Loop { // с cookie следующий ответ мог быть другим, а tim их не хранит
			return say("redirect", "Сайт ставит cookie и отправляет на ту же страницу: открывается ли она в браузере, отсюда не видно", Nobody, Unknown)
		}
		return say("redirect", "Сайт отправляет со страницы на страницу, дальше tim не пошел", Nobody, Unknown)
	case k == fine:
		a.Level = report.OK
		if r.Redirect != "" {
			return say("redirect", r.Text+". Дальше tim не ходил", Nobody, Seen)
		}
		return say("open", r.Text, Nobody, Seen)
	case k == proxied:
		a.Level = report.Skip
		return say("proxy", "Не проверено: для этого адреса задан прокси", Nobody, Unknown)
	case k == noName && public:
		return noAddress(v, a)
	case k == noPath && !open:
		a.Todo = []Step{{"проверить свою сеть", "tim net check"}}
		return say("no-net", "С этого компьютера до сайта нет пути", Nobody, Unknown)
	case open && !sameAddr(v):
		a.Todo = []Step{{"посмотреть, что в hosts", "tim host"}, {"сбросить память DNS", "tim dns flush"}}
		return say("old-addr", "Этот компьютер ходит на старый адрес сайта, по новому он открывается", Me, Seen)
	case v.Direct != nil && kind(v.Direct) == fine && k != badCert && onlyVPN(k, r) && (v.Again == nil || kind(v.Again) != fine):
		a.Facts = append(a.Facts, "Мимо VPN: "+v.Direct.Text)
		a.Todo = []Step{{"пустить сайт мимо VPN", "tim direct " + r.Host}}
		return say("vpn", "Сайт работает, не открывается только через твой VPN", Me, Seen)
	case k == badCert:
		return certificate(v, a, now)
	case k == code && (r.Status == 404 || r.Status == 410 || r.Status == 401 || r.Status == 429):
		a.Level = report.Warn
		return say("other-code", r.Text+". Разбирать такое tim пока не умеет", Nobody, Unknown)
	}
	return a, true
}

// onlyVPN: ошибку 5xx отдает сам сайт, VPN такого не выдумает.
func onlyVPN(k string, r *reach.Result) bool {
	return k != code || r.Status < 500
}

// noAddress: система не нашла адрес, публичный DNS сказал свое.
func noAddress(v Views, a Answer) (Answer, bool) {
	p := v.Public.Verdict
	if len(v.Public.Addrs) > 0 {
		a.Key, a.Text, a.Who, a.Sure = "dns-here", "Имя сайта не находит только DNS этого компьютера", Me, Seen
		a.Facts = append(a.Facts, "По публичному DNS: "+p.Text)
		a.Todo = []Step{{"сбросить память DNS", "tim dns flush"}, {"посмотреть, у кого он спрашивает", "tim dns servers"}}
		return a, false
	}
	a.Key, a.Text = "dns", p.Text
	switch p.Key {
	case "missing", "cname", "noaddr", "inner":
		a.Who, a.Sure = All, Seen
		a.Facts = append(a.Facts, p.Why)
		a.Todo = []Step{{p.Fix, ""}}
		a.Letter = letter(a, kind(v.First), p.Plain)
	case "unknown":
		a.Key, a.Text = "no-net", "DNS не отвечает, ни свой, ни публичный: похоже, у этого компьютера нет сети"
		a.Todo = []Step{{"проверить свою сеть", "tim net check"}}
	default:
		a.Facts = append(a.Facts, p.Why)
	}
	return a, false
}

// certificate: срок и имя видны всем. Чужой издатель, которого не видит другой путь, - подмена на пути к этому компьютеру.
func certificate(v Views, a Answer, now time.Time) (Answer, bool) {
	leaf := v.First.Leaf
	named := leaf.VerifyHostname(v.First.Host) == nil
	issuer := ui.Plain(leaf.Issuer.CommonName)
	// Другой путь что-то доказывает, только если рукопожатие на нем прошло: молчание о сертификате не говорит.
	switch other := v.Direct != nil && (v.Direct.Stop == "" || v.Direct.Stop == reach.HTTP) || v.Public != nil && v.Public.GoodCert; {
	case other:
		a.Key, a.Text, a.Who, a.Sure = "cert-here", "Сертификат сайта подменяют на пути к этому компьютеру", Me, Seen
		a.Facts = append(a.Facts, "Показан сертификат, который выпустил "+issuer+", по другому пути сертификат в порядке")
		return a, false
	case now.After(leaf.NotAfter):
		a.Key, a.Text, a.Who, a.Sure = "cert-expired", "Сертификат просрочен: действовал до "+leaf.NotAfter.Local().Format("02.01.2006"), All, Seen
	case now.Before(leaf.NotBefore):
		a.Key, a.Text, a.Who, a.Sure = "cert-early", "Сертификат начнет действовать только "+leaf.NotBefore.Local().Format("02.01.2006"), All, Seen
	case !named:
		a.Key, a.Text, a.Who, a.Sure = "cert-name", "Сертификат выдан на другое имя", All, Seen
	default:
		a.Key, a.Text, a.Sure = "cert-unknown", "Сертификат выпустил неизвестный центр: "+issuer, Seen
		a.Facts = append(a.Facts, "У кого еще так, неизвестно: такое бывает и от подмены в своей сети")
	}
	if a.Who == All {
		a.Letter = letter(a, badCert, oneoff.Verdict{Key: a.Key}.Plain)
	}
	return a, a.Key == "cert-expired" || a.Key == "cert-name"
}

// sameAddr: публичный DNS называет хотя бы один из адресов, с которыми соединялся этот компьютер.
func sameAddr(v Views) bool {
	have := v.First.Addrs
	if v.First.Peer != "" {
		have = []string{v.First.Peer}
	}
	return slices.ContainsFunc(v.Public.Addrs, func(p netip.Addr) bool { return slices.Contains(have, p.String()) })
}
