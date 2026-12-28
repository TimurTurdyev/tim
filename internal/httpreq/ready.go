package httpreq

import (
	"encoding/base64"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"golang.org/x/net/http/httpguts"

	"github.com/TimurTurdyev/tim/internal/kit"
)

// ownHeaders задает сам транспорт: иначе ушло бы не то, что показано.
var ownHeaders = []string{"Host", "Content-Length", "Connection", "Transfer-Encoding", "Accept-Encoding", "Keep-Alive",
	"Te", "Trailer", "Upgrade", "Expect", "Http2-Settings"}

// single: заголовки, вторую строку которых серверы читают по-разному.
var single = []string{"Authorization", "Cookie", "Content-Type", "User-Agent", "Origin", "Referer"}

// secretWords: по этим словам в имени заголовка его значение считается секретом.
var secretWords = []string{"authorization", "cookie", "token", "secret", "password", "passwd", "api-key", "apikey",
	"access-key", "session", "signature", "credential", "private", "csrf", "xsrf", "jwt"}

// Ready: проверенный запрос со всеми значениями. После сборки не меняется: что показано, то и уйдет.
type Ready struct {
	method  string
	addr    address
	url     *url.URL
	headers []Field
	body    []byte
	has     bool // тело есть, пусть и пустое
	secret  bool
	proxy   *url.URL
	notes   []string
	limit   time.Duration
}

// Look: что уйдет на самом деле, без секретов.
type Look struct {
	Method  string   `json:"method"`
	Origin  string   `json:"origin"` // схема, имя и порт
	Path    string   `json:"path"`   // путь и параметры, вместо секретов ***
	Headers []Field  `json:"headers"`
	HasBody bool     `json:"has_body"`
	Body    int      `json:"body_bytes"`
	Proxy   string   `json:"proxy,omitempty"` // без имени и пароля
	Notes   []string `json:"notes,omitempty"`
	Changes bool     `json:"changes"` // метод может что-то изменить
	Secret  bool     `json:"secret"`  // в запросе есть секреты
}

// SecretName: значение такого заголовка не показывается и не сохраняется.
func SecretName(name string) bool {
	name = strings.ToLower(strings.TrimSpace(name))
	return name == "x-auth" || slices.ContainsFunc(secretWords, func(w string) bool { return strings.Contains(name, w) })
}

// Prepare собирает запрос. file - тело как есть, без подстановки; nil - тело из шаблона.
func Prepare(t Template, list []Var, file []byte, limit time.Duration) (*Ready, error) {
	if file != nil {
		t.BodyKind, t.Body = "", ""
	}
	if err := t.check(); err != nil {
		return nil, err
	}
	if limit < MinTime || limit > MaxTime {
		return nil, fault("url", "время ожидания - от 1 секунды до 10 минут")
	}
	v, err := newVars(list)
	if err != nil {
		return nil, err
	}
	r := &Ready{method: t.Method, limit: limit}
	if r.addr, err = v.address(t); err != nil {
		return nil, err
	}
	if err := r.fill(v, t, file); err != nil {
		return nil, err
	}
	if err := v.lack(); err != nil {
		return nil, err
	}
	if r.url, err = r.addr.url(); err != nil {
		return nil, err
	}
	r.secret = r.secret || slices.ContainsFunc(t.Names(), func(n string) bool { return v.list[n].Secret }) ||
		slices.ContainsFunc(t.Query, func(p Pair) bool { return p.Secret && !p.Off && p.Value != "" })
	if r.proxy, err = proxyFor(r.url); err != nil {
		return nil, err
	}
	r.explain()
	return r, nil
}

// Preview: что уйдет, когда секретов еще нет или их не стоит читать. Вместо них - условные значения, которых не видно.
// С ошибкой возвращается и цель, если она уже понятна.
func Preview(t Template, list []Var, file []byte) (Look, error) {
	list, t.Query, t.Headers = slices.Clone(list), slices.Clone(t.Query), slices.Clone(t.Headers)
	for i := range list {
		if list[i].Secret {
			list[i].Value = "1"
		}
	}
	for _, rows := range [][]Pair{t.Query, t.Headers} {
		for i, p := range rows {
			if p.Value == "" && p.Name != "" && (p.Secret || SecretName(p.Name)) {
				rows[i].Value, rows[i].Secret = "1", true
			}
		}
	}
	if t.Auth.Kind != "" && t.Auth.Value == "" {
		t.Auth.Value = "1"
	}
	r, err := Prepare(t, list, file, UsualTime)
	if err == nil {
		return r.Look(), nil
	}
	look := Look{Method: t.Method, Changes: Changes(t.Method), Headers: []Field{}}
	if v, bad := newVars(list); bad == nil {
		if a, bad := v.address(t); bad == nil {
			look.Origin, look.Path = a.Origin(), a.shown
		}
	}
	return look, err
}

// Origin: схема, имя и порт цели.
func (r *Ready) Origin() string { return r.addr.Origin() }

