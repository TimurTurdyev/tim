// Package oneoff: разовая проверка одного имени - его записи DNS, ответ по HTTPS и начало главной страницы. На диск
// ничего не пишет и ни о чем, кроме самого имени и его политики DMARC, не спрашивает.
package oneoff

import (
	"context"
	"crypto/sha256"
	"net/netip"
	"slices"
	"sync"
	"time"

	"golang.org/x/net/dns/dnsmessage"
	"golang.org/x/net/idna"

	"github.com/TimurTurdyev/tim/internal/dnsq"
	"github.com/TimurTurdyev/tim/internal/guard"
	"github.com/TimurTurdyev/tim/internal/reach"
	"github.com/TimurTurdyev/tim/report"
)

// Состояния записи.
const (
	Asking  = "ask"
	Found   = "ok"
	Absent  = "none" // DNS ответил, что записи нет
	Unknown = "fail" // ответа не было
)

const (
	dnsLimit = 5 * time.Second
	allLimit = 35 * time.Second
)

// AreaMail: замечания о почте; то же слово у tim domain, чтобы не повторять их дважды.
const AreaMail = "почта"

// Kinds: о чем спрашиваем DNS, по порядку на экране.
var Kinds = []string{"A", "AAAA", "CNAME", "MX", "NS", "TXT", "CAA"}

var questions = map[string]dnsmessage.Type{"A": dnsmessage.TypeA, "AAAA": dnsmessage.TypeAAAA, "CNAME": dnsmessage.TypeCNAME, "MX": dnsmessage.TypeMX,
	"NS": dnsmessage.TypeNS, "TXT": dnsmessage.TypeTXT, "CAA": dnsq.TypeCAA}

// Look: все, что известно об имени. Пока Ended пустой, проверка идет.
type Look struct {
	Host    string    `json:"host"`
	Show    string    `json:"show"` // как имя пишут люди: для кириллицы отличается от Host
	Started time.Time `json:"started"`
	Ended   time.Time `json:"ended,omitzero"`

	Records []Record     `json:"records"`
	Missing bool         `json:"missing,omitempty"` // такого имени в DNS нет
	Split   bool         `json:"split,omitempty"`   // на один вопрос DNS сказал, что имени нет, а на другой - что есть
	Zone    string       `json:"zone,omitempty"`    // зона, в которой живет имя
	Steps   []reach.Step `json:"steps"`
	Cert    *Cert        `json:"cert,omitempty"`
	Tunnel  bool         `json:"tunnel,omitempty"` // соединение ушло через VPN
	DMARC   Record       `json:"dmarc"`            // TXT у _dmarc.<имя>; на вывод о сайте не влияет
	Page    *Page        `json:"page,omitempty"`   // nil - до ответа сайта не дошло
	Speed   []Timing     `json:"speed"`

	Ask *Asked `json:"ask,omitempty"` // чем запрос к сайту отличался от обычного

	Verdict Verdict   `json:"verdict"`
	Notes   []Finding `json:"notes,omitempty"`
	Parts   []Part    `json:"parts"`
	Tabs    []Tab     `json:"tabs"` // то же по разделам, готовое к показу

	web *reach.Result
	ask Ask
}

// Record: ответ DNS на вопрос об одном виде записей.
type Record struct {
	Type   string  `json:"type"`
	State  string  `json:"state"`
	Values []Value `json:"values,omitempty"`
	Why    string  `json:"why,omitempty"` // почему нет ответа или что значит его отсутствие
	Via    string  `json:"via,omitempty"` // имя, которому записи принадлежат на деле, если это CNAME

	refused bool // DNS ответил ошибкой, а не промолчал
	missing bool // DNS сказал, что нет самого имени, а не только записи
}

type Value struct {
	Text string `json:"text"`
	Note string `json:"note,omitempty"`
	TTL  uint32 `json:"ttl,omitempty"` // сколько секунд ответ еще можно помнить; у нового вопроса может быть другим

	addr netip.Addr
	host string
	pref uint16
	key  string // запись целиком, как ответил DNS: по нему видно, та ли она же
}

// Cert: сертификат, который показал сервер, даже если он не принят.
type Cert struct {
	Till   time.Time `json:"till"`
	From   time.Time `json:"from"`
	Issuer string    `json:"issuer,omitempty"`
	Names  []string  `json:"names,omitempty"`
	Good   bool      `json:"good"`

	print [sha256.Size]byte // сам сертификат: перевыпущенный бывает с тем же сроком
}

// Verdict: открывается ли сайт. Key - то же одним словом, по нему сравниваются две проверки; Sure - ответ получен, а не
// оборвался по дороге.
type Verdict struct {
	Level report.Level `json:"level"`
	Text  string       `json:"text"`
	Why   string       `json:"why,omitempty"`
	Fix   string       `json:"fix,omitempty"`
	Go    string       `json:"go,omitempty"` // имя, которое стоит проверить следом
	Key   string       `json:"key"`
	Sure  bool         `json:"sure"`
}

// Status: код ответа главной, 0 - до ответа не дошло.
func (l *Look) Status() int {
	if l.web == nil {
		return 0
	}
	return l.web.Status
}

// Guard: защита, которая ответила вместо сайта; nil - ответил он сам или ответа не было.
func (l *Look) Guard() *guard.Seen {
	if l.web == nil {
		return nil
	}
	return l.web.Guard
}

