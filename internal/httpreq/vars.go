package httpreq

import (
	"encoding/json"
	"errors"
	"regexp"
	"slices"
	"strings"
	"unicode/utf8"
)

// hiddenMark стоит на месте секрета в том, что показывается.
const hiddenMark = "***"

var (
	nameRe = regexp.MustCompile(`^[\p{L}\p{N}_.-]+$`)
	refRe  = regexp.MustCompile(`^\{\{\s*([\p{L}\p{N}_.-]+)\s*\}\}$`)
	// schemeRe: слово схемы перед ссылкой, как в Authorization: Token {{key}}.
	schemeRe = regexp.MustCompile(`^(?i:Bearer|Basic|Token|ApiKey|Api-Key|Key) \{\{\s*[\p{L}\p{N}_.-]+\s*\}\}$`)

	errBraces = errors.New("после {{ нужно имя переменной и }}. Две скобки буквально пишутся \\{{")
)

// piece: кусок шаблона - текст либо имя переменной. from и to - место в исходной строке.
type piece struct {
	text, name string
	quoted     bool // в JSON: внутри строки
	from, to   int
}

// vars: значения на этот запуск и то, чего не хватило.
type vars struct {
	list    map[string]Var
	missing []string
	spent   map[string]int // сколько уже набралось в адресе, заголовках и теле
}

// CheckVarName: годится ли имя переменной.
func CheckVarName(s string) error {
	if !nameRe.MatchString(s) || utf8.RuneCountInString(s) > 60 {
		return errors.New("имя переменной - буквы, цифры, точка, - и _, до 60 знаков")
	}
	return nil
}

// Ref: строка целиком - одна ссылка {{имя}}.
func Ref(s string) (string, bool) {
	m := refRe.FindStringSubmatch(strings.TrimSpace(s))
	if m == nil {
		return "", false
	}
	return m[1], true
}

// Names: переменные шаблона по порядку появления, без повторов.
func (t Template) Names() []string {
	var out []string
	add := func(s string, js bool) {
		list, _ := pieces(s, js)
		for _, p := range list {
			if p.name != "" && !slices.Contains(out, p.name) {
				out = append(out, p.name)
			}
		}
	}
	add(t.URL, false)
	for _, rows := range [][]Pair{t.Query, t.Headers} {
		for _, p := range rows {
			if !p.Off {
				add(p.Name, false)
				add(p.Value, false)
			}
		}
	}
	if t.Auth.Kind == AuthBasic {
		add(t.Auth.User, false)
	}
	if t.Auth.Kind != "" {
		add(t.Auth.Value, false)
	}
	add(t.Body, t.BodyKind == BodyJSON)
	return out
}

// pieces разбирает шаблон. js - следить, внутри ли строки JSON стоит ссылка.
func pieces(s string, js bool) ([]piece, error) {
	var out []piece
	start, quoted := 0, false
	text := func(to int) {
		if to > start {
			out = append(out, piece{text: s[start:to], quoted: quoted, from: start, to: to})
		}
	}
	for i := 0; i < len(s); {
		switch {
		case strings.HasPrefix(s[i:], `\{{`):
			text(i)
			out = append(out, piece{text: "{{", quoted: quoted, from: i, to: i + 3})
			i += 3
			start = i
		case strings.HasPrefix(s[i:], "{{"):
			end := strings.Index(s[i:], "}}")
			name := ""
			if end > 0 {
				name = strings.TrimSpace(s[i+2 : i+end])
			}
			if CheckVarName(name) != nil {
				return out, errBraces
			}
			text(i)
			out = append(out, piece{name: name, quoted: quoted, from: i, to: i + end + 2})
			i += end + 2
			start = i
		case js && quoted && s[i] == '\\':
			i += 2
		case js && s[i] == '"':
			i++
			text(i)
			start = i
			quoted = !quoted
		default:
			i++
		}
	}
	if start < len(s) {
		text(len(s))
	}
	return out, nil
}

