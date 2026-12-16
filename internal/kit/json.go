package kit

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"slices"
	"strings"
)

const oddSign = "неожиданный символ"

var errLarge = errors.New("результат больше 32 МБ: уменьши отступ или данные")

// value: узел JSON с исходной записью: числа и строки не переписываются, порядок ключей сохраняется.
type value struct {
	kind byte // { [ " 0 t f n
	raw  string
	at   int
	keys []*value // у объекта: строки-ключи
	kids []*value
}

type scanner struct {
	s     string
	i     int
	twins []string // повторы ключей
}

func parseJSON(s string) (*value, *scanner, error) {
	if strings.TrimSpace(s) == "" {
		return nil, nil, at(s, 0, "пусто: нужен JSON")
	}
	if err := depth(s); err != nil {
		return nil, nil, err
	}
	var any json.RawMessage
	if err := json.Unmarshal([]byte(s), &any); err != nil {
		if se, ok := errors.AsType[*json.SyntaxError](err); ok {
			f := at(s, int(se.Offset)-1, jsonError(s, se))
			if strings.HasPrefix(f.Text, oddSign) {
				f.Bare = oddSign
			}
			return nil, nil, f
		}
		return nil, nil, err
	}
	p := &scanner{s: s}
	return p.value(), p, nil
}

// depth: слишком вложенное отсекается до разбора.
func depth(s string) error {
	deep, quoted := 0, false
	for i := 0; i < len(s); i++ {
		switch c := s[i]; {
		case quoted && c == '\\':
			i++
		case c == '"':
			quoted = !quoted
		case quoted:
		case c == '{' || c == '[':
			if deep++; deep > maxDepth {
				return at(s, i, "вложенность больше 128 уровней")
			}
		case c == '}' || c == ']':
			deep--
		}
	}
	return nil
}

func jsonError(s string, e *json.SyntaxError) string {
	n := int(e.Offset) - 1
	switch {
	case strings.Contains(e.Error(), "unexpected end"):
		return "JSON обрывается: не хватает закрывающей скобки или кавычки"
	case n < 0 || n >= len(s):
		return "JSON не разобрать"
	}
	c := s[n]
	switch {
	case strings.Contains(e.Error(), "after top-level value"):
		return "после конца JSON идет лишнее"
	case c == '}' || c == ']':
		return "лишняя запятая или нет значения перед скобкой"
	case c == '\'':
		return "строки в JSON пишутся в двойных кавычках"
	case c == '/' || c == '#':
		return "комментариев в JSON не бывает"
	case c == '\n' || c == '\t' || c == '\r':
		return "перенос или табуляция внутри строки: нужно \\n или \\t"
	case strings.Contains(e.Error(), "after object key:value"), strings.Contains(e.Error(), "after array element"):
		return "здесь не хватает запятой или скобки"
	case strings.Contains(e.Error(), "after object key"):
		return "после ключа нужно двоеточие"
	case strings.Contains(e.Error(), "beginning of object key"):
		return "ключ должен быть строкой в двойных кавычках"
	}
	r := []rune(s[n:min(len(s), n+4)])
	return oddSign + " " + string(r[0])
}

func (p *scanner) space() {
	for p.i < len(p.s) && strings.IndexByte(" \t\r\n", p.s[p.i]) >= 0 {
		p.i++
	}
}

// value читает уже проверенный JSON.
func (p *scanner) value() *value {
	p.space()
	v := &value{at: p.i, kind: p.s[p.i]}
	switch v.kind {
	case '{', '[':
		end := v.kind + 2
		p.i++
		seen := map[string]bool{}
		for p.space(); p.s[p.i] != end; p.space() {
			if p.s[p.i] == ',' {
				p.i++
				continue
			}
			if v.kind == '{' {
				k := p.value()
				if name := k.str(); seen[name] {
					p.twins = append(p.twins, name)
				} else {
					seen[name] = true
				}
				v.keys = append(v.keys, k)
				p.space()
				p.i++
			}
			v.kids = append(v.kids, p.value())
		}
		p.i++
	case '"':
		for p.i++; p.s[p.i] != '"'; p.i++ {
			if p.s[p.i] == '\\' {
				p.i++
			}
		}
		p.i++
	default:
		for p.i < len(p.s) && strings.IndexByte(" \t\r\n,]}", p.s[p.i]) < 0 {
			p.i++
		}
		if v.kind == '-' || v.kind >= '0' && v.kind <= '9' {
			v.kind = '0'
		}
	}
	v.raw = p.s[v.at:p.i]
	return v
}

