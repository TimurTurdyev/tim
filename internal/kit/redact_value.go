package kit

import "strings"

// quotes: какая кавычка открыта в этом месте строки. Идет только вперед, поэтому весь текст просматривается один раз.
type quotes struct {
	s    string
	at   int
	open byte
}

// valueKind: whole - до конца строки; fold - с продолжением на строках с отступом; field - поле адреса или формы;
// json - имя в кавычках; apart - соседние куски не приклеивать; quote и depth - кавычка вокруг всего; line - место имени;
// spare - сколько байт еще можно просмотреть в поисках скобок, которые не закрыты.
type valueKind struct {
	whole, fold, field, json, apart bool
	quote                           byte
	depth, line                     int
	spare                           *int
}

// near: кавычка, внутри которой стоит имя на месте n, и сколько косых черт перед ней.
func (q *quotes) near(n int) (byte, int) {
	for ; q.at < n; q.at++ {
		switch c := q.s[q.at]; {
		case c == '\n':
			q.open = 0
		case c == '\\':
			q.at++
		case c == '\'' && q.open == 0 && q.at > 0 && letter(q.s[q.at-1]):
		case c == '"' || c == '\'' || c == '`':
			switch q.open {
			case 0:
				q.open = c
			case c:
				q.open = 0
			}
		}
	}
	if n > 0 && strings.IndexByte("\"'`", q.s[n-1]) >= 0 {
		return q.s[n-1], slashes(q.s, n-1)
	}
	return q.open, 0
}

// opens: здесь кавычка, хотя бы и за косыми чертами.
func opens(s string, i int) bool {
	for i < len(s) && s[i] == '\\' {
		i++
	}
	return i < len(s) && strings.IndexByte("\"'`", s[i]) >= 0
}

func letter(c byte) bool { return c >= 0x80 || isWord(c) }

func slashes(s string, n int) int {
	from := n
	for from > 0 && s[from-1] == '\\' {
		from--
	}
	return n - from
}

// leads: имя стоит в начале строки, как в YAML: тогда значение без кавычек - вся строка.
func leads(s string, n int) bool {
	for n > 0 && strings.IndexByte(" \t-", s[n-1]) >= 0 {
		n--
	}
	return n == 0 || s[n-1] == '\n'
}

// until: где с места i встретится один из знаков, иначе конец текста.
func until(s string, i int, chars string) int {
	if n := strings.IndexAny(s[i:], chars); n >= 0 {
		return i + n
	}
	return len(s)
}

// secretValue: где лежит значение, которое начинается с i. bare - значение было без кавычек в JSON.
func secretValue(s string, i int, k valueKind) (from, to int, bare bool) {
	space := " \t"
	if k.json {
		space = " \t\r\n"
	}
	for i < len(s) && strings.IndexByte(space, s[i]) >= 0 {
		i++
	}
	open := i
	for open < len(s) && s[open] == '\\' {
		open++
	}
	// Кавычка вокруг всего здесь закрывает строку, а не открывает значение.
	if open < len(s) && strings.IndexByte("\"'`", s[open]) >= 0 && (s[open] != k.quote || open-i != k.depth || k.json || open+1 < len(s) && strings.IndexByte(" \t\r\n,;:)]}\"'`", s[open+1]) < 0) {
		to = endQuote(s, open+1, s[open], open-i)
		if open == i && !k.json && !k.apart {
			if end := glued(s, to+1); end > to+1 {
				return i, end, false
			}
		}
		return open + 1, to, false
	}
	if i < len(s) && strings.IndexByte("|>\r\n", s[i]) >= 0 && k.whole && !k.fold {
		if to := block(s, i, k.line); to > 0 {
			from = i + strings.IndexByte(s[i:], '\n') + 1
			from += len(s[from:to]) - len(strings.TrimLeft(s[from:to], " \t"))
			return from, to, false
		}
	}
	inner := i
	if i < len(s) && (s[i] == '{' || s[i] == '[') && !k.fold && !k.field {
		end, whole := nested(s, i, k)
		if k.json {
			return i, end, true
		}
		if whole {
			inner = end
		}
	}
	if k.json && i < len(s) {
		return i, until(s, i, ",}] \t\r\n"), true
	}
	stop := " \t\r\n"
	if k.whole {
		stop = "\r\n"
	}
	if k.field {
		stop += "&#"
	}
	to = inner
	for to < len(s) && strings.IndexByte(stop, s[to]) < 0 {
		if s[to] == k.quote && k.quote != 0 && closes(slashes(s[i:], to-i), k.depth) {
			to = max(i, to-k.depth)
			return i, to, false
		}
		if strings.IndexByte("\"'`", s[to]) >= 0 && !k.whole && !k.field && to+1 < len(s) && strings.IndexByte("\r\n,;)]}", s[to+1]) < 0 {
			to = past(s, to, slashes(s[i:], to-i), k)
			continue
		}
		if s[to] == '\\' && to+1 < len(s) && (k.quote == 0 || strings.IndexByte("\"'`\\", s[to+1]) < 0) { // HEAD\ TAIL
			to++
		}
		to++
	}
	if k.fold && k.quote == 0 && leads(s, k.line) && (k.line == 0 || s[k.line-1] == '\n') {
		for {
			n := strings.IndexByte(s[to:], '\n')
			if n < 0 || to+n+1 >= len(s) || strings.IndexByte(" \t", s[to+n+1]) < 0 {
				break
			}
			to += n + 1
			to = until(s, to, "\r\n")
		}
	}
	for to > i && (s[to-1] == ' ' || s[to-1] == '\t') {
		to--
	}
	return i, to, false
}