func newVars(list []Var) (*vars, error) {
	v := &vars{list: map[string]Var{}, spent: map[string]int{}}
	for _, one := range list {
		if err := CheckVarName(one.Name); err != nil {
			return nil, fault("vars", "%v", err)
		}
		if _, twice := v.list[one.Name]; twice {
			return nil, fault("vars", "переменная %s задана дважды", one.Name)
		}
		v.list[one.Name] = one
	}
	return v, nil
}

// value: значение переменной; чего нет, запоминается, чтобы назвать все сразу.
func (v *vars) value(name string) (Var, bool) {
	one, ok := v.list[name]
	if !ok && !slices.Contains(v.missing, name) {
		v.missing = append(v.missing, name)
	}
	return one, ok
}

func (v *vars) lack() error {
	if len(v.missing) == 0 {
		return nil
	}
	f := fault("vars", "нет значения: %s", strings.Join(v.missing, ", "))
	f.Missing = v.missing
	return f
}

// spend отказывает до того, как подстановка разрастется. Счет общий на все строки раздела и с запасом: точный предел проверит сборка.
func (v *vars) spend(part string, n int) error {
	in, top, text := "body", MaxFile, "тело после подстановки больше 16 МБ"
	switch part {
	case "url", "query":
		in, top, text = "url", 4*MaxURL, "адрес после подстановки длиннее 8 КБ"
	case "headers", "auth":
		in, top, text = "headers", 4*MaxHeaders, "заголовки больше 64 КБ"
	}
	if v.spent[in] += n; v.spent[in] > top {
		return fault(part, "%s", text)
	}
	return nil
}

// private - plain для секретного места. Обычная переменная там не годится: она пережила бы смену цели и ушла чужому серверу.
func (v *vars) private(part, s string) (string, error) {
	list, _ := pieces(s, false)
	for _, p := range list {
		if one, ok := v.list[p.name]; ok && !one.Secret {
			return "", fault(part, "переменная %s обычная, а место секретное: пометь ее секретной или дай значение на один запуск", p.name)
		}
	}
	out, _, err := v.plain(part, s)
	return out, err
}

// plain подставляет как есть; secret - среди подставленного был секрет.
func (v *vars) plain(part, s string) (out string, secret bool, err error) {
	list, err := pieces(s, false)
	if err != nil {
		return "", false, fault(part, "%v", err)
	}
	var b strings.Builder
	for _, p := range list {
		text := p.text
		if p.name != "" {
			one, _ := v.value(p.name)
			text, secret = one.Value, secret || one.Secret
		}
		if err := v.spend(part, len(text)); err != nil {
			return "", false, err
		}
		b.WriteString(text)
	}
	return b.String(), secret, nil
}

// json подставляет в тело JSON: внутри строки - с экранированием, вне ее значение само должно быть JSON.
func (v *vars) json(s string) (string, error) {
	list, err := pieces(s, true)
	if err != nil {
		return "", fault("body", "%v", err)
	}
	var b strings.Builder
	for _, p := range list {
		one, ok := Var{}, false
		if p.name != "" {
			one, ok = v.value(p.name)
		}
		text := one.Value
		switch {
		case p.name == "":
			text = p.text
		case p.quoted:
			text = quoteInside(one.Value)
		}
		if err := v.spend("body", len(text)); err != nil {
			return "", err
		}
		switch {
		case p.name == "", ok && p.quoted:
			b.WriteString(text)
		case !ok:
		case !json.Valid([]byte(one.Value)):
			return "", fault("body", "переменная %s стоит вне кавычек, а ее значение не JSON: для текста поставь кавычки вокруг {{%s}}", p.name, p.name)
		default:
			b.WriteString(text)
		}
	}
	return b.String(), nil
}

// quoteInside: значение для места внутри строки JSON, без самих кавычек.
func quoteInside(s string) string {
	var b strings.Builder
	e := json.NewEncoder(&b)
	e.SetEscapeHTML(false)
	_ = e.Encode(s)
	return strings.TrimSuffix(strings.TrimPrefix(strings.TrimSuffix(b.String(), "\n"), `"`), `"`)
}
