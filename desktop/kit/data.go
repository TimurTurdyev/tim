package kit

import (
	"bytes"
	"context"
	"encoding/csv"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/theory/jsonpath"
	"github.com/theory/jsonpath/spec"
	"go.yaml.in/yaml/v3"
)

const (
	maxNodes   = 2_000_000 // ссылки YAML раскрываются, поэтому маленький документ бывает огромным
	maxTable   = 500       // строк таблицы на экране
	maxPathDoc = 1 << 20
)

var (
	jsonNumber = regexp.MustCompile(`^-?(0|[1-9]\d*)(\.\d+)?([eE][+-]?\d+)?$`)
	oldBool    = regexp.MustCompile(`^(?i:y|n|yes|no|on|off)$`)
)

func tableJSON(_ context.Context, q Request) (Result, error) {
	v, p, err := parseJSON(q.Text)
	if err != nil {
		return Result{}, err
	}
	if v.kind != '[' {
		return Result{}, at(q.Text, v.at, "нужен массив: таблица строится по его элементам")
	}
	var head []string
	where := map[string]int{}
	column := func(name string) int {
		i, ok := where[name]
		if !ok {
			i = len(head)
			where[name], head = i, append(head, name)
		}
		return i
	}
	type cell struct {
		col  int
		text string
	}
	var rows [][]cell
	var nulls, formulas bool
	text := func(v *value) string {
		switch v.kind {
		case 'n':
			nulls = true
			return ""
		case '"':
			s := v.str()
			formulas = formulas || s != "" && strings.ContainsRune("=+-@", rune(s[0]))
			return s
		}
		return v.text("")
	}
	total := 0
	for _, item := range v.kids {
		var row []cell
		switch item.kind {
		case '{':
			for i, k := range item.keys {
				row = append(row, cell{column(k.str()), text(item.kids[i])})
			}
		case '[':
			for i, k := range item.kids {
				row = append(row, cell{column("колонка " + strconv.Itoa(i+1)), text(k)})
			}
		default:
			row = append(row, cell{column("значение"), text(item)})
		}
		if total += len(head); total > 2_000_000 {
			return Result{}, errors.New("в таблице больше 2 миллионов ячеек")
		}
		rows = append(rows, row)
	}
	var b bytes.Buffer
	w := csv.NewWriter(&b)
	switch q.Opt["sep"] {
	case ";":
		w.Comma = ';'
	case "tab":
		w.Comma = '\t'
	}
	if len(head) > 0 {
		_ = w.Write(head)
	}
	full := make([][]string, len(rows))
	for i, row := range rows {
		full[i] = make([]string, len(head))
		for _, c := range row {
			full[i][c.col] = c.text
		}
		_ = w.Write(full[i])
	}
	w.Flush()
	r := Result{Text: b.String(), Notes: twins(p), File: &File{Name: "table.csv"}}
	if q.Opt["show"] != "csv" {
		r.Table = &Table{Head: head, Rows: full[:min(len(full), maxTable)], All: len(full)}
	}
	if nulls {
		r.Notes = append(r.Notes, note("info", "null записан пустой ячейкой"))
	}
	if formulas {
		r.Notes = append(r.Notes, note("warn", "Есть ячейки, которые начинаются с =, +, - или @: Excel может принять их за формулы"))
	}
	return r, nil
}

func jsonYAML(_ context.Context, q Request) (Result, error) {
	if q.Opt["mode"] == "json" {
		return fromYAML(q)
	}
	v, p, err := parseJSON(q.Text)
	if err != nil {
		return Result{}, err
	}
	n, err := yamlNode(q.Text, v)
	if err != nil {
		return Result{}, err
	}
	b := &capped{}
	e := yaml.NewEncoder(b)
	e.SetIndent(2)
	if err := errors.Join(e.Encode(n), e.Close()); err != nil {
		if b.full {
			return Result{}, errLarge
		}
		return Result{}, errors.New("YAML не собрался")
	}
	return Result{Text: b.String(), Notes: twins(p), File: &File{Name: "data.yaml"}}, nil
}

// capped: буфер, который не растет больше предела.
type capped struct {
	bytes.Buffer
	full bool
}

func (c *capped) Write(p []byte) (int, error) {
	if c.Len()+len(p) > maxOut {
		c.full = true
		return 0, errLarge
	}
	return c.Buffer.Write(p)
}

