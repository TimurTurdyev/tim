package oneoff

import (
	"context"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/TimurTurdyev/tim/internal/webnet"
	"github.com/TimurTurdyev/tim/internal/webnet/fakenet"
	"github.com/TimurTurdyev/tim/report"
)

func TestPage(t *testing.T) {
	const good = `<html><head><title> Мой  сайт </title><meta name=Description content="О сайте"><link rel="canonical" href="/"></head><body><h1>Раз</h1><svg><title>нет</title></svg><template><h1>нет</h1></template><h1>Два</h1></body>`
	addrs := []string{"192.0.2.17"}
	states := func(p *Page) string {
		var out []string
		for _, m := range p.marks() {
			out = append(out, m.mark.State)
		}
		return strings.Join(out, " ")
	}
	cases := []struct {
		name, states, why string
		site              fakenet.Site
		check             func(*Page) bool
	}{
		{"обычная", "ok ok ok none ok", "", fakenet.Site{Body: good, Gzip: true}, func(p *Page) bool {
			return p.Title.Text == "Мой сайт" && p.Heads == 2 && p.leads == sameHome && !p.Closed && !p.Cut
		}},
		{"пустая разметка", "none none none none none", "", fakenet.Site{Body: "<p>нет ничего"}, nil},
		{"windows-1251", "ok none none none none", "", fakenet.Site{Body: "<title>\xcc\xe8\xf0</title>", Heads: map[string]string{"Content-Type": "text/html; charset=windows-1251"}}, func(p *Page) bool { return p.Title.Text == "Мир" }},
		{"оборвалась в заголовке", "fail fail fail fail fail", "", fakenet.Site{Body: "<head><title>Начало" + strings.Repeat("x", 100), BodyEnd: "cut"}, nil},
		{"оборвалась после заголовка", "ok fail fail fail fail", "", fakenet.Site{Body: "<head><title>Весь</title><p>" + strings.Repeat("x", 100), BodyEnd: "cut"}, nil},
		{"больше предела", "ok fail fail fail fail", "", fakenet.Site{Body: "<title>Весь</title><p>" + strings.Repeat("x", pageBytes), Gzip: true}, func(p *Page) bool { return p.Cut }},
		{"noindex", "ok none none ok none", "", fakenet.Site{Body: `<title>a</title><meta name="robots" content="NOINDEX, follow">`}, func(p *Page) bool { return p.Closed }},
		{"noindex после длинных правил", "none none none ok none", "", fakenet.Site{Body: `<meta name=robots content="` + strings.Repeat("max-snippet:1, ", 40) + `"><meta name=robots content="noindex">`}, func(p *Page) bool { return p.Closed }},
		{"noindex в заголовке", "ok none none ok none", "", fakenet.Site{Body: `<title>a</title>`, Heads: map[string]string{"X-Robots-Tag": "none"}}, func(p *Page) bool { return p.Closed }},
		{"noindex одному роботу", "ok none none none none", "", fakenet.Site{Body: `<title>a</title>`, Heads: map[string]string{"X-Robots-Tag": "otherbot: noindex"}}, func(p *Page) bool { return !p.Closed }},
		{"canonical в теле", "none none none none none", "", fakenet.Site{Body: `<body><p>a<link rel=canonical href="https://x.invalid/">`}, nil},
		{"canonical чужой", "none none ok none none", "", fakenet.Site{Body: `<link rel=canonical href="https://x.invalid/">`}, func(p *Page) bool { return p.leads == otherSite }},
		{"canonical от чужого base", "none none ok none none", "", fakenet.Site{Body: `<base href="https://other.invalid/"><link rel=canonical href="/">`}, func(p *Page) bool { return p.leads == otherSite }},
		{"кусок страницы, 206", "fail fail fail fail fail", "", fakenet.Site{Body: `<h1>partial<!--`, Status: 206}, func(p *Page) bool { return p.Cut }},
		{"обрыв посреди тега", "ok fail fail fail fail", "", fakenet.Site{Body: `<title>Весь</title><body><h1>Нача<a href="` + strings.Repeat("x", 100), BodyEnd: "cut"}, nil},
		{"не HTML", "fail fail fail fail fail", "не страницей HTML", fakenet.Site{Body: "{}", Heads: map[string]string{"Content-Type": "application/json"}}, nil},
		{"ошибка", "fail fail fail fail fail", "кодом 503", fakenet.Site{Body: good, Status: 503}, nil},
		{"перенаправление", "fail fail fail fail fail", "другой адрес", fakenet.Site{Body: good, Status: 301, Location: "/a"}, nil},
	}
	for _, c := range cases {
		c.site.Addrs = addrs
		l := look(t, &c.site)
		if l.Page == nil || states(l.Page) != c.states || !strings.Contains(l.Page.Why, c.why) || c.check != nil && !c.check(l.Page) {
			t.Errorf("%s: %+v", c.name, l.Page)
			continue
		}
		if c.site.Status == 0 && (l.Verdict.Key != "open 200" || l.Cert == nil || !l.Cert.Good) {
			t.Errorf("%s: тело испортило ответ: %+v", c.name, l.Verdict)
		}
	}
}

