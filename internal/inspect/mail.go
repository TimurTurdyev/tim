package inspect

import (
	"context"
	"errors"
	"net"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/TimurTurdyev/tim/internal/dnsq"
	"github.com/TimurTurdyev/tim/internal/level"
	"github.com/TimurTurdyev/tim/internal/ui"
)

// DKIMSelectors: частые селекторы почтовых провайдеров и рассыльщиков. Селектор может быть любым,
// поэтому их отсутствие в этом списке не доказывает, что подписи нет.
var DKIMSelectors = []string{
	// общие
	"default", "dkim", "mail", "smtp", "mx", "key1", "dkim1", "dkim2",
	// Mail.ru, Яндекс, VK, российские хостинги
	"mailru", "yandex", "beget", "timeweb", "reg", "rumail",
	// Google Workspace, Microsoft 365, Zoho, Fastmail, Proton, Apple
	"google", "selector1", "selector2", "zoho", "zohomail", "fm1", "fm2", "fm3",
	"protonmail", "protonmail2", "protonmail3", "sig1",
	// рассыльщики
	"k1", "k2", "k3", "s1", "s2", "s1024", "sendgrid", "mandrill", "mailjet",
	"pm", "postmark", "hs1", "hs2", "cm", "everlytickey1", "titan",
}

// unreadFinding стоит на месте вывода о записи, которую не удалось прочитать.
var unreadFinding = []Finding{{Level: level.Skip, Text: "не прочитан: DNS не ответил"}}

// Finding: вывод проверки.
type Finding struct {
	Level level.Level
	Text  string
	// Why: короткая причина для итоговой строки, без подробностей.
	Why string
}

// AnalyzeSPF оценивает TXT-записи домена: должна быть ровно одна v=spf1.
func AnalyzeSPF(txt []string) (string, []Finding) {
	var spf []string
	for _, t := range txt {
		if strings.HasPrefix(strings.ToLower(strings.TrimSpace(t)), "v=spf1") {
			spf = append(spf, t)
		}
	}
	switch len(spf) {
	case 0:
		return "", []Finding{{level.Bad, "SPF нет: почту от имени домена может слать кто угодно", "нет SPF"}}
	case 1:
	default:
		return spf[0], []Finding{{level.Bad, "SPF-записей " + strconv.Itoa(len(spf)) + ": по RFC это ошибка, проверка провалится", "несколько SPF"}}
	}
	var out []Finding
	lookups, all := 0, ""
	for _, term := range strings.Fields(strings.ToLower(spf[0]))[1:] {
		mech := strings.TrimLeft(term, "+-~?")
		name, _, _ := strings.Cut(mech, ":")
		name, _, _ = strings.Cut(name, "/")
		switch {
		case name == "include" || name == "a" || name == "mx" || name == "ptr" || name == "exists" || strings.HasPrefix(mech, "redirect="):
			lookups++
		case name == "all":
			all = term
		}
	}
	switch all {
	case "-all":
		out = append(out, Finding{level.OK, "-all: чужие серверы отклоняются", ""})
	case "~all":
		out = append(out, Finding{level.OK, "~all: чужие серверы помечаются как подозрительные", ""})
	case "+all", "all":
		out = append(out, Finding{level.Bad, "+all: разрешено слать любому серверу, SPF бесполезен", "SPF разрешает всем"})
	case "?all":
		out = append(out, Finding{level.Warn, "?all: нейтрально, чужие серверы не отсекаются", "SPF нейтрален"})
	default:
		if !strings.Contains(strings.ToLower(spf[0]), "redirect=") {
			out = append(out, Finding{level.Warn, "нет механизма all: что делать с чужими серверами, не сказано", "SPF без all"})
		}
	}
	if lookups > 10 {
		out = append(out, Finding{level.Warn, "DNS-механизмов " + strconv.Itoa(lookups) + " (больше 10): часть получателей отбросит SPF", "SPF больше 10 запросов"})
	}
	return spf[0], out
}

// IsDMARC: эта TXT-запись - политика, а не что-то постороннее у того же имени.
func IsDMARC(txt string) bool {
	first, _, _ := strings.Cut(txt, ";")
	k, v, _ := strings.Cut(first, "=")
	return strings.EqualFold(strings.TrimSpace(k), "v") && strings.EqualFold(strings.TrimSpace(v), "DMARC1")
}

