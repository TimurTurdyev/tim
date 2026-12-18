package httpreq

import (
	"net/netip"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"unicode/utf8"

	"golang.org/x/net/idna"
)

// Что из знаков остается в адресе как набрано; остальное уходит процентами.
const (
	bare      = "-_.~"
	pathKeep  = bare + "!$&'()*+,;=:@/"
	queryKeep = bare + "!$&'()*+,;=:@/?[]"
)

// Части адреса: где стоит следующий кусок.
const (
	inHead = iota // схема, имя, порт
	inPath
	inQuery
	inFragment
)

var (
	labelRe    = regexp.MustCompile(`^[a-z0-9_]([a-z0-9_-]*[a-z0-9_])?$`)
	hostPartRe = regexp.MustCompile(`^[\p{L}\p{N}_.:\[\]-]*$`)
	numberRe   = regexp.MustCompile(`^(0x[0-9a-f]*|[0-9]+)$`)
)

// address: разобранный адрес. shown - путь и параметры со скрытыми секретами.
type address struct {
	scheme, host string
	port         int
	path, query  string
	force        bool // знак ? без параметров
	shown        string
	fragment     bool
	unicode      bool // имя пришлось перевести в punycode
}

// Origin: схема, имя и порт - то, к чему привязаны секреты.
func (a address) Origin() string { return a.scheme + "://" + a.hostPort(true) }

func (a address) hostPort(always bool) string {
	host := a.host
	if strings.Contains(host, ":") {
		host = "[" + host + "]"
	}
	if !always && (a.scheme == "http" && a.port == 80 || a.scheme == "https" && a.port == 443) {
		return host
	}
	return host + ":" + strconv.Itoa(a.port)
}

func (a address) target() string {
	if a.query != "" || a.force {
		return a.path + "?" + a.query
	}
	return a.path
}

// address собирает адрес: набранное в нем уходит буквально, строки таблицы - следом.
func (v *vars) address(t Template) (address, error) {
	if strings.TrimSpace(t.URL) == "" {
		return address{}, fault("url", "впиши адрес")
	}
	list, err := pieces(strings.TrimSpace(t.URL), false)
	if err != nil {
		return address{}, fault("url", "%v", err)
	}
	var full, shown strings.Builder
	add := func(real, masked string) { full.WriteString(real); shown.WriteString(masked) }
	for _, p := range list {
		if p.name == "" {
			add(p.text, p.text)
			continue
		}
		one, ok := v.value(p.name)
		if !ok {
			// Дальше разбирать нечего, но имена нужны все.
			for _, rest := range t.Names() {
				v.value(rest)
			}
			return address{}, v.lack()
		}
		where := place(full.String())
		if where == inHead {
			if one.Secret {
				return address{}, fault("url", "секретная переменная %s не может задавать схему, имя или порт: цель должна быть видна", p.name)
			}
			if strings.Contains(full.String(), "://") && !hostPartRe.MatchString(one.Value) {
				return address{}, fault("url", "в переменной %s лишнее для имени узла: там бывают только имя и порт", p.name)
			}
			if err := v.spend("url", len(one.Value)); err != nil {
				return address{}, err
			}
			add(one.Value, one.Value)
			continue
		}
		text := escape(one.Value, bare)
		if err := v.spend("url", len(text)); err != nil {
			return address{}, err
		}
		if one.Secret {
			add(text, hiddenMark)
		} else {
			add(text, text)
		}
	}
	a, err := parseAddress(full.String())
	if err != nil {
		return a, err
	}
	b, err := parseAddress(shown.String())
	if err != nil {
		return a, err
	}
	return a, v.table(&a, &b, t.Query)
}

// table дописывает строки таблицы параметров.
func (v *vars) table(a, b *address, rows []Pair) error {
	for _, p := range rows {
		if p.Off || p.Name == "" && p.Value == "" {
			continue
		}
		name, s1, err := v.plain("query", p.Name)
		if err != nil {
			return err
		}
		value, s2, err := v.plain("query", p.Value)
		if p.Secret && err == nil {
			value, err = v.private("query", p.Value)
		}
		if err != nil {
			return err
		}
		if p.Name == "" {
			return fault("query", "у параметра нет имени")
		}
		real, masked := escape(name, bare), escape(name, bare)
		if s1 {
			masked = hiddenMark
		}
		if !p.Bare || p.Value != "" {
			real += "=" + escape(value, bare)
			if s2 || p.Secret {
				masked += "=" + hiddenMark
			} else {
				masked += "=" + escape(value, bare)
			}
		}
		a.query, b.query = join(a.query, real), join(b.query, masked)
	}
	a.shown = b.target()
	if len(a.path)+len(a.query) > MaxURL {
		return fault("url", "адрес с параметрами длиннее 8 КБ")
	}
	return nil
}

func join(query, one string) string {
	if query == "" || strings.HasSuffix(query, "&") {
		return query + one
	}
	return query + "&" + one
}