// str: значение строки; половина суррогатной пары становится U+FFFD.
func (v *value) str() string {
	var s string
	_ = json.Unmarshal([]byte(v.raw), &s)
	return s
}

func (v *value) sort() {
	if v.kind == '{' {
		order := make([]int, len(v.keys))
		names := make([]string, len(v.keys))
		for i, k := range v.keys {
			order[i], names[i] = i, k.str()
		}
		slices.SortStableFunc(order, func(a, b int) int { return strings.Compare(names[a], names[b]) })
		keys, kids := make([]*value, len(order)), make([]*value, len(order))
		for i, o := range order {
			keys[i], kids[i] = v.keys[o], v.kids[o]
		}
		v.keys, v.kids = keys, kids
	}
	for _, k := range v.kids {
		k.sort()
	}
}

// write: indent "" - в одну строку.
func (v *value) write(b *bytes.Buffer, indent string, level int) {
	line := func(n int) {
		if indent != "" {
			b.WriteByte('\n')
			b.WriteString(strings.Repeat(indent, n))
		}
	}
	if v.kind != '{' && v.kind != '[' {
		b.WriteString(v.raw)
		return
	}
	b.WriteByte(v.kind)
	for i, k := range v.kids {
		if i > 0 {
			b.WriteByte(',')
		}
		line(level + 1)
		if v.kind == '{' {
			b.WriteString(v.keys[i].raw)
			b.WriteByte(':')
			if indent != "" {
				b.WriteByte(' ')
			}
		}
		k.write(b, indent, level+1)
	}
	if len(v.kids) > 0 {
		line(level)
	}
	b.WriteByte(v.kind + 2)
}

func (v *value) text(indent string) string {
	var b bytes.Buffer
	v.write(&b, indent, 0)
	return b.String()
}

// length: сколько займет запись. Считается заранее: отступы раздувают вложенный документ в сотни раз.
func (v *value) length(indent string, level int) int {
	if v.kind != '{' && v.kind != '[' {
		return len(v.raw)
	}
	if len(v.kids) == 0 {
		return 2
	}
	n, line := 1+len(v.kids), 0 // скобки и запятые
	if indent != "" {
		line = 1
	}
	for i, k := range v.kids {
		n += line*(1+len(indent)*(level+1)) + k.length(indent, level+1)
		if v.kind == '{' {
			n += len(v.keys[i].raw) + 1 + line
		}
	}
	return n + line*(1+len(indent)*level)
}

func (v *value) pretty(indent string) (string, error) {
	if v.length(indent, 0) > maxOut {
		return "", errLarge
	}
	return v.text(indent), nil
}

func (v *value) count() int {
	n := 1
	for _, k := range v.kids {
		n += k.count()
	}
	return n
}

func indentOf(q Request) string {
	switch q.Opt["indent"] {
	case "4":
		return "    "
	case "tab":
		return "\t"
	case "none":
		return ""
	}
	return "  "
}

func twins(p *scanner) []Note {
	if len(p.twins) == 0 {
		return nil
	}
	n := note("warn", "Ключ %q повторяется: большинство программ возьмут последнее значение", p.twins[0])
	n.Bare = "Ключ повторяется: большинство программ возьмут последнее значение"
	return []Note{n}
}

func formatJSON(_ context.Context, q Request) (Result, error) {
	v, p, err := parseJSON(q.Text)
	if err != nil {
		return Result{}, err
	}
	if q.on("sort") {
		v.sort()
	}
	out, err := v.pretty(indentOf(q))
	if err != nil {
		return Result{}, err
	}
	what := map[byte]string{'{': "объект", '[': "массив"}[v.kind]
	if what == "" {
		what = "значение"
	}
	return Result{Text: out, Notes: twins(p), Facts: []Fact{{Key: "Внутри", Value: what + ", " + plural(v.count(), "узел", "узла", "узлов")}}, File: &File{Name: "data.json"}}, nil
}

// CheckJSON: место и причина ошибки, если это не JSON.
func CheckJSON(s string) error {
	_, _, err := parseJSON(s)
	return err
}

// PrettyJSON: тот же JSON с отступами; числа, порядок и повторы ключей остаются.
func PrettyJSON(s string) (string, error) {
	if len(s) > MaxText {
		return "", errors.New("JSON больше 2 МБ")
	}
	v, _, err := parseJSON(s)
	if err != nil {
		return "", err
	}
	return v.pretty("  ")
}