// nested: конец объекта или списка вместе со всем, что внутри. Если скобки не закрыты, скрывается все до конца.
func nested(s string, i int, k valueKind) (end int, whole bool) {
	if *k.spare <= 0 {
		return len(s), true
	}
	open, run, level := byte(0), 0, 0
	for n := i; n < len(s); n++ {
		switch c := s[n]; {
		case c == '"' || c == '\'':
			r := slashes(s[i:], n-i)
			if c == k.quote && (r < k.depth || !k.json && closes(r, k.depth)) {
				return n, false // кончилась строка, внутри которой все это лежит
			}
			if open == 0 {
				open, run = c, r
			} else if c == open && closes(r, run) {
				open = 0
			}
		case open != 0:
		case c == '{' || c == '[':
			level++
		case c == '}' || c == ']':
			if level--; level == 0 {
				return n + 1, true
			}
		}
	}
	*k.spare -= len(s) - i
	return len(s), false
}

// past: место после куска в кавычках, который приклеен к началу без них: prefix"a b". run - косые перед кавычкой.
func past(s string, i, run int, k valueKind) int {
	q := s[i]
	for n := i + 1; n < len(s); n++ {
		c := s[n]
		if c == '\n' && (q != '"' || k.quote != 0) {
			return n
		}
		if c != q && (c != k.quote || k.quote == 0) {
			continue
		}
		r := slashes(s[i+1:], n-i-1)
		if k.quote != 0 && c == k.quote && closes(r, k.depth) {
			return n
		}
		if c == q && closes(r, run) {
			return n + 1
		}
	}
	return until(s, i, "\r\n")
}

// glued: конец значения, которое в оболочке склеено из кусков в разных кавычках.
func glued(s string, i int) int {
	for i < len(s) {
		switch c := s[i]; {
		case c == '\\' && i+1 < len(s):
			i += 2
		case c == '"' || c == '\'':
			i = min(endQuote(s, i+1, c, 0)+1, len(s))
		case letter(c) || strings.IndexByte("$%+-./:=@^~!*#?", c) >= 0:
			i++
		default:
			return i
		}
	}
	return i
}

// closes: кавычка с run косыми перед ней закрывает строку, открытую кавычкой с depth косыми.
func closes(run, depth int) bool { return run < depth || (run-depth)%(2*(depth+1)) == 0 }

func endQuote(s string, i int, q byte, depth int) int {
	line := -1
	for n := i; n < len(s); n++ {
		if s[n] == '\n' && line < 0 {
			line = n
		}
		if s[n] != q || !closes(slashes(s[i:], n-i), depth) {
			continue
		}
		if q == '\'' && n > i && n+1 < len(s) && s[n+1] == q { // '' внутри SQL и YAML
			n++
			continue
		}
		return n - min(depth, slashes(s[i:], n-i))
	}
	if line >= 0 {
		return line
	}
	return len(s)
}

// block: конец многострочного значения YAML; 0 - это не оно.
func block(s string, i, key int) int {
	n := strings.IndexByte(s[i:], '\n')
	if n < 0 || strings.Trim(s[i:i+n], "|>+-0123456789 \t\r") != "" {
		return 0
	}
	start := strings.LastIndexByte(s[:key], '\n') + 1
	indent := key - start
	to := 0
	for at := i + n + 1; at < len(s); {
		end := until(s, at, "\n")
		body := strings.TrimRight(s[at:end], "\r")
		if pad := len(body) - len(strings.TrimLeft(body, " \t")); strings.TrimSpace(body) != "" {
			if pad <= indent {
				break
			}
			to = at + len(body)
		}
		at = end + 1
	}
	return to
}
