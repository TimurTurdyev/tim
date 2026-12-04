package kit

import (
	"bytes"
	"context"
	"errors"
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"
)

var (
	sqlWords = set(`select from where and or not in is null as on using join left right inner outer full cross natural lateral
		group order by having limit offset fetch union all intersect except distinct insert into values update set delete with recursive
		case when then else end asc desc nulls first last create table alter drop add column index view primary key foreign references
		unique constraint default exists between like ilike returning over partition window rows range preceding following unbounded current row
		if begin commit rollback truncate explain analyze conflict do nothing duplicate true false top for`)
	// Эти слова начинают новую строку запроса.
	sqlClauses = set(`select from where having limit offset fetch union intersect except values set returning window insert update delete with`)
	sqlJoins   = set(`left right inner full cross natural join`)
	sqlEqual   = set(`= < > <= >= <> !=`)
	sqlDollar  = regexp.MustCompile(`^\$([A-Za-z_]\w*)?\$`)
)

type lexeme struct {
	text string
	kind byte // w слово, s строка, q имя в кавычках, c комментарий, l комментарий до конца строки, n число, o знак
	gap  bool // перед ним был пробел
}

func set(words string) map[string]bool {
	m := map[string]bool{}
	for _, w := range strings.Fields(words) {
		m[w] = true
	}
	return m
}

func lexSQL(s, dialect string) ([]lexeme, error) {
	var out []lexeme
	gap := false
	for i := 0; i < len(s); {
		r, size := utf8.DecodeRuneInString(s[i:])
		if unicode.IsSpace(r) {
			gap, i = true, i+size
			continue
		}
		start, kind := i, byte('o')
		rest := s[i:]
		closed := true
		quoted := func(end byte, slash bool) {
			for i++; ; i++ {
				if i >= len(s) {
					closed = false
					return
				}
				if slash && s[i] == '\\' {
					i++
					continue
				}
				if s[i] == end {
					if i++; i < len(s) && s[i] == end {
						continue
					}
					return
				}
			}
		}
		switch {
		case strings.HasPrefix(rest, "--") && (dialect != "mysql" || len(rest) == 2 || rest[2] <= ' '), r == '#' && dialect == "mysql":
			kind = 'l'
			if n := strings.IndexByte(rest, '\n'); n >= 0 {
				i += n
			} else {
				i = len(s)
			}
		case strings.HasPrefix(rest, "/*"):
			kind = 'c'
			n := strings.Index(rest[2:], "*/")
			if n < 0 {
				return nil, at(s, start, "комментарий /* не закрыт")
			}
			i += n + 4
		case r == '\'':
			kind = 's'
			prev := byte(0)
			if start > 0 && !gap {
				prev = s[start-1] | 0x20
			}
			quoted('\'', dialect == "mysql" || prev == 'e' && len(out) > 0 && len(out[len(out)-1].text) == 1)
		case r == '"' || r == '`':
			kind = 'q'
			quoted(byte(r), dialect == "mysql" && r == '"')
		case r == '[' && dialect == "mssql":
			kind = 'q'
			quoted(']', false)
		case r == '$' && dialect != "mysql" && dialect != "mssql" && sqlDollar.MatchString(rest):
			kind = 's'
			mark := sqlDollar.FindString(rest)
			n := strings.Index(rest[len(mark):], mark)
			if n < 0 {
				f := at(s, start, "текст "+mark+" не закрыт")
				f.Bare = "текст в долларовых кавычках не закрыт"
				return nil, f
			}
			i += n + 2*len(mark)
		case unicode.IsLetter(r) || r == '_' || r == '@' || r == ':' && len(rest) > 1 && isWord(rest[1]) && (start == 0 || s[start-1] != ':'):
			kind = 'w'
			for i += size; i < len(s); i += size {
				if r, size = utf8.DecodeRuneInString(s[i:]); !unicode.IsLetter(r) && !unicode.IsDigit(r) && r != '_' && r != '$' {
					break
				}
			}
		case unicode.IsDigit(r):
			kind = 'n'
			for i += size; i < len(s) && (isWord(s[i]) || s[i] == '.'); i++ {
			}
		case strings.ContainsRune("(),;.[]{}", r):
			i += size
		default:
			for i += size; i < len(s) && strings.IndexByte("+-*/<>=~!#%^&|?:", s[i]) >= 0 && !strings.HasPrefix(s[i:], "--") && !strings.HasPrefix(s[i:], "/*"); i++ {
			}
		}
		if !closed {
			return nil, at(s, start, "кавычка не закрыта")
		}
		out = append(out, lexeme{s[start:min(i, len(s))], kind, gap})
		gap = false
	}
	return out, nil
}

func isWord(c byte) bool {
	return c == '_' || c >= '0' && c <= '9' || c|0x20 >= 'a' && c|0x20 <= 'z'
}

// frame: открытая скобка. query - внутри подзапрос, у него свои строки.
type frame struct {
	query  bool
	level  int
	outer  int // отступ строки, где скобка открыта
	clause string
}

