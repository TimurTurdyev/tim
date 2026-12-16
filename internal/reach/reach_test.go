package reach

import (
	"context"
	"encoding/json"
	"net/http"
	"net/netip"
	"net/url"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/TimurTurdyev/tim/internal/health"
	"github.com/TimurTurdyev/tim/internal/inspect"
	"github.com/TimurTurdyev/tim/internal/level"
	"github.com/TimurTurdyev/tim/internal/webnet"
	"github.com/TimurTurdyev/tim/internal/webnet/fakenet"
	"github.com/TimurTurdyev/tim/report"
)

const v4, v6 = "192.0.2.17", "2001:db8::17"

func network(t *testing.T, wait fakenet.Wait, list map[string]fakenet.Site) {
	t.Helper()
	n, err := fakenet.New(func() map[string]fakenet.Site { return list }, wait)
	if err != nil {
		t.Fatal(err)
	}
	webnet.Use(n)
	t.Cleanup(func() { webnet.Use(webnet.Net{}) })
}

func quick() Options {
	return Options{Limits: Limits{100 * time.Millisecond, 700 * time.Millisecond, 200 * time.Millisecond, 200 * time.Millisecond},
		Way: func(_, peer netip.Addr) Way { return Way{Iface: "utun4", Tunnel: true, Note: "до " + peer.String()} }}
}

// Что бы ни оборвалось, пройденные шаги остаются, а непройденные названы непроверенными.
func TestStops(t *testing.T) {
	ok := []string{v4}
	for name, c := range map[string]struct {
		site   fakenet.Site
		states string
		text   string
		say    string // что сказано на последнем шаге
		level  report.Level
	}{
		"открыт":            {fakenet.Site{Addrs: ok}, "done done done done done", "Открывается, ответ 200", "200 за", report.OK},
		"404":               {fakenet.Site{Addrs: ok, Status: 404}, "done done done done done", "кодом 404", "404 за", report.Warn},
		"503":               {fakenet.Site{Addrs: ok, Status: 503}, "done done done done done", "ошибкой 503", "503 за", report.Bad},
		"переадресация":     {fakenet.Site{Addrs: ok, Status: 301, Location: "https://www.shop.invalid/in?token=secret"}, "done done done done done", "отправляет на https://www.shop.invalid", "301 за", report.OK},
		"нет имени":         {fakenet.Site{}, "fail skip skip skip skip", "Имя не нашлось", "Адресов у имени нет", report.Bad},
		"DNS молчит":        {fakenet.Site{DNS: fakenet.Hang}, "late skip skip skip skip", "DNS не ответил", "Ответа нет", report.Bad},
		"DNS с ошибкой":     {fakenet.Site{DNS: fakenet.Fail}, "fail skip skip skip skip", "DNS ответил ошибкой", "server misbehaving", report.Bad},
		"порт закрыт":       {fakenet.Site{Addrs: ok, TCP: fakenet.Refused}, "done skip fail skip skip", "отказал в соединении", "Порт 443 закрыт", report.Bad},
		"таймаут TCP":       {fakenet.Site{Addrs: ok, TCP: fakenet.Hang}, "done skip late skip skip", "Таймаут соединения", "не ответил за", report.Bad},
		"таймаут TLS":       {fakenet.Site{Addrs: ok, TLS: fakenet.Hang}, "done done done late skip", "Таймаут TLS", "Сертификат не получен за", report.Bad},
		"TLS оборван":       {fakenet.Site{Addrs: ok, TLS: fakenet.Cut}, "done done done fail skip", "оборвал TLS", "оборвал рукопожатие", report.Bad},
		"просрочен":         {fakenet.Site{Addrs: ok, TLS: fakenet.Expired}, "done done done fail skip", "Сертификат просрочен", "действовал до", report.Bad},
		"чужое имя":         {fakenet.Site{Addrs: ok, TLS: fakenet.Alien}, "done done done fail skip", "Сертификат не принят", "не на этот домен", report.Bad},
		"запрос без ответа": {fakenet.Site{Addrs: ok, HTTP: fakenet.Hang}, "done done done done late", "не ответил на запрос", "Ответа нет", report.Bad},
		"ответ оборван":     {fakenet.Site{Addrs: ok, HTTP: fakenet.Cut}, "done done done done fail", "не дал ответа", "закрыл соединение", report.Bad},
	} {
		list := map[string]fakenet.Site{"shop.invalid": c.site}
		if name == "нет имени" {
			list = nil
		}
		network(t, nil, list)
		o := quick()
		var told []string
		o.OnStep = func(s Step) { told = append(told, s.ID+" "+s.State) }
		r := Run(context.Background(), "shop.invalid", o)
		var states []string
		last := ""
		for _, s := range r.Steps {
			states = append(states, s.State)
			if s.State != Skipped && s.ID != Route {
				last = s.Text
			}
			if s.State == Skipped && s.ID != Route && !strings.HasPrefix(s.Text, "Пропущен") {
				t.Errorf("%s: пропуск %s не назван: %q", name, s.ID, s.Text)
			}
			if !slices.Contains(told, s.ID+" "+s.State) {
				t.Errorf("%s: о шаге %s %s не сказано: %v", name, s.ID, s.State, told)
			}
		}
		if got := strings.Join(states, " "); got != c.states || !strings.Contains(r.Text, c.text) || !strings.Contains(last, c.say) || r.Level != c.level {
			t.Errorf("%s: %s, %v %q, %q", name, got, r.Level, r.Text, last)
		}
		if strings.Contains(r.Redirect+r.Text, "token") {
			t.Errorf("%s: параметры адреса попали в результат: %q", name, r.Redirect)
		}
	}
}