// Страница оборвалась: разрешающий robots выше не значит, что запрета нет ниже, а найденный запрет остается запретом.
func TestCutRobots(t *testing.T) {
	page := func(robots, end string) Look {
		return look(t, &fakenet.Site{Addrs: []string{"192.0.2.17"}, Body: `<title>a</title><meta name=robots content="` + robots + `"><p>` + strings.Repeat("x", 9000), BodyEnd: end})
	}
	whole, open, shut := page("follow", ""), page("follow", "cut"), page("noindex, follow", "cut")
	said := func(l Look) string {
		i := slices.IndexFunc(l.pageFacts(), func(f Fact) bool { return f.Name == "Показ в поиске" })
		return l.pageFacts()[i].Text
	}
	if !strings.Contains(said(whole), "не найден") || !strings.Contains(said(open), "не удалось") || !strings.Contains(said(shut), "просит") {
		t.Errorf("%q %q %q", said(whole), said(open), said(shut))
	}
	robots := func(was, now Look) []Change { // сертификат у подставных сайтов каждый раз новый
		return slices.DeleteFunc(Compare(was, now).Changes, func(c Change) bool { return c.Name != robotsName })
	}
	if d := Compare(whole, open); len(robots(whole, open)) > 0 || !strings.Contains(strings.Join(d.Unsure, " "), robotsName) {
		t.Errorf("%+v", d)
	}
	if c := robots(page("noindex", ""), shut); len(c) > 0 {
		t.Errorf("%+v", c)
	}
	if c := robots(whole, shut); len(c) != 1 || c[0].Tone != report.Warn {
		t.Errorf("%+v", c)
	}
}