type Finding struct {
	Area  string       `json:"area,omitempty"`
	Level report.Level `json:"level"`
	Text  string       `json:"text"`
	Fix   string       `json:"fix,omitempty"`

	told string // то же для клиента
}

// Part: кто обслуживает имя - сайт, почту или DNS.
type Part struct {
	ID    string       `json:"id"`
	Level report.Level `json:"level"`
	Title string       `json:"title"`
	Lines []string     `json:"lines,omitempty"`
	Note  string       `json:"note,omitempty"`
}

// run: проверка, которая идет. Записи приходят из разных горутин.
type run struct {
	mu   sync.Mutex
	look Look
	news func(Look)
}

// Show: имя для чтения.
func Show(host string) string {
	if s, err := idna.Display.ToUnicode(host); err == nil {
		return s
	}
	return host
}

// Run спрашивает DNS про host и открывает https://host/ так, как сказано в how. news зовется после каждого ответа. false - остановили раньше,
// чем все кончилось, и показывать такой итог нельзя.
func Run(ctx context.Context, host string, how Ask, news func(Look)) (Look, bool) {
	limited, cancel := context.WithTimeout(ctx, allLimit)
	defer cancel()
	r := &run{news: news, look: Look{Host: host, Show: Show(host), Ask: how.Asked(), ask: how, Started: time.Now(), Steps: reach.Blank(), DMARC: Record{Type: policyKind, State: Asking}, Speed: blankSpeed()}}
	for _, k := range Kinds {
		r.look.Records = append(r.look.Records, Record{Type: k, State: Asking})
	}
	r.tell(func(*Look) {})
	var wg, side sync.WaitGroup
	side.Go(func() {
		rec, _ := ask(limited, "_dmarc."+host, "TXT")
		rec.Type = policyKind
		if rec.State == Absent {
			rec.Why = "у этого имени своей записи нет"
		}
		r.tell(func(l *Look) { l.DMARC = rec })
	})
	defer side.Wait()
	for i, k := range Kinds {
		wg.Go(func() {
			start := time.Now()
			rec, reply := ask(limited, host, k)
			took := time.Since(start)
			r.tell(func(l *Look) {
				l.Records[i] = rec
				l.asked(k, rec.State, took)
				if l.Zone == "" {
					l.Zone = reply.Zone
				}
			})
		})
	}
	wg.Wait()
	if list := r.look.public(); len(list) > 0 && limited.Err() == nil {
		web := reach.Run(limited, host, reach.Options{
			Page: pageBytes, Header: how.header(),
			// Адреса спрошены один раз и уже проверены: другой ответ DNS не уведет соединение во внутреннюю сеть.
			Lookup: func(context.Context, string) ([]netip.Addr, error) { return list, nil },
			OnStep: func(s reach.Step) {
				r.tell(func(l *Look) {
					if j := slices.IndexFunc(l.Steps, func(o reach.Step) bool { return o.ID == s.ID }); j >= 0 {
						l.Steps[j] = s
					}
				})
			},
		})
		r.tell(func(l *Look) {
			l.web, l.Cert, l.Page = web, certOf(web), pageOf(host, web)
			web.Page = nil // разобрано, сама разметка больше не нужна
			l.Tunnel = web.Way != nil && web.Way.Tunnel
			l.timed(web)
		})
	}
	side.Wait()
	if ctx.Err() != nil {
		return Look{}, false
	}
	r.look.Ended = time.Now()
	r.look.judge(r.look.Ended)
	return r.look, true
}

func (r *run) tell(change func(*Look)) {
	r.mu.Lock()
	defer r.mu.Unlock()
	change(&r.look)
	r.look.Parts, r.look.Tabs = r.look.parts(), r.look.tabs()
	now := r.look
	now.Records, now.Steps, now.Speed = slices.Clone(now.Records), slices.Clone(now.Steps), slices.Clone(now.Speed)
	r.news(now)
}

func (l *Look) record(kind string) *Record {
	return &l.Records[slices.Index(Kinds, kind)]
}

// addrs: все адреса имени по порядку ответа.
func (l *Look) addrs() []netip.Addr {
	var out []netip.Addr
	for _, k := range []string{"A", "AAAA"} {
		for _, v := range l.record(k).Values {
			out = append(out, v.addr)
		}
	}
	return out
}

func (l *Look) public() []netip.Addr {
	return slices.DeleteFunc(l.addrs(), func(a netip.Addr) bool { return !Public(a) })
}

// Addrs: внешние адреса имени, как их назвал публичный DNS.
func (l *Look) Addrs() []netip.Addr { return l.public() }

// Located: про адреса публичный DNS уже ответил.
func (l *Look) Located() bool {
	return l.record("A").State != Asking && l.record("AAAA").State != Asking
}

// Peer: адрес, с которым соединилась проверка.
func (l *Look) Peer() string {
	if l.web == nil {
		return ""
	}
	return l.web.Peer
}

func certOf(web *reach.Result) *Cert {
	if web.Leaf == nil {
		return nil
	}
	c := &Cert{Till: web.Leaf.NotAfter, From: web.Leaf.NotBefore, Issuer: issuer(web.Leaf), Good: web.Stop != reach.TLS, print: sha256.Sum256(web.Leaf.Raw)}
	for _, n := range web.Leaf.DNSNames {
		c.Names = append(c.Names, plain(n))
	}
	return c
}