// Маршрут берется для победившего соединения, а не для первого адреса из DNS.
func TestWinner(t *testing.T) {
	network(t, nil, map[string]fakenet.Site{"shop.invalid": {Addrs: []string{v6, v4}, Dead: []string{v6}}})
	r := Run(context.Background(), "shop.invalid", quick())
	if r.Peer != v4 || !strings.Contains(r.Step(Route).Note, "до "+v4) || r.Step(Route).Text != "через VPN, utun4" {
		t.Errorf("%s, маршрут %+v", r.Peer, r.Step(Route))
	}
	if n := r.Step(DNS).Note; !strings.Contains(n, v6) || !strings.Contains(r.Step(TCP).Note, "Адрес соединения: "+v4) {
		t.Errorf("DNS %q, соединение %q", n, r.Step(TCP).Note)
	}
	network(t, nil, map[string]fakenet.Site{"shop.invalid": {Addrs: []string{v6, v4}}})
	if r := Run(context.Background(), "shop.invalid", quick()); r.Peer != v6 {
		t.Errorf("первым должен ответить IPv6, а ответил %s", r.Peer)
	}
}

// Без соединения первый адрес из DNS не выдается за фактический маршрут; правило обхода стоит отдельно от факта.
func TestRouteFact(t *testing.T) {
	site := fakenet.Site{Addrs: []string{v6, v4}, TCP: fakenet.Hang}
	network(t, nil, map[string]fakenet.Site{"shop.invalid": site})
	o := quick()
	o.Rule = func(peer netip.Addr) string { return "правило для " + peer.String() }
	r := Run(context.Background(), "shop.invalid", o)
	if s := r.Step(Route); r.Way != nil || r.Peer != "" || s.State != Skipped || !strings.Contains(s.Note, "Только запись таблицы для "+v6+", одного из 2") || s.Rule != "" {
		t.Errorf("%+v %+v", s, r.Way)
	}
	site.TCP, site.Dead = "", []string{v6}
	network(t, nil, map[string]fakenet.Site{"shop.invalid": site})
	r = Run(context.Background(), "shop.invalid", o)
	if s := r.Step(Route); s.Text != "через VPN, utun4" || s.Rule != "правило для "+v4 {
		t.Errorf("%+v", s)
	}
}