// Зависшее тело ждут недолго, и ответа с сертификатом это не портит. Адрес меряется отдельно от остальных записей.
func TestSlow(t *testing.T) {
	const pause = 400 * time.Millisecond
	run := func(slow, end string) Look {
		n, err := fakenet.New(func() map[string]fakenet.Site {
			return map[string]fakenet.Site{host: {Addrs: []string{"192.0.2.17"}, MX: []string{"10 mx.post.invalid."}, Body: "<title>Весь</title><p>" + strings.Repeat("x", 9000), BodyEnd: end}}
		}, func(_ context.Context, _, stage string) error {
			if stage == slow {
				time.Sleep(pause)
			}
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
		webnet.Use(n)
		t.Cleanup(func() { webnet.Use(webnet.Net{}) })
		l, _ := Run(t.Context(), host, Ask{}, func(Look) {})
		return l
	}
	l := run("ask-MX", "hang")
	if ms := l.timing(timeDNS).Ms; ms >= pause.Milliseconds() {
		t.Errorf("в замер адреса попал вопрос о почте: %d", ms)
	}
	if l.Verdict.Key != "open 200" || l.Page == nil || !l.Page.Cut || l.Page.Title.State != Found {
		t.Errorf("%+v %+v", l.Verdict, l.Page)
	}
	l = run("ask-AAAA", "")
	if ms, first := l.timing(timeDNS).Ms, l.timing(timeFirst).Ms; ms < pause.Milliseconds() || first >= pause.Milliseconds() {
		t.Errorf("адрес %d, первый байт %d", ms, first)
	}
	if broken := look(t, &fakenet.Site{Addrs: []string{"192.0.2.17"}, TCP: "refused"}); broken.timing(timeTCP).State != Skipped || broken.timing(timeDNS).State != Found {
		t.Errorf("%+v", broken.Speed)
	}
	if l = run("http", ""); l.timing(timeFirst).Ms < pause.Milliseconds() || l.timing(timeTLS).Ms >= pause.Milliseconds() {
		t.Errorf("%+v", l.Speed)
	}
}

func TestMailRows(t *testing.T) {
	mx := []string{"10 mx.post.invalid."}
	for _, c := range []struct {
		name  string
		site  fakenet.Site
		state string
		level report.Level
	}{
		{"политика есть", fakenet.Site{MX: mx, DMARC: []string{"v=DMARC1; p=reject; rua=mailto:a@b.invalid"}}, Found, report.OK},
		{"только наблюдение", fakenet.Site{MX: mx, DMARC: []string{"v=DMARC1; p=none"}}, Found, report.Warn},
		{"политики нет", fakenet.Site{MX: mx}, Absent, report.Warn},
		{"почты нет", fakenet.Site{}, Absent, report.Skip},
		{"не ответили", fakenet.Site{MX: mx, Deaf: map[string]string{"DMARC": "fail"}}, Unknown, report.Skip},
	} {
		c.site.Addrs = []string{"192.0.2.17"}
		l := look(t, &c.site)
		if r := l.mailRows()[2]; r.State != c.state || r.Level != c.level || l.Missing || l.Split || l.Verdict.Key != "open 200" {
			t.Errorf("%s: %+v %+v", c.name, r, l.Verdict)
		}
	}
}

// TTL, остаток дней и замеры меняются сами, признаки страницы и политика - нет.
func TestComparePage(t *testing.T) {
	a := fakenet.Site{Addrs: []string{"192.0.2.17"}, DMARC: []string{"v=DMARC1; p=none"}, Body: "<title>Был</title><h1>x</h1>", TTL: 60}
	b := a
	b.TTL = 15
	was, now := look(t, &a), look(t, &b)
	now.Cert = was.Cert
	if d := Compare(was, now); len(d.Changes)+len(d.Unsure) != 0 {
		t.Errorf("шум принят за перемену: %+v", d)
	}
	b.DMARC, b.Body = []string{"v=DMARC1; p=reject"}, `<title>Стал</title><meta name=robots content=noindex><h1>x</h1>`
	now = look(t, &b)
	now.Cert = was.Cert
	var names []string
	for _, c := range Compare(was, now).Changes {
		names = append(names, c.Name)
	}
	if got := strings.Join(names, ","); got != "DMARC,Заголовок страницы,Robots" {
		t.Error(got)
	}
	if again := Compare(was, look(t, &a)); len(again.Changes) != 1 || again.Changes[0].Name != certName || again.Changes[0].Note == "" && again.Changes[0].Was[0] == again.Changes[0].Now[0] {
		t.Errorf("другой сертификат не замечен: %+v", again)
	}
	b.BodyEnd, b.Body = "cut", "<title>Был</title>"+strings.Repeat("<p>", 100)
	now = look(t, &b)
	if d := Compare(was, now); !strings.Contains(strings.Join(d.Unsure, " "), "неизвестно про") {
		t.Errorf("%+v", d)
	}
}

// Перемена, которой не видно в самом признаке, не теряется, а посторонняя TXT у _dmarc переменой политики не считается.
func TestCompareQuiet(t *testing.T) {
	const policy = "v=DMARC1; p=reject"
	names := func(a, b fakenet.Site) string {
		a.Addrs, b.Addrs = []string{"192.0.2.17"}, []string{"192.0.2.17"}
		was, now := look(t, &a), look(t, &b)
		now.Cert = was.Cert
		var out []string
		for _, c := range Compare(was, now).Changes {
			out = append(out, c.Name)
		}
		return strings.Join(out, ",")
	}
	link := `<link rel=canonical href="/">`
	for name, c := range map[string]struct {
		was, now fakenet.Site
		want     string
	}{
		"чужая TXT":       {fakenet.Site{DMARC: []string{policy, "verify=1"}}, fakenet.Site{DMARC: []string{policy, "verify=2"}}, ""},
		"стало два H1":    {fakenet.Site{Body: "<h1>x</h1>"}, fakenet.Site{Body: "<h1>x</h1><h1>y</h1>"}, headName},
		"H1 у оборванной": {fakenet.Site{Body: "<h1>x</h1>"}, fakenet.Site{Body: "<h1>x</h1><h1>y</h1>" + strings.Repeat("<p>z</p>", 50), BodyEnd: "cut"}, ""},
		"сменился base":   {fakenet.Site{Body: link}, fakenet.Site{Body: `<base href="https://other.invalid/">` + link}, linkName},
	} {
		if got := names(c.was, c.now); got != c.want {
			t.Errorf("%s: %q", name, got)
		}
	}
}

// Две недочитанные страницы: что изменилось, известно не все, и об этом сказано.
func TestCompareCut(t *testing.T) {
	const top = `<title>a</title><meta name=description content=b><link rel=canonical href="/"><meta name=robots content=noindex>`
	empty := strings.Repeat(" ", 9000)
	for name, c := range map[string]struct {
		was, now, end string
		changes       int
		unsure        string
	}{
		"первый H1 прежний":    {top + "<h1>x</h1><p>", top + "<h1>x</h1><h1>y</h1><p>", "", 0, "число H1"},
		"первый H1 другой":     {top + "<h1>x</h1><p>", top + "<h1>y</h1><h1>z</h1><p>", "", 1, "число H1"},
		"до разметки не дошло": {empty + "<title>A</title>", empty + "<title>B</title>", "cut", 0, "не прочитали оба раза"},
	} {
		site := func(body string) *fakenet.Site {
			return &fakenet.Site{Addrs: []string{"192.0.2.17"}, Status: map[bool]int{true: 206, false: 200}[c.end == ""], Body: body, BodyEnd: c.end}
		}
		was, now := look(t, site(c.was)), look(t, site(c.now))
		now.Cert = was.Cert
		if d := Compare(was, now); len(d.Changes) != c.changes || !strings.Contains(strings.Join(d.Unsure, " "), c.unsure) || strings.Contains(Letter(now, d), "ничего не изменилось") {
			t.Errorf("%s: %+v", name, d)
		}
	}
}

func TestReportKeepsSecrets(t *testing.T) {
	const mark = "LEAKMARK"
	body := `<title>` + mark + `<script>1</script></title><meta name=description content="` + mark + `"><link rel=canonical href="https://` + mark + `.invalid/` + mark + `?k=` + mark + `"><meta name=robots content="noindex,` + mark + `"><h1>` + mark + `</h1>`
	was := look(t, &fakenet.Site{Addrs: []string{"192.0.2.17"}, TXT: []string{"k=" + mark}, Status: 302, Location: "https://" + mark + ".invalid/" + mark})
	now := look(t, &fakenet.Site{Addrs: []string{"192.0.2.18", "10.0.0.8"}, MX: []string{"10 " + mark + ".invalid."}, NS: []string{mark + ".invalid."}, TXT: []string{"v=spf1 include:" + mark + " ~all"},
		DMARC: []string{"v=DMARC1; p=" + mark}, Body: body, Heads: map[string]string{"X-Robots-Tag": mark}})
	d := Compare(was, now)
	for name, text := range map[string]string{"отчет": Report(now, d), "письмо": Letter(now, d), "первый отчет": Report(was, nil)} {
		for _, no := range []string{mark, strings.ToLower(mark), "192.0.2", "10.0.0", "utun", "<script", "http://", "https://", "Fake CA"} {
			if strings.Contains(text, no) {
				t.Errorf("%s: внутри %q", name, no)
			}
		}
		if !strings.Contains(text, host) {
			t.Errorf("%s: нет имени", name)
		}
	}
	if text := Report(now, d); !strings.Contains(text, "просит") || !strings.Contains(text, "По сравнению") || !strings.Contains(text, "найден, всего 2") {
		t.Error(text)
	}
}
