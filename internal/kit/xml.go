package kit

import (
	"context"
	"encoding/xml"
	"errors"
	"io"
	"io/fs"
	"strings"

	"github.com/cB-Sigma/xsd"
)

// node: часть XML с исходной записью. open пуст у текста, комментариев и инструкций.
type node struct {
	from, to int
	open     string
	close    string
	kids     []*node
	text     bool
}

// checkXML: правильно ли собран документ. Внешнее не читается, сущности из DTD не раскрываются.
func checkXML(s string) error {
	if strings.TrimSpace(s) == "" {
		return errors.New("пусто: нужен XML")
	}
	d := xml.NewDecoder(strings.NewReader(s))
	d.CharsetReader = func(_ string, r io.Reader) (io.Reader, error) { return r, nil } // текст из поля уже в UTF-8
	deep, roots := 0, 0
	for {
		t, err := d.Token()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return xmlFault(s, d, err)
		}
		switch t := t.(type) {
		case xml.StartElement:
			if deep == 0 {
				if roots++; roots > 1 {
					return at(s, int(d.InputOffset())-1, "второй корневой элемент: в XML он один")
				}
			}
			if deep++; deep > maxDepth {
				return at(s, int(d.InputOffset()), "вложенность больше 128 уровней")
			}
		case xml.EndElement:
			deep--
		case xml.CharData:
			if deep == 0 && strings.TrimSpace(strings.TrimPrefix(string(t), "\ufeff")) != "" {
				return at(s, int(d.InputOffset())-len(t), "текст снаружи корневого элемента")
			}
		}
	}
	if roots == 0 {
		return errors.New("в документе нет ни одного элемента")
	}
	return nil
}

func xmlFault(s string, d *xml.Decoder, err error) error {
	text := "XML не разобрать"
	for sign, say := range map[string]string{
		"unexpected EOF": "XML обрывается: не хватает закрывающего тега", "closed by": "закрывающий тег не от этого элемента",
		"unexpected end element": "закрывающий тег без открывающего", "invalid character entity": "неизвестная сущность: в XML есть только &amp; &lt; &gt; &quot; &apos; и числовые",
		"unquoted or missing attribute": "значение атрибута должно быть в кавычках", "attribute name without =": "у атрибута нет значения",
		"illegal character code": "недопустимый управляющий символ", "unescaped < inside quoted": "знак < в атрибуте пишется как &lt;", "expected element name after <": "после < нет имени элемента",
	} {
		if strings.Contains(err.Error(), sign) {
			text = say
		}
	}
	return at(s, int(d.InputOffset()), text)
}

// parseNodes читает уже проверенный документ, запоминая границы частей.
func parseNodes(s string) []*node {
	top := &node{}
	stack := []*node{top}
	add := func(n *node) { p := stack[len(stack)-1]; p.kids = append(p.kids, n) }
	for i := 0; i < len(s); {
		if s[i] != '<' {
			end := strings.IndexByte(s[i:], '<')
			if end < 0 {
				end = len(s) - i
			}
			add(&node{from: i, to: i + end, text: true})
			i += end
			continue
		}
		until := func(mark string) int {
			if n := strings.Index(s[i:], mark); n >= 0 {
				return i + n + len(mark)
			}
			return len(s)
		}
		switch rest := s[i:]; {
		case strings.HasPrefix(rest, "<!--"):
			n := until("-->")
			add(&node{from: i, to: n})
			i = n
		case strings.HasPrefix(rest, "<![CDATA["):
			n := until("]]>")
			add(&node{from: i, to: n, text: true})
			i = n
		case strings.HasPrefix(rest, "<?"):
			n := until("?>")
			add(&node{from: i, to: n})
			i = n
		case strings.HasPrefix(rest, "<!"):
			n := tagEnd(s, i, true)
			add(&node{from: i, to: n})
			i = n
		case strings.HasPrefix(rest, "</"):
			n := tagEnd(s, i, false)
			e := stack[len(stack)-1]
			e.close, e.to = s[i:n], n
			stack = stack[:len(stack)-1]
			i = n
		default:
			n := tagEnd(s, i, false)
			e := &node{from: i, to: n, open: s[i:n]}
			add(e)
			if !strings.HasSuffix(e.open, "/>") {
				stack = append(stack, e)
			}
			i = n
		}
	}
	return top.kids
}

// tagEnd: конец тега; > в кавычках и внутри [ ] у DOCTYPE не считается.
func tagEnd(s string, i int, nested bool) int {
	var quoted byte
	deep := 0
	for ; i < len(s); i++ {
		switch c := s[i]; {
		case quoted != 0:
			if c == quoted {
				quoted = 0
			}
		case c == '"' || c == '\'':
			quoted = c
		case nested && c == '[':
			deep++
		case nested && c == ']':
			deep--
		case c == '>' && deep == 0:
			return i + 1
		}
	}
	return len(s)
}