// С заданным прокси запроса нет совсем, и адрес прокси никуда не попадает.
func TestProxy(t *testing.T) {
	asked := false
	n, err := fakenet.New(func() map[string]fakenet.Site { asked = true; return nil }, nil)
	if err != nil {
		t.Fatal(err)
	}
	n.Proxy = func(*http.Request) (*url.URL, error) { return url.Parse("http://user:secret@proxy.invalid:3128") }
	webnet.Use(n)
	t.Cleanup(func() { webnet.Use(webnet.Net{}) })
	r := Run(context.Background(), "shop.invalid", quick())
	data, _ := json.Marshal(r)
	if asked || !r.Proxy || r.Level != report.Skip || strings.Contains(string(data), "proxy.invalid") || strings.Contains(string(data), "secret") {
		t.Errorf("запрос был: %v, %s", asked, data)
	}
	for _, s := range r.Steps {
		if s.State != Skipped || !strings.Contains(s.Text, "прокси") {
			t.Errorf("%+v", s)
		}
	}
}

func TestCancel(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	network(t, func(ctx context.Context, _, stage string) error {
		if stage == "tls" {
			cancel()
			<-ctx.Done()
		}
		return ctx.Err()
	}, map[string]fakenet.Site{"shop.invalid": {Addrs: []string{v4}}})
	r := Run(ctx, "shop.invalid", quick())
	if !r.Canceled || r.Level != report.Skip || r.Stop != TLS || r.Step(TCP).State != Done || r.Step(TLS).State != Skipped {
		t.Errorf("%+v", r)
	}
}

// Общая проверка: таймаут рукопожатия - не "сертификата нет", а просрочка видна как просрочка.
func TestCertWords(t *testing.T) {
	network(t, nil, map[string]fakenet.Site{"slow.invalid": {Addrs: []string{v4}, TLS: fakenet.Hang}, "old.invalid": {Addrs: []string{"192.0.2.18"}, TLS: fakenet.Expired}})
	c := health.Cert("slow.invalid")
	if c.Text != "не получен" || !strings.Contains(c.Detail, "не ответил за 5 с") || !strings.Contains(c.Detail, "неизвестно") {
		t.Errorf("%+v", c)
	}
	if _, err := inspect.Cert("slow.invalid", "443"); !inspect.TimedOut(err) {
		t.Errorf("не похоже на таймаут: %v", err)
	}
	if c := health.Cert("old.invalid"); c.Level != level.Bad || c.Text == "не получен" {
		t.Errorf("%+v", c)
	}
}

// Ответ после перенаправления принадлежит тому, кто его дал. Путь и параметры в нем не называются.
func TestAnsweredElsewhere(t *testing.T) {
	to := func(where string) fakenet.Site {
		return fakenet.Site{Addrs: []string{v4}, Status: 302, Location: where}
	}
	network(t, nil, map[string]fakenet.Site{
		"b.invalid": {Addrs: []string{v4}, Status: 503}, "ok.invalid": {Addrs: []string{v4}}, "down.invalid": {Addrs: []string{v4}, TCP: fakenet.Refused},
		"a.invalid": to("https://b.invalid/in?key=secret"), "fine.invalid": to("https://ok.invalid/"), "gone.invalid": to("https://down.invalid/?key=secret"), "self.invalid": to("https://self.invalid/in?key=secret"),
	})
	for host, want := range map[string]struct {
		by    string
		level report.Level
	}{
		"a.invalid": {"b.invalid", report.Bad}, "b.invalid": {"", report.Bad}, "fine.invalid": {"", report.OK}, "gone.invalid": {"down.invalid", report.Bad},
	} {
		c := health.Site("https://" + host)
		if c.By != want.by || c.Level != want.level || strings.Contains(c.Detail+c.Fix, "secret") || want.by != "" && (!strings.Contains(c.Detail, want.by) || strings.Contains(c.Fix, "журнал")) {
			t.Errorf("%s: %+v", host, c)
		}
	}
}