// Changes: запрос может что-то изменить на сервере.
func (r *Ready) Changes() bool { return Changes(r.method) }

func (r *Ready) Look() Look {
	l := Look{Method: r.method, Origin: r.Origin(), Path: r.addr.shown, HasBody: r.has, Body: len(r.body),
		Notes: r.notes, Changes: r.Changes(), Secret: r.secret, Headers: []Field{}}
	for _, h := range r.headers {
		if h.Secret {
			h.Value = hiddenMark
		}
		l.Headers = append(l.Headers, h)
	}
	if r.proxy != nil {
		l.Proxy = r.proxy.Scheme + "://" + r.proxy.Host
	}
	return l
}

func (r *Ready) explain() {
	if r.addr.fragment {
		r.notes = append(r.notes, "Часть адреса после # на сервер не уходит")
	}
	if r.proxy != nil && r.addr.scheme == "http" {
		r.notes = append(r.notes, "Запрос без шифрования идет через прокси: он видит заголовки и тело")
	}
	if r.has && !r.Changes() {
		r.notes = append(r.notes, "У "+r.method+" есть тело: часть серверов его не читает")
	}
}

func (r *Ready) fill(v *vars, t Template, file []byte) error {
	if err := r.rows(v, t.Headers); err != nil {
		return err
	}
	if err := r.auth(v, t.Auth); err != nil {
		return err
	}
	kind := ""
	switch {
	case file != nil:
		if len(file) > MaxFile {
			return fault("body", "тело больше 16 МБ")
		}
		r.body, r.has, kind = file, true, "application/octet-stream"
		if utf8.Valid(file) {
			kind = "text/plain; charset=utf-8"
		}
	case t.BodyKind == BodyText:
		body, _, err := v.plain("body", t.Body)
		if err != nil {
			return err
		}
		r.body, r.has, kind = []byte(body), true, "text/plain; charset=utf-8"
	case t.BodyKind == BodyJSON:
		// Сначала сам шаблон: место ошибки должно совпасть с тем, что в поле.
		if err := CheckJSON(t.Body); err != nil {
			return err
		}
		body, err := v.json(t.Body)
		if err != nil {
			return err
		}
		// Подставленное уже не шаблон: {{ в значении - просто текст.
		if kit.CheckJSON(body) != nil {
			return fault("body", "после подстановки переменных получился не JSON")
		}
		r.body, r.has, kind = []byte(body), true, "application/json"
	}
	if len(r.body) > MaxFile {
		return fault("body", "тело после подстановки больше 16 МБ")
	}
	for _, h := range []Field{{Name: "Content-Type", Value: kind}, {Name: "Accept", Value: "*/*"}, {Name: "User-Agent", Value: "tim"}} {
		if h.Value != "" && !r.named(h.Name) {
			r.headers = append(r.headers, h)
		}
	}
	size := 0
	for _, h := range r.headers {
		size += len(h.Name) + len(h.Value) + 4
	}
	if size > MaxHeaders {
		return fault("headers", "заголовки больше 64 КБ")
	}
	return nil
}

func (r *Ready) named(name string) bool {
	return slices.ContainsFunc(r.headers, func(h Field) bool { return h.Name == name })
}

func (r *Ready) rows(v *vars, rows []Pair) error {
	for _, p := range rows {
		if p.Off || p.Name == "" && p.Value == "" {
			continue
		}
		value, secret, err := v.plain("headers", p.Value)
		if err != nil {
			return err
		}
		name, err := headerName(p.Name)
		if err != nil {
			return err
		}
		if p.Secret || SecretName(name) {
			if value, err = v.private("headers", p.Value); err != nil {
				return err
			}
		}
		if slices.Contains(single, name) && r.named(name) {
			return fault("headers", "заголовок %s задан дважды", name)
		}
		value = strings.Trim(value, " \t")
		if !headerValue(value) {
			return fault("headers", "в значении заголовка %s перевод строки или управляющий символ", name)
		}
		if value == "" && len(v.missing) == 0 && (p.Secret || SecretName(name)) {
			return fault("headers", "впиши значение заголовка %s: оно не хранится", name)
		}
		h := Field{Name: name, Value: value, Secret: p.Secret || secret || SecretName(name)}
		r.secret = r.secret || h.Secret && value != ""
		r.headers = append(r.headers, h)
	}
	return nil
}

// OwnHeader: заголовок ставит сам транспорт, своим его не задать.
func OwnHeader(name string) bool {
	name = http.CanonicalHeaderKey(strings.TrimSpace(name))
	return slices.Contains(ownHeaders, name) || strings.HasPrefix(name, "Proxy-")
}