// place: в какой части адреса окажется следующий знак.
func place(built string) int {
	_, rest, ok := strings.Cut(built, "://")
	if !ok {
		return inHead
	}
	i := strings.IndexAny(rest, `/?#\`)
	switch {
	case i < 0:
		return inHead
	case strings.Contains(rest, "#"):
		return inFragment
	case strings.Contains(rest, "?"):
		return inQuery
	}
	return inPath
}

func parseAddress(s string) (address, error) {
	var a address
	if strings.ContainsFunc(s, func(r rune) bool { return r < ' ' || r == 0x7f || r == utf8.RuneError }) {
		return a, fault("url", "в адресе перевод строки или управляющий символ")
	}
	scheme, rest, ok := strings.Cut(s, "://")
	a.scheme = strings.ToLower(scheme)
	if !ok || a.scheme != "http" && a.scheme != "https" {
		return a, fault("url", "адрес начинается с http:// или https://")
	}
	rest, fragment, _ := strings.Cut(rest, "#")
	a.fragment = fragment != ""
	rest, query, asked := strings.Cut(rest, "?")
	authority, path := rest, "/"
	if i := strings.IndexByte(rest, '/'); i >= 0 {
		authority, path = rest[:i], rest[i:]
	}
	if err := a.authority(authority); err != nil {
		return a, err
	}
	var err error
	if a.path, err = tidy(path, pathKeep); err != nil {
		return a, err
	}
	if a.query, err = tidy(query, queryKeep); err != nil {
		return a, err
	}
	a.force = asked && a.query == ""
	return a, nil
}

// authority: имя и порт. То, что разные программы читают по-разному, не принимается.
func (a *address) authority(s string) error {
	switch {
	case strings.Contains(s, "@"):
		return fault("url", "имя и пароль в адресе не принимаются: для них есть авторизация Basic")
	case strings.ContainsAny(s, "\\ %"):
		return fault("url", "в имени узла лишний знак")
	case s == "":
		return fault("url", "в адресе нет имени узла")
	}
	host, port, v6 := s, "", strings.HasPrefix(s, "[")
	if i := strings.LastIndexByte(s, ':'); i >= 0 && i > strings.LastIndexByte(s, ']') {
		host, port = s[:i], s[i+1:]
		n, err := strconv.Atoi(port)
		if err != nil || n < 1 || n > 65535 || strconv.Itoa(n) != port {
			return fault("url", "порт - число от 1 до 65535")
		}
		a.port = n
	} else {
		a.port = map[string]int{"http": 80, "https": 443}[a.scheme]
	}
	if v6 {
		ip, err := netip.ParseAddr(strings.TrimSuffix(strings.TrimPrefix(host, "["), "]"))
		if err != nil || !strings.HasSuffix(host, "]") || !ip.Is6() {
			return fault("url", "адрес IPv6 в скобках не разобрать")
		}
		a.host = ip.String()
		return nil
	}
	return a.name(host)
}

func (a *address) name(host string) error {
	a.host = strings.ToLower(host)
	if strings.ContainsFunc(host, func(r rune) bool { return r >= utf8.RuneSelf }) {
		ascii, err := idna.Lookup.ToASCII(host)
		if err != nil {
			return fault("url", "такого имени узла не бывает")
		}
		a.host, a.unicode = ascii, true
	}
	labels := strings.Split(strings.TrimSuffix(a.host, "."), ".")
	for _, l := range labels {
		if !labelRe.MatchString(l) || len(l) > 63 {
			return fault("url", "такого имени узла не бывает")
		}
	}
	if len(a.host) > 253 {
		return fault("url", "имя узла слишком длинное")
	}
	// 127.1, 0x7f.0.0.1 и 2130706433 одни программы считают адресом, другие - именем.
	if numberRe.MatchString(labels[len(labels)-1]) {
		if ip, err := netip.ParseAddr(a.host); err != nil || !ip.Is4() {
			return fault("url", "адрес IPv4 пишется четырьмя числами: 127.0.0.1")
		}
	}
	return nil
}

// tidy оставляет набранное как есть, а то, чему в адресе не место, переводит в проценты.
func tidy(s, keep string) (string, error) {
	for i := 0; i < len(s); i++ {
		if s[i] == '%' && (i+2 >= len(s) || !isHex(s[i+1]) || !isHex(s[i+2])) {
			return "", fault("url", "знак %% в адресе пишется %%25")
		}
	}
	return escape(s, keep+"%"), nil
}

func escape(s, keep string) string {
	const hex = "0123456789ABCDEF"
	var b strings.Builder
	for i := range len(s) {
		c := s[i]
		if c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || strings.IndexByte(keep, c) >= 0 {
			b.WriteByte(c)
			continue
		}
		b.WriteByte('%')
		b.WriteByte(hex[c>>4])
		b.WriteByte(hex[c&15])
	}
	return b.String()
}

func isHex(c byte) bool {
	return c >= '0' && c <= '9' || c >= 'a' && c <= 'f' || c >= 'A' && c <= 'F'
}

// url: тот же адрес для net/http. На провод обязан уйти ровно он.
func (a address) url() (*url.URL, error) {
	path, err := url.PathUnescape(a.path)
	if err != nil {
		return nil, fault("url", "путь не разобрать")
	}
	u := &url.URL{Scheme: a.scheme, Host: a.hostPort(false), Path: path, RawPath: a.path, RawQuery: a.query, ForceQuery: a.force}
	if u.RequestURI() != a.target() {
		return nil, fault("url", "такой путь не отправить без изменений")
	}
	return u, nil
}

// CheckURLText: можно ли хранить такой адрес. Имя с паролем на диск не попадет и через переменную.
func CheckURLText(s string) error {
	_, rest, ok := strings.Cut(s, "//")
	if !ok {
		rest = s
	}
	if i := strings.IndexAny(rest, "/?#"); i >= 0 {
		rest = rest[:i]
	}
	if strings.Contains(rest, "@") && (ok || strings.Contains(rest, ":")) {
		return fault("url", "имя и пароль в адресе не сохраняются: для них есть авторизация Basic")
	}
	return nil
}