func yamlNode(src string, v *value) (*yaml.Node, error) {
	scalar := func(tag, text string) *yaml.Node { return &yaml.Node{Kind: yaml.ScalarNode, Tag: tag, Value: text} }
	switch v.kind {
	case '{', '[':
		n := &yaml.Node{Kind: yaml.MappingNode, Tag: "!!map"}
		if v.kind == '[' {
			n.Kind, n.Tag = yaml.SequenceNode, "!!seq"
		}
		if len(v.kids) == 0 {
			n.Style = yaml.FlowStyle
		}
		seen := map[string]bool{}
		for i, k := range v.kids {
			if v.kind == '{' {
				key, err := yamlNode(src, v.keys[i])
				if err != nil {
					return nil, err
				}
				if seen[key.Value] {
					return nil, at(src, v.keys[i].at, "ключ повторяется: в YAML так нельзя")
				}
				seen[key.Value] = true
				n.Content = append(n.Content, key)
			}
			kid, err := yamlNode(src, k)
			if err != nil {
				return nil, err
			}
			n.Content = append(n.Content, kid)
		}
		return n, nil
	case '"':
		s := v.str()
		if strings.ContainsRune(s, '\uFFFD') && !strings.ContainsRune(v.raw, '\uFFFD') && !strings.Contains(strings.ToLower(v.raw), `\ufffd`) {
			return nil, at(src, v.at, "в строке половина символа \\uD800-\\uDFFF: в YAML ее не записать")
		}
		n := scalar("!!str", s)
		if oldBool.MatchString(s) || s == "<<" || s == "" {
			n.Style = yaml.DoubleQuotedStyle
		} else if strings.Contains(s, "\n") {
			n.Style = yaml.DoubleQuotedStyle
			if !strings.ContainsAny(s, "\r\t\u0085\u2028\u2029") && s[0] != ' ' && s[0] != '\n' {
				n.Style = yaml.LiteralStyle
			}
		}
		return n, nil
	case '0':
		if strings.ContainsAny(v.raw, ".eE") {
			return scalar("!!float", v.raw), nil
		}
		return scalar("!!int", v.raw), nil
	case 'n':
		return scalar("!!null", "null"), nil
	}
	return scalar("!!bool", v.raw), nil
}

// yamlReader переводит узлы YAML в JSON, раскрывая ссылки и слияния.
type yamlReader struct {
	src   string
	nodes int
	size  int
	notes map[string]bool
}

func fromYAML(q Request) (Result, error) {
	if strings.TrimSpace(q.Text) == "" {
		return Result{}, errors.New("пусто: нужен YAML")
	}
	d := yaml.NewDecoder(strings.NewReader(q.Text))
	r := &yamlReader{src: q.Text, notes: map[string]bool{}}
	var docs []string
	for {
		var n yaml.Node
		err := d.Decode(&n)
		if err != nil {
			if err.Error() == "EOF" {
				break
			}
			return Result{}, yamlFault(q.Text, err)
		}
		if strings.Contains(n.HeadComment+n.FootComment+n.LineComment, "#") || strings.Contains(q.Text, " #") || strings.HasPrefix(q.Text, "#") {
			r.notes["Комментарии в JSON не переносятся"] = true
		}
		s, err := r.json(&n, 0)
		if err != nil {
			return Result{}, err
		}
		docs = append(docs, s)
	}
	if len(docs) == 0 {
		return Result{}, errors.New("в документе нет данных")
	}
	out := docs[0]
	if len(docs) > 1 {
		out = "[" + strings.Join(docs, ",") + "]"
		r.notes["Документов несколько: они собраны в массив"] = true
	}
	v, _, err := parseJSON(out)
	if err != nil {
		return Result{}, errors.New("JSON не собрался")
	}
	out, err = v.pretty(indentOf(q))
	if err != nil {
		return Result{}, err
	}
	res := Result{Text: out, File: &File{Name: "data.json"}}
	for _, k := range sorted(r.notes) {
		res.Notes = append(res.Notes, note("info", "%s", k))
	}
	return res, nil
}

func sorted(m map[string]bool) []string {
	var out []string
	for k := range m {
		out = append(out, k)
	}
	slices.Sort(out)
	return out
}

