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
	// Только для письма: сайт говорит, что страницы нет; сайт открывается, но долго.
	gone   = "gone"
	slowly = "slowly"
)

// Answer: ответ на "почему".
type Answer struct {
	Site    string       `json:"site"`
	Path    string       `json:"page,omitempty"` // какую страницу назвал человек; пусто - главную
	Asked   time.Time    `json:"asked"`
	Key     string       `json:"key"`
	Level   report.Level `json:"level"`
	Text    string       `json:"text"`
	Sure    string       `json:"sure"`
	Outside string       `json:"outside"` // что видно снаружи
	Who     string       `json:"who"`
	Server  string       `json:"server,omitempty"`
	Outage  *Outage      `json:"outage,omitempty"`
	Slow    *Slow        `json:"slow,omitempty"` // только если страница открывается, но медленно
	Proof   *Proof       `json:"proof,omitempty"`
	Near    []Neighbor   `json:"near,omitempty"`
	Facts   []string     `json:"facts,omitempty"`
	Todo    []Step       `json:"todo,omitempty"`
	Unread  []string     `json:"unread,omitempty"`
	Letter  string       `json:"letter,omitempty"`
	Reached bool         `json:"-"` // запрос tim виден в журналах сервера
	Open    bool         `json:"-"` // пока tim проверял, сайт хотя бы раз открылся
}