// Сайт отправил на свою же страницу: сервер свой, но ответила не главная, и ее адрес не называется.
func TestAnsweredByOwnPage(t *testing.T) {
	for final, want := range map[string]string{
		"https://a.invalid": "", "https://a.invalid/": "", "https://A.invalid/in?key=secret": "другую страницу", "http://a.invalid/": "по http", "https://a.invalid:8443/": "a.invalid:8443",
	} {
		c := health.SiteOf("https://a.invalid", &inspect.Page{Final: final, Status: 503}, nil)
		if (want == "") != (c.By == "") || !strings.Contains(c.By, want) || c.Level != report.Bad || strings.Contains(c.Detail+c.Fix+c.By, "secret") {
			t.Errorf("%s: %+v", final, c)
		}
	}
	if c := health.SiteOf("https://a.invalid", &inspect.Page{Final: "https://b.invalid/", Status: 200}, nil); c.Level != report.OK || c.By != "" {
		t.Errorf("%+v", c)
	}
}

// Внутренним назван только адрес, с которым соединились, а про VPN сказано, пока сайт не ответил сам.
func TestCaveats(t *testing.T) {
	const lan, ula = "192.168.50.7", "fd00:db8::7"
	for name, c := range map[string]struct {
		site fakenet.Site
		want []string
	}{
		"публичный открыт":        {fakenet.Site{Addrs: []string{v4}}, nil},
		"публичный, таймаут TLS":  {fakenet.Site{Addrs: []string{v4}, TLS: fakenet.Hang}, []string{"через VPN"}},
		"публичный, просрочен":    {fakenet.Site{Addrs: []string{v4}, TLS: fakenet.Expired}, nil},
		"публичный, HTTP молчит":  {fakenet.Site{Addrs: []string{v4}, HTTP: fakenet.Hang}, nil},
		"внутренний открыт":       {fakenet.Site{Addrs: []string{lan}}, []string{lan + " - внутренний адрес"}},
		"внутренний, таймаут TLS": {fakenet.Site{Addrs: []string{lan}, TLS: fakenet.Hang}, []string{lan + " - внутренний адрес", "через VPN"}},
		"ULA": {fakenet.Site{Addrs: []string{ula}}, []string{ula + " - внутренний адрес"}},
		"ответил публичный из двух":    {fakenet.Site{Addrs: []string{lan, v4}, Dead: []string{lan}}, nil},
		"ответил внутренний из двух":   {fakenet.Site{Addrs: []string{v4, lan}, Dead: []string{v4}}, []string{lan + " - внутренний адрес"}},
		"смешанный без соединения":     {fakenet.Site{Addrs: []string{lan, v4}, TCP: fakenet.Refused}, nil},
		"оба внутренние, нет ответа":   {fakenet.Site{Addrs: []string{lan, ula}, TCP: fakenet.Refused}, []string{"Все адреса внутренние"}},
		"внутренний, соединения нет":   {fakenet.Site{Addrs: []string{lan}, TCP: fakenet.Refused}, []string{lan + " - внутренний адрес"}},
		"имени нет, говорить не о чем": {fakenet.Site{}, nil},
	} {
		network(t, nil, map[string]fakenet.Site{"shop.invalid": c.site})
		got := Run(context.Background(), "shop.invalid", quick()).Caveats()
		if !slices.EqualFunc(got, c.want, strings.Contains) {
			t.Errorf("%s: %q, жду %q", name, got, c.want)
		}
	}
	network(t, nil, map[string]fakenet.Site{"shop.invalid": {Addrs: []string{v4}, TLS: fakenet.Hang}})
	o := quick()
	o.Way = func(netip.Addr, netip.Addr) Way { return Way{Iface: "en0"} }
	if got := Run(context.Background(), "shop.invalid", o).Caveats(); got != nil {
		t.Errorf("мимо VPN: %q", got)
	}
}