func yamlFault(src string, err error) error {
	line := 1
	if m := regexp.MustCompile(`line (\d+)`).FindStringSubmatch(err.Error()); m != nil {
		line, _ = strconv.Atoi(m[1])
	}
	text := "YAML не разобрать: проверь отступы, двоеточия и кавычки"
	for sign, say := range map[string]string{"tab": "отступ табуляцией: в YAML нужны пробелы", "mapping values are not allowed": "лишнее двоеточие или сбитый отступ",
		"unknown anchor": "ссылка * на метку, которой нет", "did not find expected key": "сбитый отступ или не хватает двоеточия"} {
		if strings.Contains(err.Error(), sign) {
			text = say
		}
	}
	return atLine(src, line, text)
}

func (r *yamlReader) json(n *yaml.Node, deep int) (string, error) {
	fail := func(text string) (string, error) { return "", atLine(r.src, max(1, n.Line), text) }
	if r.nodes++; r.nodes > maxNodes || r.size > maxOut {
		return fail("ссылки разворачиваются в слишком большой документ")
	}
	if deep > maxDepth {
		return fail("вложенность больше 128 уровней")
	}
	switch n.Kind {
	case yaml.DocumentNode:
		return r.json(n.Content[0], deep)
	case yaml.AliasNode:
		return r.json(n.Alias, deep+1)
	case yaml.SequenceNode:
		var parts []string
		for _, k := range n.Content {
			s, err := r.json(k, deep+1)
			if err != nil {
				return "", err
			}
			parts = append(parts, s)
		}
		return "[" + strings.Join(parts, ",") + "]", nil
	case yaml.MappingNode:
		keys, vals, err := r.pairs(n, deep)
		if err != nil {
			return "", err
		}
		parts := make([]string, len(keys))
		for i, k := range keys {
			s, err := r.json(vals[i], deep+1)
			if err != nil {
				return "", err
			}
			parts[i] = quote(k) + ":" + s
		}
		return "{" + strings.Join(parts, ",") + "}", nil
	}
	s, err := r.scalar(n)
	if err != nil {
		return fail(err.Error())
	}
	r.size += len(s)
	return s, nil
}

// pairs: ключи по порядку; слитое через << уступает своему.
func (r *yamlReader) pairs(n *yaml.Node, deep int) (keys []string, vals []*yaml.Node, err error) {
	if r.nodes++; deep > maxDepth || r.nodes > maxNodes {
		return nil, nil, atLine(r.src, max(1, n.Line), "ссылки разворачиваются в слишком большой документ")
	}
	where, own := map[string]int{}, map[string]bool{}
	var merged []*yaml.Node
	for i := 0; i+1 < len(n.Content); i += 2 {
		k, v := n.Content[i], n.Content[i+1]
		if k.Kind == yaml.AliasNode {
			k = k.Alias
		}
		if k.ShortTag() == "!!merge" {
			merged = append(merged, v)
			continue
		}
		if k.Kind != yaml.ScalarNode {
			return nil, nil, atLine(r.src, max(1, k.Line), "ключ - список или словарь: в JSON так нельзя")
		}
		if k.ShortTag() != "!!str" {
			r.notes["Ключи-числа и другие нестроковые ключи стали строками"] = true
		}
		if own[k.Value] {
			return nil, nil, atLine(r.src, max(1, k.Line), "ключ повторяется")
		}
		own[k.Value], where[k.Value] = true, len(keys)
		keys, vals = append(keys, k.Value), append(vals, v)
	}
	for _, m := range merged {
		r.notes["Слияния << развернуты"] = true
		list := []*yaml.Node{m}
		if m.Kind == yaml.SequenceNode {
			list = m.Content
		}
		for _, x := range list {
			if x.Kind == yaml.AliasNode {
				x = x.Alias
			}
			if x.Kind != yaml.MappingNode {
				return nil, nil, atLine(r.src, max(1, x.Line), "<< сливает только словари")
			}
			ks, vs, err := r.pairs(x, deep+1)
			if err != nil {
				return nil, nil, err
			}
			for i, k := range ks {
				if _, have := where[k]; !have {
					where[k] = len(keys)
					keys, vals = append(keys, k), append(vals, vs[i])
				}
			}
		}
	}
	return keys, vals, nil
}

