// Package reach: открывается ли https-адрес сайта с этой машины и на каком шаге обрывается. Один запрос на одном
// соединении: о других точках сети и других адресах он ничего не говорит.
package reach

import (
	"context"
	"crypto/x509"
	"net"
	"net/http"
	"net/netip"
	"slices"
	"time"

	"github.com/TimurTurdyev/tim/internal/guard"
	"github.com/TimurTurdyev/tim/internal/webnet"
	"github.com/TimurTurdyev/tim/report"
)

// Шаги по порядку на экране.
const (
	DNS   = "dns"
	Route = "route"
	TCP   = "tcp"
	TLS   = "tls"
	HTTP  = "http"
)

// Состояния шага.
const (
	Waiting = "wait" // очередь не дошла
	Asking  = "ask"  // идет
	Done    = "done" // есть ответ, хороший или плохой
	Failed  = "fail" // оборвалось
	Late    = "late" // не ответил в срок
	Skipped = "skip" // не проверено
)

// pageLimit: сколько ждать начало страницы, когда заголовки уже пришли.
const pageLimit = 5 * time.Second

// Order: шаги и их имена для человека.
var (
	Order = []string{DNS, Route, TCP, TLS, HTTP}
	names = map[string]string{DNS: "DNS", Route: "Маршрут", TCP: "Соединение", TLS: "TLS", HTTP: "HTTP"}
)

// Usual: обычные сроки.
var Usual = Limits{DNS: 5 * time.Second, TCP: 5 * time.Second, TLS: 5 * time.Second, HTTP: 10 * time.Second}

// Step: что известно об одном шаге.
type Step struct {
	ID    string       `json:"id"`
	Name  string       `json:"name"`
	State string       `json:"state"`
	Level report.Level `json:"level"`
	Text  string       `json:"text,omitempty"`
	Note  string       `json:"note,omitempty"`
	Rule  string       `json:"rule,omitempty"` // у маршрута: что настроено для адреса; на факт не влияет
	Ms    int64        `json:"ms,omitempty"`
	At    time.Time    `json:"at,omitzero"`
}

// Way: куда на деле ушло соединение.
type Way struct {
	Iface   string `json:"iface,omitempty"`
	Gateway string `json:"gateway,omitempty"`
	Tunnel  bool   `json:"tunnel"`
	Note    string `json:"note,omitempty"`
}

// Result: чем кончилась проверка. Stop - шаг, на котором она остановилась; пусто - дошла до ответа.
type Result struct {
	Host     string       `json:"host"`
	Started  time.Time    `json:"started"`
	Ended    time.Time    `json:"ended,omitzero"`
	Steps    []Step       `json:"steps"`
	Stop     string       `json:"stop,omitempty"`
	Canceled bool         `json:"canceled,omitempty"`
	Level    report.Level `json:"level"`
	Text     string       `json:"text"`
	Brief    string       `json:"brief,omitempty"` // то же в паре слов, для строки списка
	Fix      string       `json:"fix,omitempty"`
	Addrs    []string     `json:"addrs,omitempty"`
	Peer     string       `json:"peer,omitempty"` // адрес, с которым соединились
	Way      *Way         `json:"way,omitempty"`
	CertTill time.Time    `json:"cert_until,omitzero"`
	Status   int          `json:"status,omitempty"`
	Redirect string       `json:"redirect,omitempty"` // куда отправил ответ, без пути и параметров
	Next     string       `json:"-"`                  // страница, на которую он отправил, если в ее адресе нет ничего необычного
	Cookie   bool         `json:"-"`                  // ответ ставил cookie
	Proxy    bool         `json:"proxy,omitempty"`    // для адреса задан прокси, запроса не было
	Guard    *guard.Seen  `json:"guard,omitempty"`    // вместо сайта ответила его защита от роботов
	Mark     string       `json:"-"`                  // Options.Mark

	// Err и Leaf нужны только сразу после проверки: чем оборвалось и какой сертификат показал сервер, даже непринятый.
	Err  error             `json:"-"`
	Leaf *x509.Certificate `json:"-"`
	// First: от отправленного запроса до первого байта ответа. Page - начало тела, если его просили.
	First time.Duration `json:"-"`
	Page  *Page         `json:"-"`
	// Refusal: что пришло вместо страницы при коде 4xx, если его просили прочитать.
	Refusal *Refusal `json:"-"`
}

// Page: начало страницы, уже распакованное. Cut - прочитано не все. Data пусто, если пришла не страница.
type Page struct {
	Type   string // Content-Type
	Robots []string
	HTML   bool
	Cut    bool
	Data   []byte
}

// Limits: сколько ждать каждый шаг.
type Limits struct{ DNS, TCP, TLS, HTTP time.Duration }

// Options: чем дополнить проверку. OnStep зовется по порядку, из одной горутины.
type Options struct {
	Limits Limits
	OnStep func(Step)
	// Way: куда ушло соединение с local на peer; nil - спросить систему.
	Way func(local, peer netip.Addr) Way
	// Rule: настроенный обход VPN для этого имени и адреса, словами; nil - не смотреть.
	Rule func(peer netip.Addr) string
	// Lookup: откуда взять адреса; nil - спросить систему. Соединение идет только с тем, что вернулось.
	Lookup func(ctx context.Context, host string) ([]netip.Addr, error)
	// Dial: чем соединяться; nil - обычным путем системы.
	Dial func(ctx context.Context, network, address string) (net.Conn, error)
	// Path: какую страницу открыть; пусто - главную.
	Path string
	// Mark: метка запроса. Она уходит в Referer, и веб-сервер дописывает ее к своей записи об ошибке.
	Mark string
	// Header: свои заголовки запроса поверх обычных. В итог и в сообщения они не попадают.
	Header http.Header
	// Page: сколько байт страницы прочитать после ответа; 0 - тело не читается. На итог шагов чтение не влияет.
	Page int64
	// Refusal: при коде 4xx прочитать начало страницы ошибки.
	Refusal bool
}

// Blank: шаги, которых еще не было.
func Blank() []Step {
	out := make([]Step, 0, len(Order))
	for _, id := range Order {
		out = append(out, Step{ID: id, Name: names[id], State: Waiting})
	}
	return out
}

// Step: шаг результата по его имени.
func (r *Result) Step(id string) *Step {
	i := slices.IndexFunc(r.Steps, func(s Step) bool { return s.ID == id })
	if i < 0 {
		return &Step{ID: id, Name: names[id], State: Skipped}
	}
	return &r.Steps[i]
}

// Run открывает https://host/ и рассказывает о каждом шаге по мере готовности.
func Run(ctx context.Context, host string, o Options) *Result {
	if o.Limits == (Limits{}) {
		o.Limits = Usual
	}
	if o.OnStep == nil {
		o.OnStep = func(Step) {}
	}
	if o.Rule == nil {
		o.Rule = func(netip.Addr) string { return "" }
	}
	if o.Way == nil {
		o.Way = SystemWay
	}
	if o.Dial == nil {
		o.Dial = webnet.DialContext
	}
	if o.Lookup == nil {
		o.Lookup = webnet.Lookup
	}
	w := &walk{ctx: ctx, o: o, r: &Result{Host: host, Started: time.Now(), Steps: Blank(), Mark: o.Mark}}
	w.all()
	return w.r
}
