// Package tomlist: правка одного списка строк верхнего уровня в TOML. Меняются только его байты: комментарии, порядок
// и остальные ключи остаются как есть. Что получилось, сверяет настоящий разборщик, а не этот пакет.
package tomlist

import (
	"bytes"
	"errors"
	"strings"
)

// errShape: такую запись чужими руками не правят.
var errShape = errors.New("записан так, что tim не берется его править")

// span: кусок файла [from, to).
type span struct{ from, to int }

// scanner идет по тексту, который уже принял настоящий разборщик, поэтому ошибок записи не ищет.
type scanner struct {
	src      []byte
	at       int
	comments []span
}

// found: где лежит список. root - куда вставить ключ, если его нет.
type found struct {
	list     *span // от [ до ] включительно
	items    []span
	comments []span
	root     int
}

func scan(src []byte, key string) (found, error) {
	s := &scanner{src: src}
	var f found
	for s.blank(true); s.at < len(src) && src[s.at] != '['; s.blank(true) {
		name := s.key()
		if !s.eat('=') {
			return f, errShape
		}
		s.blank(false)
		from := s.at
		if name == key {
			if f.list != nil || s.peek() != '[' {
				return f, errShape
			}
			items, err := s.array()
			if err != nil {
				return f, err
			}
			f.items, f.list = items, &span{from, s.at}
		} else if err := s.value(); err != nil {
			return f, err
		}
		s.blank(false)
		s.comment()
		s.eol()
		f.root = s.at
	}
	// Дальше таблицы: нужны только комментарии, чтобы проверить, что ни один не пропал.
	for s.at < len(src) {
		switch s.peek() {
		case '"', '\'':
			if err := s.text(); err != nil {
				return f, err
			}
		case '#':
			s.comment()
		default:
			s.at++
		}
	}
	f.comments = s.comments
	return f, nil
}

func (s *scanner) peek() byte {
	if s.at < len(s.src) {
		return s.src[s.at]
	}
	return 0
}

func (s *scanner) eat(c byte) bool {
	if s.peek() != c {
		return false
	}
	s.at++
	return true
}

// blank пропускает пробелы, а с lines - и пустые строки с комментариями.
func (s *scanner) blank(lines bool) {
	for s.at < len(s.src) {
		switch c := s.src[s.at]; {
		case c == ' ' || c == '\t':
			s.at++
		case lines && (c == '\n' || c == '\r'):
			s.at++
		case lines && c == '#':
			s.comment()
		default:
			return
		}
	}
}

func (s *scanner) comment() {
	if s.peek() != '#' {
		return
	}
	from := s.at
	for s.at < len(s.src) && s.src[s.at] != '\n' && s.src[s.at] != '\r' {
		s.at++
	}
	s.comments = append(s.comments, span{from, s.at})
}

func (s *scanner) eol() {
	s.eat('\r')
	s.eat('\n')
}

// key: имя до знака равенства. Составное с точкой останется с точкой и ни с чем не совпадет.
func (s *scanner) key() string {
	from := s.at
	for s.at < len(s.src) && s.src[s.at] != '=' && s.src[s.at] != '\n' {
		if c := s.src[s.at]; c == '"' || c == '\'' {
			if s.text() != nil {
				break
			}
			continue
		}
		s.at++
	}
	name := strings.TrimSpace(string(s.src[from:s.at]))
	if n := len(name); n > 1 && (name[0] == '"' || name[0] == '\'') && name[n-1] == name[0] && !strings.ContainsAny(name[1:n-1], "\"'\\") {
		return name[1 : n-1]
	}
	return name
}

func (s *scanner) value() error {
	switch s.peek() {
	case '"', '\'':
		return s.text()
	case '[':
		_, err := s.array()
		return err
	case '{':
		s.at++
		for depth := 1; depth > 0; {
			switch s.peek() {
			case 0:
				return errShape
			case '"', '\'':
				if err := s.text(); err != nil {
					return err
				}
				continue
			case '#':
				s.comment()
				continue
			case '{':
				depth++
			case '}':
				depth--
			}
			s.at++
		}
		return nil
	}
	from := s.at
	for s.at < len(s.src) && !bytes.ContainsRune([]byte(",]}#\r\n"), rune(s.src[s.at])) {
		s.at++
	}
	if s.at == from {
		return errShape
	}
	for s.at > from && (s.src[s.at-1] == ' ' || s.src[s.at-1] == '\t') {
		s.at--
	}
	return nil
}

func (s *scanner) array() ([]span, error) {
	var out []span
	s.at++
	for {
		s.blank(true)
		if s.eat(']') {
			return out, nil
		}
		from := s.at
		if err := s.value(); err != nil {
			return nil, err
		}
		out = append(out, span{from, s.at})
		s.blank(true)
		if !s.eat(',') && s.peek() != ']' {
			return nil, errShape
		}
	}
}

// text: строка в любых из четырех видов кавычек.
func (s *scanner) text() error {
	q := s.src[s.at]
	long := bytes.HasPrefix(s.src[s.at:], []byte{q, q, q})
	if long {
		s.at += 3
	} else {
		s.at++
	}
	for s.at < len(s.src) {
		switch c := s.src[s.at]; {
		case c == '\\' && q == '"':
			s.at += 2
		case c != q:
			s.at++
		case !long:
			s.at++
			return nil
		case bytes.HasPrefix(s.src[s.at:], []byte{q, q, q}):
			s.at += 3
			// Перед закрывающими тремя кавычками могут стоять еще две своих.
			for range 2 {
				s.eat(q)
			}
			return nil
		default:
			s.at++
		}
	}
	return errShape
}