// Outage: текущий сбой. Before пусто - хороших ответов до него журнал не помнит.
type Outage struct {
	From   time.Time `json:"from"`
	Before time.Time `json:"last_ok,omitzero"`
	Bad    int       `json:"bad"`
	Good   int       `json:"good"`
	Codes  string    `json:"codes,omitempty"`
	Since  time.Time `json:"log_since,omitzero"` // с какого времени журнал помнит страницу, которой нет
	page   bool
	slow   bool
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
// Loop - перенаправления вернулись на уже открытую страницу, Long - их больше, чем tim готов пройти. Pinned - адрес взят
// из файла hosts, NoName - из публичного DNS, потому что свой имени не нашел. Inner - First открывал не главную, а
// публичный взгляд всегда открывает ее. Blip - чем оборвалась первая попытка, если вторая кончилась иначе.
type Views struct {
	Site, Path           string // Path пусто - человек спросил о главной
	First, Direct, Again *reach.Result
	Public               *Public
	Loop, Long, Pinned   bool
	NoName, Inner        bool
	Blip                 string
}

// Public: что показала проверка через публичный DNS.
type Public struct {
	Verdict  oneoff.Verdict
	Addrs    []netip.Addr
	Peer     string // с кем соединилась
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

// name: о чем речь, для заголовка и команд.
func (a Answer) name() string { return a.Site + a.Path }

// Broken: соединение оборвали или не приняли сразу. Так бывает и случайно, стоит попробовать еще раз.
func Broken(r *reach.Result) bool { k := kind(r); return k == cut || k == refused }

// Outside решает по взглядам снаружи. inside=true - причину надо искать на сервере.
func Outside(v Views, now time.Time) (a Answer, inside bool) {
	r := v.First
	a = Answer{Site: v.Site, Path: v.Path, Asked: now, Outside: r.Text, Who: Nobody, Sure: Unknown, Level: report.Bad}
	public := v.Public != nil && (r.Stop == reach.DNS || len(v.Public.Addrs) > 0)
	other := v.Inner && (r.Stop == "" || r.Stop == reach.HTTP) // публичный взгляд открывал другую страницу
	open := public && v.Public.Verdict.Level == report.OK && !other
	a.Open = open || v.Direct != nil && kind(v.Direct) == fine || v.Again != nil && kind(v.Again) == fine
	say := func(key, text, who, sure string) (Answer, bool) {
		a.Key, a.Text, a.Who, a.Sure = key, text, who, sure
		return a, false
	}
	if v.Blip != "" {
		a.Facts = append(a.Facts, "С первого раза: "+lower(v.Blip))
	}
	if v.NoName {
		a.Facts = append(a.Facts, "DNS этого компьютера имени сайта не нашел, дальше речь об адресе из публичного DNS")
	}
	switch k := kind(r); {
	case r.Guard != nil:
		a.Level = r.Level
		a.Facts = append(a.Facts, "Сам сайт за защитой отсюда не виден: работает ли он, по этому ответу не узнать")
		if !r.Guard.Wall {
			a.Facts = append(a.Facts, "Это проверка на робота. Браузер обычно проходит ее сам, а tim скрипты страниц не выполняет")
		}
		return say("guard", r.Text, Nobody, Seen)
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
		if v.Blip != "" {
			a.Level = report.Warn
			return say("open", "Открывается, но не с первого раза", Nobody, Seen)
		}
		if r.First >= SlowFrom {
			return slowPage(a, r), true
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
	case public && !sameAddr(v) && !v.Pinned && k != code && (open || k == badCert && v.Public.GoodCert):
		there := "сайт открывается"
		if !open {
			there = "сертификат в порядке"
		}
		a.Todo = []Step{{"сбросить память DNS", "tim dns flush"}, {"посмотреть, у кого он спрашивает", "tim dns servers"}}
		return say("other-addr", "Этот компьютер ходит на один адрес сайта, а публичный DNS называет другой, и там "+there, Nobody, Unknown)
	case (open || k == badCert && public && v.Public.GoodCert) && !sameAddr(v) && v.Pinned:
		a.Todo = []Step{{"посмотреть, что в hosts", "tim host"}, {"сбросить память DNS", "tim dns flush"}}
		return say("old-addr", "Этот компьютер ходит на старый адрес сайта, по новому он открывается", Me, Seen)
	case v.Direct != nil && kind(v.Direct) == fine && k != badCert && !open && sameWay(v) && onlyVPN(r, v.Again):
		a.Facts = append(a.Facts, "Мимо VPN: "+v.Direct.Text)
		a.Todo = []Step{{"пустить сайт мимо VPN", "tim direct " + r.Host}}
		return say("vpn", "Сайт работает, не открывается только через твой VPN", Me, Seen)
	case k == badCert:
		return certificate(v, a, now)
	case k == code && r.Status == 401:
		a.Level = report.Warn
		if r.Refusal != nil && r.Refusal.Auth == "basic" {
			return say("password", "Закрыто паролем: сервер просит имя и пароль", Nobody, Seen)
		}
		return say("login", "Открывается только после входа: ответ 401", Nobody, Seen)
	}
	if open && !sameAddr(v) {
		a.Facts = append(a.Facts, "Публичный DNS называет другой адрес, и там сайт открывается")
	}
	if v.Direct != nil && kind(v.Direct) == fine {
		a.Facts = append(a.Facts, "Мимо VPN в ту же минуту открылось")
	} else if open && sameAddr(v) {
		a.Facts = append(a.Facts, "Второй раз, через публичный DNS, сайт открылся: отвечает он не всегда")
	}
	return a, true
}

// sameWay: мимо VPN открыли тот же сервер, что не открылся через него. У сайта бывает два адреса, и беда - на одном.
func sameWay(v Views) bool {
	if v.Public != nil && len(v.Public.Addrs) > 0 && !sameAddr(v) {
		return true // свой DNS у VPN: на другой адрес отправил он сам
	}
	return v.Direct.Peer == v.First.Peer || v.First.Peer == "" && slices.Contains(v.First.Addrs, v.Direct.Peer)
}

// onlyVPN: через VPN дважды вышло одно и то же, и так бывает от самого VPN - обрыв или запрет. Остальные коды отдает сайт.
func onlyVPN(r, again *reach.Result) bool {
	if again == nil {
		return false
	}
	if kind(r) == code {
		return (r.Status == 403 || r.Status == 451) && again.Status == r.Status
	}
	return kind(again) != fine && kind(again) != code
}

// Offline: публичный DNS промолчал, и дело может быть в сети этого компьютера.
func (v Views) Offline() bool {
	return v.Public == nil || v.Public.Verdict.Key == "unknown" && len(v.Public.Addrs) == 0
}

// NoNet: не ответил никто - ни сайт, ни его сервер, ни публичный DNS.
func NoNet(a Answer) Answer {
	a.Key, a.Text, a.Sure, a.Who = "no-net", "Не отвечают ни сайт, ни его сервер, ни публичный DNS: похоже, у этого компьютера нет сети", Unknown, Nobody
	a.Todo = []Step{{"проверить свою сеть", "tim net check"}}
	return a
}

// noAddress: система не нашла адрес, публичный DNS сказал свое.
func noAddress(v Views, a Answer) (Answer, bool) {
	p := v.Public.Verdict
	if len(v.Public.Addrs) > 0 {
		a.Key, a.Text, a.Who, a.Sure = "dns-here", "Имя сайта не находит только DNS этого компьютера", Me, Seen
		if p.Level != report.OK {
			a.Text, a.Who, a.Sure = "DNS этого компьютера имени сайта не нашел, но и по адресу из публичного DNS сайт не открылся", Nobody, Unknown
		}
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

// certificate: что не так с сертификатом и у кого. Подмену называем, только если неизвестен издатель, а другой дорогой к
// тому же серверу сертификат хороший: срок и имя подводят и сам сервер, когда их за одним адресом несколько.
func certificate(v Views, a Answer, now time.Time) (Answer, bool) {
	leaf, peer := v.First.Leaf, v.First.Peer
	named := leaf.VerifyHostname(v.First.Host) == nil
	issuer := ui.Plain(leaf.Issuer.CommonName)
	good := v.Public != nil && v.Public.GoodCert
	later := good && v.Public.Peer == peer
	aside := v.Direct != nil && (v.Direct.Stop == "" || v.Direct.Stop == reach.HTTP) && v.Direct.Peer == peer
	known := v.Public != nil && len(v.Public.Addrs) > 0 && sameAddr(v)
	who := Nobody
	if known {
		who = All
	}
	switch {
	case !named && !known:
		a.Facts = append(a.Facts, "По адресу "+peer+" показан сертификат, который выпустил "+issuer)
		a.Key, a.Text = "portal", "Вместо сайта ответил кто-то с чужим сертификатом: так выглядит и страница входа в сеть"
		return a, false
	case now.After(leaf.NotAfter):
		a.Key, a.Text, a.Who, a.Sure = "cert-expired", "Сертификат просрочен: действовал до "+leaf.NotAfter.Local().Format("02.01.2006"), who, Seen
	case now.Before(leaf.NotBefore):
		a.Key, a.Text = "cert-early", "Сертификат начнет действовать только "+leaf.NotBefore.Local().Format("02.01.2006")+": чаще всего это отстают часы компьютера"
	case !named:
		a.Key, a.Text, a.Who, a.Sure = "cert-name", "Сертификат выдан на другое имя", who, Seen
	case aside && !later:
		a.Key, a.Text, a.Who, a.Sure = "cert-here", "Сертификат сайта подменяют на пути к этому компьютеру", Me, Seen
		a.Facts = append(a.Facts, "Показан сертификат, который выпустил "+issuer+", мимо VPN сертификат в порядке")
		return a, false
	default:
		a.Key, a.Text, a.Sure = "cert-unknown", "Сертификат выпустил неизвестный центр: "+issuer, Seen
		a.Facts = append(a.Facts, "У кого еще так, неизвестно: такое бывает и от подмены в своей сети")
	}
	switch {
	case later || aside:
		a.Open, a.Who = true, Part
		a.Facts = append(a.Facts, "По тому же адресу через несколько секунд сертификат был в порядке: похоже, серверов за ним несколько")
	case good:
		a.Who = Part
		a.Facts = append(a.Facts, "Так по адресу "+peer+", а по адресу "+v.Public.Peer+" сертификат в порядке")
	}
	if a.Who != Nobody && !a.Open {
		a.Letter = letter(a, badCert, oneoff.Verdict{Key: a.Key}.Plain)
	}
	return a, a.Key != "cert-unknown"
}

// sameAddr: публичный DNS называет хотя бы один из адресов, с которыми соединялся этот компьютер.
func sameAddr(v Views) bool {
	have := v.First.Addrs
	if v.First.Peer != "" {
		have = []string{v.First.Peer}
	}
	return slices.ContainsFunc(v.Public.Addrs, func(p netip.Addr) bool { return slices.Contains(have, p.String()) })
}