// AnalyzeDMARC оценивает TXT-записи _dmarc.<домен>.
func AnalyzeDMARC(txt []string) (string, []Finding) {
	rec, many := "", 0
	for _, t := range txt {
		if IsDMARC(t) {
			rec = t
			many++
		}
	}
	if rec == "" {
		return "", []Finding{{level.Bad, "DMARC нет: получатели не знают, что делать с подделкой", "нет DMARC"}}
	}
	tags, policies := map[string]string{}, 0
	for _, part := range strings.Split(rec, ";") {
		k, v, ok := strings.Cut(strings.TrimSpace(part), "=")
		if ok {
			k = strings.ToLower(strings.TrimSpace(k))
			tags[k] = strings.TrimSpace(v)
			if k == "p" {
				policies++
			}
		}
	}
	if many > 1 {
		return rec, []Finding{{level.Bad, "записей DMARC несколько: получатели не применят ни одну", "DMARC с ошибкой"}}
	}
	if policies > 1 {
		return rec, []Finding{{level.Bad, "p= указано несколько раз: получатели вправе не применять такую запись", "DMARC с ошибкой"}}
	}
	var out []Finding
	switch strings.ToLower(tags["p"]) {
	case "reject":
		out = append(out, Finding{level.OK, "p=reject: подделки отклоняются", ""})
	case "quarantine":
		out = append(out, Finding{level.OK, "p=quarantine: подделки уходят в спам", ""})
	case "none":
		out = append(out, Finding{level.Warn, "p=none: только наблюдение, подделки доходят", "DMARC только наблюдает"})
	default:
		out = append(out, Finding{level.Bad, "нет политики p=", "DMARC без политики"})
	}
	if pct := tags["pct"]; pct != "" && pct != "100" {
		out = append(out, Finding{level.Warn, "pct=" + pct + ": политика применяется не ко всем письмам", "DMARC не для всех писем"})
	}
	if tags["rua"] == "" {
		out = append(out, Finding{level.Info, "нет rua: отчёты о подделках никуда не приходят", ""})
	}
	return rec, out
}

// Mail: записи почты домена.
type Mail struct {
	// NoAnswer: DNS не ответил вовремя - про почту ничего не известно, это не "нет MX".
	NoAnswer bool
	// Unread: записи, на вопрос о которых ответа не было, - MX, SPF, DKIM, DMARC. Есть они или нет, неизвестно.
	Unread []string  `json:"-"`
	At     time.Time `json:"-"` // когда начали спрашивать
	NullMX bool
	MX     []string
	SPF    string
	DMARC  string
	DKIM   map[string]string
	SPFF   []Finding
	DMRF   []Finding
	// DMARCOther: другие TXT на _dmarc - их кладут туда по ошибке, и DMARC среди них не видно.
	DMARCOther []string
}

// rooted: с точкой на конце резолвер не пробует домены поиска, и их "нет такого имени" не заслоняет сбой.
func rooted(name string) string { return strings.TrimSuffix(name, ".") + "." }

// silent: ответа не было. "Такой записи нет" - это ответ.
func silent(err error) bool {
	dnsErr, ok := errors.AsType[*net.DNSError](err)
	return err != nil && (!ok || !dnsErr.IsNotFound)
}

func lookupTXT(ctx context.Context, r *net.Resolver, name string) (txt []string, unread bool) {
	txt, err := r.LookupTXT(ctx, rooted(name))
	for i := range txt {
		txt[i] = ui.Plain(txt[i])
	}
	return txt, silent(err)
}

func MailCheck(domain string, selectors []string) *Mail {
	return mailCheck(dnsq.Resolver(), domain, selectors)
}

func mailCheck(r *net.Resolver, domain string, selectors []string) *Mail {
	ctx, cancel := context.WithTimeout(context.Background(), Timeout)
	defer cancel()
	m := &Mail{DKIM: map[string]string{}, At: time.Now()}
	var noSPF, noDMARC, noDKIM bool
	var wg sync.WaitGroup
	var mu sync.Mutex
	wg.Go(func() {
		mx, err := r.LookupMX(ctx, rooted(domain))
		m.NoAnswer = silent(err)
		for _, r := range mx {
			h := strings.TrimSuffix(r.Host, ".")
			if h == "" {
				m.NullMX = true
				continue
			}
			m.MX = append(m.MX, h+" "+strconv.Itoa(int(r.Pref)))
		}
	})
	wg.Go(func() {
		var txt []string
		if txt, noSPF = lookupTXT(ctx, r, domain); noSPF {
			m.SPFF = unreadFinding
			return
		}
		m.SPF, m.SPFF = AnalyzeSPF(txt)
	})
	wg.Go(func() {
		var txt []string
		if txt, noDMARC = lookupTXT(ctx, r, "_dmarc."+domain); noDMARC {
			m.DMRF = unreadFinding
			return
		}
		m.DMARC, m.DMRF = AnalyzeDMARC(txt)
		for _, t := range txt {
			if !IsDMARC(t) {
				m.DMARCOther = append(m.DMARCOther, t)
			}
		}
	})
	for _, sel := range selectors {
		wg.Go(func() {
			txt, unread := lookupTXT(ctx, r, sel+"._domainkey."+domain)
			mu.Lock()
			defer mu.Unlock()
			noDKIM = noDKIM || unread
			for _, t := range txt {
				if strings.Contains(t, "p=") {
					m.DKIM[sel] = t
					return
				}
			}
		})
	}
	wg.Wait()
	for _, part := range []struct {
		name   string
		unread bool
	}{{"MX", m.NoAnswer}, {"SPF", noSPF}, {"DKIM", noDKIM && len(m.DKIM) == 0}, {"DMARC", noDMARC}} {
		if part.unread {
			m.Unread = append(m.Unread, part.name)
		}
	}
	return m
}