// Header: заголовок с проверенными именем и значением. В тексте ошибки значения нет.
func Header(name, value string) (Field, error) {
	name, err := headerName(name)
	if err != nil {
		return Field{}, err
	}
	if value = strings.Trim(value, " \t"); !headerValue(value) {
		return Field{}, fault("headers", "в значении заголовка %s перевод строки или управляющий символ", name)
	}
	return Field{Name: name, Value: value, Secret: SecretName(name)}, nil
}

func headerName(s string) (string, error) {
	s = strings.Trim(s, " \t")
	if !httpguts.ValidHeaderFieldName(s) {
		return "", fault("headers", "имя заголовка - латинские буквы, цифры и дефис, без пробелов и двоеточия")
	}
	s = http.CanonicalHeaderKey(s)
	if OwnHeader(s) {
		return "", fault("headers", "заголовок %s ставит сам tim", s)
	}
	return s, nil
}

func headerValue(s string) bool { return httpguts.ValidHeaderFieldValue(s) && utf8.ValidString(s) }

func (r *Ready) auth(v *vars, a Auth) error {
	if a.Kind == "" {
		return nil
	}
	value, err := v.private("auth", a.Value)
	if err != nil {
		return err
	}
	name := "Authorization"
	switch a.Kind {
	case AuthBearer:
		if strings.ContainsAny(value, " \t") {
			return fault("auth", "в токене пробел: слово Bearer tim ставит сам")
		}
		value = prefixed("Bearer ", value)
	case AuthBasic:
		user, err := v.private("auth", a.User)
		if err != nil {
			return err
		}
		if strings.Contains(user, ":") {
			return fault("auth", "в имени для Basic не бывает двоеточия")
		}
		if user != "" || value != "" {
			value = "Basic " + base64.StdEncoding.EncodeToString([]byte(user+":"+value))
		}
	case AuthKey:
		if name, err = headerName(orUsual(a.Header)); err != nil {
			return fault("auth", "%v", err)
		}
	}
	if value == "" && len(v.missing) == 0 {
		return fault("auth", "%s", map[string]string{AuthBearer: "впиши токен", AuthBasic: "впиши имя и пароль", AuthKey: "впиши ключ"}[a.Kind])
	}
	if !headerValue(value) {
		return fault("auth", "в значении авторизации перевод строки или управляющий символ")
	}
	if r.named(name) {
		return fault("auth", "%s уже есть среди заголовков: оставь что-то одно", name)
	}
	r.secret = true
	r.headers = append(r.headers, Field{Name: name, Value: value, Secret: true})
	return nil
}

func prefixed(scheme, value string) string {
	if value == "" {
		return ""
	}
	return scheme + value
}

func orUsual(header string) string {
	if strings.TrimSpace(header) == "" {
		return usualKeyHeader
	}
	return header
}

// CheckJSON проверяет тело JSON, в котором еще стоят {{ссылки}}.
func CheckJSON(s string) error {
	masked, err := maskJSON(s)
	if err != nil {
		return err
	}
	return kitFault(kit.CheckJSON(masked))
}

// FormatJSON ставит отступы, не меняя чисел, порядка, повторов и самих {{ссылок}}.
func FormatJSON(s string) (string, error) {
	masked, err := maskJSON(s)
	if err != nil {
		return "", err
	}
	out, err := kit.PrettyJSON(masked)
	if err != nil {
		return "", kitFault(err)
	}
	return unmask(s, masked, out), nil
}

func kitFault(err error) error {
	if err == nil {
		return nil
	}
	f := fault("body", "%s", err.Error())
	if k, ok := err.(*kit.Fault); ok { //nolint:errorlint // разбор отдает ее саму, без обертки
		f.Offset = k.Offset
	}
	return f
}

// maskJSON ставит вместо ссылок знаки, допустимые в JSON, той же длины: места в тексте не сдвигаются.
func maskJSON(s string) (string, error) {
	list, err := pieces(s, true)
	if err != nil {
		return "", fault("body", "%v", err)
	}
	b := []byte(s)
	for _, p := range list {
		switch {
		case p.name != "" && !p.quoted:
			copy(b[p.from:p.to], strings.Repeat("1", p.to-p.from))
		case p.name != "" || p.to-p.from != len(p.text):
			copy(b[p.from:p.to], strings.Repeat("x", p.to-p.from))
		}
	}
	return string(b), nil
}

// unmask: в out те же знаки, что в masked, отличаются только пробелы вне строк.
func unmask(s, masked, out string) string {
	var b strings.Builder
	space := func(c byte) bool { return c == ' ' || c == '\n' || c == '\t' || c == '\r' }
	at, quoted := 0, false
	for i := 0; i < len(out); i++ {
		c := out[i]
		if !quoted && space(c) {
			b.WriteByte(c)
			continue
		}
		for !quoted && at < len(masked) && space(masked[at]) {
			at++
		}
		b.WriteByte(s[at])
		at++
		switch {
		case quoted && c == '\\' && i+1 < len(out):
			i++
			b.WriteByte(s[at])
			at++
		case c == '"':
			quoted = !quoted
		}
	}
	return b.String()
}