func formatSQL(_ context.Context, q Request) (Result, error) {
	dialect := q.Opt["dialect"]
	list, err := lexSQL(q.Text, dialect)
	if err != nil {
		return Result{}, err
	}
	if len(list) == 0 {
		return Result{}, errors.New("пусто: нужен запрос")
	}
	deep := 0
	for _, t := range list {
		if t.text == "(" {
			deep++
		} else if t.text == ")" {
			deep--
		}
		if deep > maxDepth {
			return Result{}, errors.New("вложенность скобок больше 128 уровней")
		}
	}
	out := layoutSQL(list, indentOf(q), q.Opt["words"])
	if len(out) > maxOut-1024 { // на пределе раскладка обрывается, хвост отступов срезан
		return Result{}, errLarge
	}
	// Запрос не должен измениться ничем, кроме пробелов и регистра ключевых слов.
	again, err := lexSQL(out, dialect)
	if err != nil || !sameSQL(list, again) {
		return Result{}, errors.New("этот запрос не разложить, не изменив его: попробуй другой диалект")
	}
	return Result{Text: out, File: &File{Name: "query.sql"}}, nil
}

func sameSQL(a, b []lexeme) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		same := a[i].text == b[i].text || a[i].kind == 'w' && sqlWords[strings.ToLower(a[i].text)] && strings.EqualFold(a[i].text, b[i].text) ||
			a[i].kind == 'l' && strings.TrimRight(a[i].text, " \t\r") == strings.TrimRight(b[i].text, " \t\r")
		if !same || a[i].kind != b[i].kind {
			return false
		}
	}
	return true
}

func layoutSQL(list []lexeme, indent, words string) string {
	flat := indent == ""
	var b []byte
	stack := []frame{{query: true}}
	fresh, between, now := true, 0, 0
	line := func(level int) {
		if flat || fresh && len(b) == 0 {
			return
		}
		now = level
		if fresh {
			b = bytes.TrimRight(b, " \t")
		} else {
			b = append(b, '\n')
		}
		b = append(b, strings.Repeat(indent, level)...)
		fresh = true
	}
	low := func(i int) string {
		if i < 0 || i >= len(list) || list[i].kind != 'w' || i > 0 && list[i-1].text == "." {
			return ""
		}
		return strings.ToLower(list[i].text)
	}
	for i, t := range list {
		if len(b) > maxOut {
			break
		}
		w, prev := low(i), low(i-1)
		top := &stack[len(stack)-1]
		if top.query {
			switch {
			case w == "by" && (prev == "group" || prev == "order"), w == "into" && prev == "insert", w == "from" && prev == "delete", w == "all" && prev == "union":
			case w == "from" && prev == "distinct", w == "set" && low(i-2) == "on", w == "update" && (prev == "do" || prev == "key" || prev == "for" || prev == "on"), w == "delete" && prev == "on":
			case sqlClauses[w] || (w == "group" || w == "order") && low(i+1) == "by" || w == "on" && (low(i+1) == "conflict" || low(i+1) == "duplicate"):
				line(top.level)
				top.clause = w
			case sqlJoins[w] && !sqlJoins[prev] && prev != "outer" && !(i+1 < len(list) && list[i+1].text == "("):
				line(top.level)
				top.clause = "from"
			case w == "and" && between > 0:
				between--
			case (w == "and" || w == "or") && (top.clause == "where" || top.clause == "having"):
				line(top.level + 1)
			}
		}
		if w == "between" {
			between++
		}
		if t.text == ")" && len(stack) > 1 {
			if top.query {
				line(top.outer)
			}
			stack = stack[:len(stack)-1]
			top = &stack[len(stack)-1]
		}
		if !fresh && i > 0 && spaced(list[i-1], t) {
			b = append(b, ' ')
		}
		text := t.text
		if w != "" && sqlWords[w] {
			switch words {
			case "upper", "":
				text = strings.ToUpper(text)
			case "lower":
				text = w
			}
		}
		b = append(b, text...)
		fresh = false
		switch {
		case t.kind == 'l':
			if flat {
				b = append(b, '\n')
				fresh = true
			} else {
				line(top.level + 1)
			}
		case t.text == "(":
			f := frame{level: now + 1, outer: now}
			if n := low(i + 1); n == "select" || n == "with" {
				f.query = true
			}
			stack = append(stack, f)
		case t.text == "," && top.query && top.clause != "limit" && top.clause != "values" && top.clause != "insert":
			line(top.level + 1)
		case t.text == ";" && i+1 < len(list):
			stack, between = []frame{{query: true}}, 0
			if !flat {
				b = append(b, '\n')
				line(0)
			}
		}
	}
	return strings.TrimRight(string(b), " \n")
}

func spaced(a, b lexeme) bool {
	if b.kind == 'c' || b.kind == 'l' || a.kind == 'c' {
		return true
	}
	switch {
	case b.text == "," || b.text == ";" || b.text == ")" || b.text == "." || a.text == "(" || a.text == ".":
		return false
	case a.text == ",", a.text == ")" && b.kind == 'w':
		return true
	case sqlEqual[a.text] || sqlEqual[b.text]:
		return true
	}
	return b.gap
}
