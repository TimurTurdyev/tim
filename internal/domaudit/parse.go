// Package domaudit: сведения о домене из публичных источников - сертификаты, адреса, живость.
package domaudit

import (
	"encoding/json"
	"errors"
	"html"
	"net/netip"
	"regexp"
	"sort"
	"strings"

	"golang.org/x/net/publicsuffix"

	"github.com/TimurTurdyev/tim/internal/netinfo"
	"github.com/TimurTurdyev/tim/internal/ui"
)

var titleRe = regexp.MustCompile(`(?is)<title[^>]*>(.*?)</title>`)

var trackerRes = []struct {
	kind string
	re   *regexp.Regexp
}{
	// id: только внутри Ya.Metrika({id: ...}): голое "id: 123456" есть в любом JSON на странице.
	{"Яндекс.Метрика", regexp.MustCompile(`(?:\bym\(|mc\.yandex\.ru/watch/|Ya\.Metrika2?\(\{\s*id:\s*)(\d{6,9})`)},
	{"Google Analytics", regexp.MustCompile(`\b(G-[A-Z0-9]{6,12}|UA-\d{4,10}-\d{1,4})\b`)},
	{"Google Tag Manager", regexp.MustCompile(`\b(GTM-[A-Z0-9]{4,8})\b`)},
	{"AdSense", regexp.MustCompile(`\b(ca-pub-\d{10,20})\b`)},
	{"Facebook Pixel", regexp.MustCompile(`fbq\('init',\s*'(\d{10,20})'`)},
	{"VK Pixel", regexp.MustCompile(`\b(VK-RTRG-\d+-\w+)\b`)},
}

// hostLine: имя целиком; подчёркивание бывает в служебных метках вроде _dmarc.
var hostLine = regexp.MustCompile(`^[a-z0-9_]([a-z0-9_-]*[a-z0-9_])?(\.[a-z0-9_]([a-z0-9_-]*[a-z0-9_])?)+$`)

// ParseCRT разбирает ответ crt.sh: поддомены домена и другие регистрируемые домены из тех же сертификатов.
func ParseCRT(data []byte, domain string) (subs, related []string, err error) {
	var rows []struct {
		NameValue string `json:"name_value"`
		Common    string `json:"common_name"`
	}
	if err := json.Unmarshal(data, &rows); err != nil {
		return nil, nil, err
	}
	// crt.sh отдаёт тысячи строк с одними и теми же именами: повторы отсеиваются сразу.
	seen := map[string]bool{}
	var names []string
	for _, r := range rows {
		for _, n := range append(strings.Split(r.NameValue, "\n"), r.Common) {
			if !seen[n] {
				seen[n] = true
				names = append(names, n)
			}
		}
	}
	subs, related = splitNames(names, domain)
	return subs, related, nil
}

// Title достаёт заголовок страницы, схлопывая пробелы.
func Title(body string) string {
	m := titleRe.FindStringSubmatch(body)
	if m == nil {
		return ""
	}
	t := strings.Join(strings.Fields(ui.Plain(html.UnescapeString(m[1]))), " ")
	if len([]rune(t)) > 70 {
		t = string([]rune(t)[:70]) + "..."
	}
	return t
}

// Tracker: счётчик или тег на странице.
type Tracker struct {
	Kind string `json:"kind"`
	ID   string `json:"id"`
}

// Trackers: счётчики аналитики со страницы. Полезно, чтобы свериться, тот ли счётчик стоит на сайте.
func Trackers(body string) []Tracker {
	var out []Tracker
	seen := map[string]bool{}
	for _, t := range trackerRes {
		for _, m := range t.re.FindAllStringSubmatch(body, -1) {
			id := m[1]
			if seen[id] {
				continue
			}
			seen[id] = true
			out = append(out, Tracker{Kind: t.kind, ID: id})
		}
	}
	return out
}

// ParseNeighbors: список доменов на том же адресе, по строке на домен.
func ParseNeighbors(out string, self string) []string {
	var list []string
	seen := map[string]bool{self: true}
	for _, l := range strings.Split(out, "\n") {
		n := strings.ToLower(strings.TrimSpace(l))
		if !hostLine.MatchString(n) || seen[n] {
			continue
		}
		seen[n] = true
		list = append(list, n)
	}
	sort.Strings(list)
	return list
}

// ParseHostSearch разбирает CSV "имя,адрес" построчно; seen - адреса имён по базе сервиса, rows - сколько строк пришло.
func ParseHostSearch(out, domain string) (subs []string, seen map[string]string, rows int, err error) {
	if strings.Contains(out, "API count exceeded") || strings.Contains(out, "error ") {
		return nil, nil, 0, errors.New(ui.Plain(strings.TrimSpace(firstLine(out))))
	}
	var names []string
	seen = map[string]string{}
	for line := range strings.SplitSeq(out, "\n") {
		name, ip, ok := strings.Cut(strings.TrimSpace(line), ",")
		if !ok {
			continue
		}
		names = append(names, name)
		if own, _ := splitNames([]string{name}, domain); len(own) == 1 && netinfo.IsPublic(ip) {
			seen[own[0]] = ip
		}
	}
	subs, _ = splitNames(names, domain)
	return subs, seen, len(names), nil
}

// ParseTHC разбирает список имён по строке на имя; rows - сколько строк пришло.
func ParseTHC(out, domain string) (subs []string, rows int) {
	names := strings.Fields(out)
	subs, _ = splitNames(names, domain)
	return subs, len(names)
}

// ParseSubdomainCenter разбирает JSON-массив имён.
func ParseSubdomainCenter(data []byte, domain string) ([]string, error) {
	var names []string
	if err := json.Unmarshal(data, &names); err != nil {
		return nil, errNotJSON
	}
	subs, _ := splitNames(names, domain)
	return subs, nil
}

func firstLine(s string) string {
	l, _, _ := strings.Cut(s, "\n")
	return l
}

// splitNames делит имена на поддомены домена и другие регистрируемые домены.
func splitNames(names []string, domain string) (subs, related []string) {
	domain = strings.ToLower(domain)
	seenS, seenR := map[string]bool{}, map[string]bool{}
	for _, n := range names {
		n = strings.TrimPrefix(strings.ToLower(strings.TrimSpace(n)), "*.")
		n = strings.TrimSuffix(n, ".")
		if _, err := netip.ParseAddr(n); err == nil || !hostLine.MatchString(n) {
			continue
		}
		if n == domain || strings.HasSuffix(n, "."+domain) {
			if !seenS[n] {
				seenS[n] = true
				subs = append(subs, n)
			}
			continue
		}
		reg, e := publicsuffix.EffectiveTLDPlusOne(n)
		if e == nil && reg != domain && !seenR[reg] && realZone(n) {
			seenR[reg] = true
			related = append(related, reg)
		}
	}
	sort.Strings(subs)
	sort.Strings(related)
	return subs, related
}

// realZone: имя лежит в настоящей зоне, а не в выдуманной вроде "traefik.default" из сертификата по умолчанию.
func realZone(name string) bool {
	suffix, icann := publicsuffix.PublicSuffix(name)
	return icann || strings.Contains(suffix, ".")
}