func (r *yamlReader) scalar(n *yaml.Node) (string, error) {
	switch n.ShortTag() {
	case "!!null":
		return "null", nil
	case "!!bool":
		var b bool
		if err := n.Decode(&b); err != nil {
			return "", errors.New("непонятное логическое значение")
		}
		return strconv.FormatBool(b), nil
	case "!!int":
		s := strings.TrimPrefix(strings.ReplaceAll(n.Value, "_", ""), "+")
		if jsonNumber.MatchString(s) {
			return s, nil
		}
		v, err := parseNumber(s, 0)
		if err != nil {
			return "", errors.New("непонятное целое число")
		}
		return v.String(), nil
	case "!!float":
		s := strings.TrimPrefix(strings.ReplaceAll(n.Value, "_", ""), "+")
		sign := ""
		if rest, ok := strings.CutPrefix(s, "-"); ok {
			sign, s = "-", rest
		}
		if strings.HasPrefix(s, ".") && len(s) > 1 && s[1] >= '0' && s[1] <= '9' {
			s = "0" + s
		}
		s = sign + regexp.MustCompile(`\.($|[eE])`).ReplaceAllString(s, "$1")
		if !jsonNumber.MatchString(s) {
			return "", errors.New("в JSON нет бесконечности и NaN")
		}
		return s, nil
	case "!!binary":
		r.notes["Двоичные данные остались строкой Base64"] = true
	case "!!timestamp":
		r.notes["Даты стали строками"] = true
	case "!!str":
	default:
		r.notes["Свои типы YAML ("+n.ShortTag()+") стали строками"] = true
	}
	return quote(n.Value), nil
}

// quote: строка JSON без лишнего экранирования < > и &.
func quote(s string) string {
	var b bytes.Buffer
	e := json.NewEncoder(&b)
	e.SetEscapeHTML(false)
	_ = e.Encode(s)
	return strings.TrimSuffix(b.String(), "\n")
}

func (v *value) plain() any {
	switch v.kind {
	case '{':
		m := map[string]any{}
		for i, k := range v.keys {
			m[k.str()] = v.kids[i].plain()
		}
		return m
	case '[':
		list := make([]any, len(v.kids))
		for i, k := range v.kids {
			list[i] = k.plain()
		}
		return list
	case '"':
		return v.str()
	case '0':
		return json.Number(v.raw)
	case 'n':
		return nil
	}
	return v.kind == 't'
}

func (v *value) find(p spec.NormalizedPath) *value {
	for _, step := range p {
		switch s := step.(type) {
		case spec.Index:
			v = v.kids[int(s)]
		case spec.Name:
			next := (*value)(nil)
			for i, k := range v.keys {
				if k.str() == string(s) {
					next = v.kids[i] // повтор ключа: действует последнее значение
				}
			}
			v = next
		}
	}
	return v
}

func selectJSON(_ context.Context, q Request) (Result, error) {
	if len(q.Text) > maxPathDoc {
		return Result{}, errors.New("для JSONPath документ до 1 МБ")
	}
	expr := strings.TrimSpace(q.More)
	if expr == "" {
		return Result{}, errors.New("нужно выражение, например $.items[*].name")
	}
	if strings.Count(expr, "..") > 2 {
		return Result{}, errors.New("в выражении больше двух поисков вглубь (..): это слишком долго")
	}
	v, p, err := parseJSON(q.Text)
	if err != nil {
		return Result{}, err
	}
	path, err := jsonpath.Parse(expr)
	if err != nil {
		f := &Fault{Text: "выражение не разобрать: начни с $, имена через точку, фильтр - [?@.qty > 1]", Offset: -1, More: true}
		if m := regexp.MustCompile(`at position (\d+)`).FindStringSubmatch(err.Error()); m != nil {
			n, _ := strconv.Atoi(m[1])
			f = at(q.More, strings.Index(q.More, expr)+n-1, f.Text)
			f.More = true
		}
		return Result{}, f
	}
	found := path.SelectLocated(v.plain())
	hits := make([]*value, 0, len(found))
	for _, n := range found {
		if x := v.find(n.Path); x != nil {
			hits = append(hits, x)
		}
	}
	slices.SortStableFunc(hits, func(a, b *value) int { return a.at - b.at })
	hits = slices.Compact(hits)
	all := &value{kind: '[', kids: hits}
	out, err := all.pretty(indentOf(q))
	if err != nil {
		return Result{}, err
	}
	return Result{Notes: twins(p), Facts: []Fact{{Key: "Найдено", Value: fmt.Sprint(len(hits))}}, File: &File{Name: "selected.json"}, Text: out}, nil
}