// Part: оценка одной части почты - MX, SPF, DKIM или DMARC. Skip - ответа на вопрос о ней не было.
type Part struct {
	Name  string
	Level level.Level
	Why   []string `json:",omitempty"`
	// At: когда спрашивали, если ответ получен; Miss: когда спрашивали последний раз без ответа.
	At   time.Time `json:",omitzero"`
	Miss time.Time `json:",omitzero"`
}

// Old: ответ есть, но после него спросили еще раз и ответа не получили.
func (p Part) Old() bool { return p.Level != level.Skip && p.Miss.After(p.At) }

// Parts: оценка почты по частям.
func (m *Mail) Parts() []Part {
	of := func(name string, list []Finding) Part {
		p := Part{Name: name, Level: level.OK}
		for _, f := range list {
			if f.Level < level.Warn {
				continue
			}
			p.Level = max(p.Level, f.Level)
			if f.Why != "" {
				p.Why = append(p.Why, f.Why)
			}
		}
		return p
	}
	spf, dmarc := of("SPF", m.SPFF), of("DMARC", m.DMRF)
	dkim, mx := Part{Name: "DKIM", Level: level.OK}, Part{Name: "MX", Level: level.OK}
	if len(m.DKIM) == 0 {
		// Селектор DKIM может быть любым: отсутствие на частых не доказывает, что подписи нет.
		dkim.Level, dkim.Why = level.Warn, []string{"DKIM на частых селекторах не найден"}
	}
	switch {
	case m.NullMX && m.SPF != "" && m.DMARC != "":
		// Домен явно сказал, что почту не принимает: это осознанная настройка, а не дыра.
		spf, dmarc, dkim = Part{Name: "SPF", Level: level.OK}, Part{Name: "DMARC", Level: level.OK}, Part{Name: "DKIM", Level: level.OK}
	case m.NullMX && len(m.Unread) > 0:
		dkim = Part{Name: "DKIM", Level: level.OK}
	case !m.NullMX && len(m.MX) == 0:
		mx.Level, mx.Why = level.Bad, []string{"нет MX"}
	}
	parts := []Part{spf, dmarc, dkim, mx}
	for i, p := range parts {
		parts[i].At = m.At
		if slices.Contains(m.Unread, p.Name) && (p.Name != "DKIM" || !m.NullMX) {
			parts[i] = Part{Name: p.Name, Level: level.Skip, Miss: m.At}
		}
	}
	return parts
}

// Judge: общая оценка по частям и короткие причины. ok - почта принимается и защищена от подделок; warn - работает, но
// есть чего не хватает; bad - есть серьезная дыра или почты нет; skip - ответили не на все, а в прочитанном бед нет.
func Judge(parts []Part) (verdict level.Level, reasons []string) {
	var unread []string
	for _, p := range parts {
		if p.Level == level.Skip {
			unread = append(unread, p.Name+" не прочитан")
			continue
		}
		verdict = max(verdict, p.Level)
		for _, why := range p.Why {
			if p.Old() {
				why += " (прежний ответ)"
			}
			if !slices.Contains(reasons, why) {
				reasons = append(reasons, why)
			}
		}
	}
	switch {
	case len(unread) == len(parts):
		return level.Skip, []string{"DNS не ответил"}
	case len(unread) > 0 && verdict < level.Warn:
		verdict = level.Skip
	}
	return verdict, append(reasons, unread...)
}

// Verdict: общая оценка почты домена и короткие причины.
func (m *Mail) Verdict() (verdict level.Level, reasons []string) { return Judge(m.Parts()) }