func formatXML(_ context.Context, q Request) (Result, error) {
	if err := checkXML(q.Text); err != nil {
		return Result{}, err
	}
	indent := indentOf(q)
	var b strings.Builder
	line := func(level int) {
		if indent != "" && b.Len() > 0 {
			b.WriteByte('\n')
			b.WriteString(strings.Repeat(indent, level))
		}
	}
	var put func(n *node, level int)
	put = func(n *node, level int) {
		if b.Len() > maxOut {
			return
		}
		if n.text && strings.TrimSpace(strings.TrimPrefix(q.Text[n.from:n.to], "\ufeff")) == "" {
			return
		}
		line(level)
		if n.open == "" || n.close == "" || !roomy(q.Text, n) {
			b.WriteString(q.Text[n.from:n.to])
			return
		}
		b.WriteString(n.open)
		for _, k := range n.kids {
			put(k, level+1)
		}
		line(level)
		b.WriteString(n.close)
	}
	for _, n := range parseNodes(q.Text) {
		put(n, 0)
		if b.Len() > maxOut {
			return Result{}, errLarge
		}
	}
	r := Result{Text: b.String(), File: &File{Name: "data.xml"}}
	if strings.Contains(q.Text, "<!DOCTYPE") {
		r.Notes = append(r.Notes, note("info", "Описание DOCTYPE оставлено как есть, внешние файлы не читаются"))
	}
	return r, nil
}

// roomy: внутри только элементы, поэтому переносы ничего не меняют. Смешанный текст остается как был.
func roomy(s string, n *node) bool {
	some := false
	for _, k := range n.kids {
		if k.text && (strings.HasPrefix(s[k.from:], "<![") || strings.TrimSpace(s[k.from:k.to]) != "") {
			return false
		}
		some = some || !k.text
	}
	return some && !strings.Contains(n.open, "xml:space")
}

// oneFile отдает только введенную схему: больше ничего прочитать нельзя.
type oneFile string

func (oneFile) Open(name string) (fs.File, error) {
	return nil, &fs.PathError{Op: "open", Path: name, Err: fs.ErrNotExist}
}

func (f oneFile) ReadFile(name string) ([]byte, error) {
	if name != "schema.xsd" {
		return nil, &fs.PathError{Op: "read", Path: name, Err: fs.ErrNotExist}
	}
	return []byte(f), nil
}

func checkSchema(_ context.Context, q Request) (Result, error) {
	if strings.TrimSpace(q.More) == "" {
		return Result{}, errors.New("нужна схема XSD")
	}
	other := func(err error) error {
		if f, ok := errors.AsType[*Fault](err); ok {
			f.More, f.Text = true, "в схеме: "+f.Text
		}
		return err
	}
	if err := checkXML(q.More); err != nil {
		return Result{}, other(err)
	}
	if err := checkXML(q.Text); err != nil {
		return Result{}, err
	}
	schema, err := xsd.LoadWith(oneFile(q.More), xsd.LoadOptions{MaxFetches: -1}, "schema.xsd")
	if err != nil {
		return Result{}, &Fault{Bare: "схему не применить: она составлена с ошибкой", Text: "схему не применить: " + inRussian(strings.TrimPrefix(err.Error(), "schema.xsd: ")), Offset: -1, More: true}
	}
	var r Result
	if strings.Contains(q.More, "schemaLocation") {
		r.Notes = append(r.Notes, note("warn", "Схема ссылается на другие файлы. Они не загружаются, проверка только по введенной"))
	}
	err = schema.ValidateLimits([]byte(q.Text), xsd.Limits{MaxDepth: maxDepth, MaxElements: maxNodes})
	issues, ok := errors.AsType[*xsd.Errors](err)
	switch {
	case err == nil:
		r.Notes = append(r.Notes, note("ok", "Документ соответствует схеме"))
		return r, nil
	case !ok:
		return Result{}, &Fault{Text: err.Error(), Bare: "проверка по схеме не удалась", Offset: -1}
	}
	r.Notes = append(r.Notes, note("bad", "Документ не соответствует схеме: %s", plural(len(*issues), "ошибка", "ошибки", "ошибок")))
	t := &Table{Head: []string{"Строка", "Где", "Что не так"}, All: len(*issues)}
	brief := q.Whole && !q.on("details")
	if brief {
		t.Head = []string{"Строка", "Что не так"}
	}
	top := maxTable
	if q.Whole {
		top = maxWhole
	}
	for _, i := range (*issues)[:min(len(*issues), top)] {
		if brief {
			t.Rows = append(t.Rows, []string{itoa(i.Line), issueKind(i.Kind)})
			continue
		}
		text := inRussian(i.Msg)
		if i.Kind == xsd.IssueValue && i.Value != "" {
			text = "значение \"" + i.Value + "\": " + inRussian(i.Why)
		}
		t.Rows = append(t.Rows, []string{itoa(i.Line), i.Path, text})
	}
	r.Table = t
	for _, row := range t.Rows {
		r.Text += strings.Join(row, "\t") + "\n"
	}
	return r, nil
}

// issueKind: вид ошибки без имен и значений из документа.
func issueKind(k xsd.IssueKind) string {
	switch k {
	case xsd.IssueRoot:
		return "корневого элемента нет в схеме"
	case xsd.IssueContent:
		return "состав вложенных элементов не по схеме"
	case xsd.IssueCharacters:
		return "текст там, где его быть не должно"
	case xsd.IssueAttribute:
		return "атрибут лишний, пропущен или не тот"
	case xsd.IssueValue:
		return "значение не подходит своему виду"
	case xsd.IssueIdentity:
		return "значение должно быть единственным или ссылаться на другое"
	case xsd.IssueID:
		return "ID повторяется или ссылка ведет в никуда"
	case xsd.IssueLimit:
		return "документ слишком велик для проверки"
	}
	return "не по схеме"
}
