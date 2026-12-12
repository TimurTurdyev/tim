package kit

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math/rand/v2"
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/dlclark/regexp2"
)

var (
	reUpTo  = regexp.MustCompile(`^\{,([0-9]{1,9})\}`)
	reLoose = regexp.MustCompile(`(?i)^\(\?[a-z]*x[a-z]*(-[a-z]*)?[:)]`)
)

const (
	maxMatches  = 1000
	maxWhole    = 100_000 // совпадений и ошибок, когда результат нужен целиком
	maxRegex    = 1 << 20
	maxGroups   = 20
	maxCell     = 300
	patience    = 2 * time.Second // дальше выражение зависло на возвратах
	russianFill = `текст строка слово смысл абзац страница письмо заголовок рисунок поле пример раздел мысль рассказ место вопрос ответ начало
		продолжение список важный короткий простой новый легкий длинный обычный точный помогает занимает показывает дополняет меняет держит
		выглядит читается быстро спокойно рядом обычно снова всегда здесь потом иногда между после около вместо`
	latinFill = `lorem ipsum dolor sit amet consectetur adipiscing elit sed do eiusmod tempor incididunt ut labore et dolore magna aliqua enim ad
		minim veniam quis nostrud exercitation ullamco laboris nisi aliquip ex ea commodo consequat duis aute irure in reprehenderit voluptate
		velit esse cillum fugiat nulla pariatur excepteur sint occaecat cupidatat non proident sunt culpa qui officia deserunt mollit anim id est laborum`
)

func escapeText(_ context.Context, q Request) (Result, error) {
	if q.Opt["mode"] != "off" {
		s := quote(q.Text)
		s = s[1 : len(s)-1]
		if q.on("ascii") {
			var b strings.Builder
			for _, r := range s {
				switch {
				case r < 0x80:
					b.WriteRune(r)
				case r > 0xffff:
					r -= 0x10000
					fmt.Fprintf(&b, `\u%04x\u%04x`, 0xd800+r>>10, 0xdc00+r&0x3ff)
				default:
					fmt.Fprintf(&b, `\u%04x`, r)
				}
			}
			s = b.String()
		}
		return Result{Text: s, File: &File{Name: "escaped.txt"}}, nil
	}
	s := strings.TrimSpace(q.Text)
	if len(s) > 1 && s[0] == '"' && s[len(s)-1] == '"' {
		s = s[1 : len(s)-1]
	} else {
		s = q.Text
	}
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		c := s[i]
		if c != '\\' {
			b.WriteByte(c)
			continue
		}
		where := strings.Index(q.Text, s) + i
		if i++; i >= len(s) {
			return Result{}, at(q.Text, where, "косая черта в конце ни к чему не относится")
		}
		switch s[i] {
		case '"', '\\', '/', '\'':
			b.WriteByte(s[i])
		case 'n':
			b.WriteByte('\n')
		case 'r':
			b.WriteByte('\r')
		case 't':
			b.WriteByte('\t')
		case 'b':
			b.WriteByte('\b')
		case 'f':
			b.WriteByte('\f')
		case 'u':
			end := i + 5
			if end+6 <= len(s) && s[end:end+2] == `\u` && strings.IndexByte("89abAB", s[min(len(s)-1, i+2)]) >= 0 && s[i+1]|0x20 == 'd' {
				end += 6
			}
			var part string
			if end > len(s) || json.Unmarshal([]byte(`"`+s[i-1:end]+`"`), &part) != nil || part == "\uFFFD" && !strings.EqualFold(s[i+1:end], "fffd") {
				return Result{}, at(q.Text, where, "после \\u нужны четыре шестнадцатеричные цифры, а для редких символов - пара")
			}
			b.WriteString(part)
			i = end - 1
		default:
			f := at(q.Text, where, "неизвестная последовательность \\"+string([]rune(s[i:min(len(s), i+4)])[:1]))
			f.Bare = "неизвестная последовательность после косой черты"
			return Result{}, f
		}
	}
	return Result{Text: b.String(), File: &File{Name: "text.txt"}}, nil
}

func compareLists(_ context.Context, q Request) (Result, error) {
	key := func(s string) string {
		if q.on("case") {
			return strings.ToLower(s)
		}
		return s
	}
	read := func(s string) (order []string, have map[string]bool, twice int) {
		have = map[string]bool{}
		for _, l := range lines(s) {
			if l = strings.TrimSpace(l); l == "" {
				continue
			}
			if have[key(l)] {
				twice++
				continue
			}
			have[key(l)], order = true, append(order, l)
		}
		return order, have, twice
	}
	a, inA, moreA := read(q.Text)
	b, inB, moreB := read(q.More)
	var both, left, right []string
	for _, s := range a {
		if inB[key(s)] {
			both = append(both, s)
		} else {
			left = append(left, s)
		}
	}
	for _, s := range b {
		if !inA[key(s)] {
			right = append(right, s)
		}
	}
	pick := map[string][]string{"both": both, "a": left, "b": right, "differ": append(slices.Clone(left), right...), "any": append(slices.Clone(a), right...)}
	list, ok := pick[q.Opt["mode"]]
	if !ok {
		list = both
	}
	r := Result{Text: strings.Join(list, "\n"), File: &File{Name: "list.txt"}, Facts: []Fact{
		{Key: "Есть в обоих", Value: itoa(len(both))}, {Key: "Только в первом", Value: itoa(len(left))}, {Key: "Только во втором", Value: itoa(len(right))}}}
	if moreA+moreB > 0 {
		r.Notes = append(r.Notes, note("info", "Повторы внутри списков считаются один раз: в первом %d, во втором %d", moreA, moreB))
	}
	return r, nil
}

func changeText(_ context.Context, q Request) (Result, error) {
	s := q.Text
	words := strings.FieldsFunc(s, func(r rune) bool {
		return !unicode.IsLetter(r) && !unicode.IsDigit(r) && r != '\'' && r != '-' && r != '_'
	})
	paragraphs, filled, was := 0, 0, false
	for _, l := range lines(s) {
		some := strings.TrimSpace(l) != ""
		if some {
			filled++
			if !was {
				paragraphs++
			}
		}
		was = some
	}
	spaces := 0
	for _, r := range s {
		if unicode.IsSpace(r) {
			spaces++
		}
	}
	all := utf8.RuneCountInString(s)
	r := Result{Facts: []Fact{{Key: "Символов", Value: itoa(all)}, {Key: "Без пробелов", Value: itoa(all - spaces)}, {Key: "Слов", Value: itoa(len(words))},
		{Key: "Строк", Value: fmt.Sprintf("%d, с текстом %d", len(lines(s)), filled)}, {Key: "Абзацев", Value: itoa(paragraphs)}, {Key: "Байт в UTF-8", Value: itoa(len(s))}}}
	if do := q.Opt["do"]; do != "" && do != "none" {
		out, err := recase(s, do)
		if err != nil {
			return Result{}, err
		}
		r.Text, r.File = out, &File{Name: "text.txt"}
	}
	return r, nil
}

func recase(s, how string) (string, error) {
	eachLine := func(fn func(string) string) string {
		list := strings.Split(s, "\n")
		for i, l := range list {
			list[i] = fn(l)
		}
		return strings.Join(list, "\n")
	}
	title := func(w string) string {
		r, n := utf8.DecodeRuneInString(w)
		return string(unicode.ToUpper(r)) + w[n:]
	}
	joined := func(sep string, first, rest func(string) string) string {
		return eachLine(func(l string) string {
			parts := pieces(l)
			for i, p := range parts {
				if i == 0 {
					parts[i] = first(p)
				} else {
					parts[i] = rest(p)
				}
			}
			return strings.Join(parts, sep)
		})
	}
	same := func(w string) string { return w }
	switch how {
	case "upper":
		return strings.ToUpper(s), nil
	case "lower":
		return strings.ToLower(s), nil
	case "title", "sentence":
		start := true
		return strings.Map(func(r rune) rune {
			switch {
			case unicode.IsLetter(r) || unicode.IsDigit(r):
				if start {
					start = false
					return unicode.ToUpper(r)
				}
				return unicode.ToLower(r)
			case how == "title" && r != '\'':
				start = true
			case strings.ContainsRune(".!?\n", r):
				start = true
			}
			return r
		}, s), nil
	case "camel":
		return joined("", same, title), nil
	case "pascal":
		return joined("", title, title), nil
	case "snake":
		return joined("_", same, same), nil
	case "kebab":
		return joined("-", same, same), nil
	case "const":
		return joined("_", strings.ToUpper, strings.ToUpper), nil
	case "trim":
		return eachLine(func(l string) string { return strings.Join(strings.Fields(l), " ") }), nil
	}
	list := lines(s)
	switch how {
	case "blank":
		list = slices.DeleteFunc(list, func(l string) bool { return strings.TrimSpace(l) == "" })
	case "sort":
		slices.SortStableFunc(list, func(a, b string) int { return strings.Compare(strings.ToLower(a), strings.ToLower(b)) })
	case "back":
		slices.Reverse(list)
	case "unique":
		seen := map[string]bool{}
		list = slices.DeleteFunc(list, func(l string) bool { was := seen[l]; seen[l] = true; return was })
	default:
		return "", errors.New("такого преобразования нет")
	}
	return strings.Join(list, "\n"), nil
}

// pieces: слова имени строчными: "HTTPServer id" -> http server id.
func pieces(s string) []string {
	var out []string
	r := []rune(s)
	start := 0
	flush := func(i int) {
		if i > start {
			out = append(out, strings.ToLower(string(r[start:i])))
		}
	}
	for i, c := range r {
		switch {
		case !unicode.IsLetter(c) && !unicode.IsDigit(c):
			flush(i)
			start = i + 1
		case i > start && unicode.IsUpper(c) && (!unicode.IsUpper(r[i-1]) || i+1 < len(r) && unicode.IsLower(r[i+1])):
			flush(i)
			start = i
		}
	}
	flush(len(r))
	return out
}

func makeText(_ context.Context, q Request) (Result, error) {
	words, n := strings.Fields(russianFill), q.num("n", 3, 1, 200)
	if q.Opt["lang"] == "la" {
		words = strings.Fields(latinFill)
	}
	last := ""
	word := func() string {
		w := words[rand.IntN(len(words))]
		for w == last {
			w = words[rand.IntN(len(words))]
		}
		last = w
		return w
	}
	sentence := func() string {
		list := make([]string, 5+rand.IntN(8))
		for i := range list {
			list[i] = word()
		}
		s := strings.Join(list, " ")
		r, size := utf8.DecodeRuneInString(s)
		return string(unicode.ToUpper(r)) + s[size:] + "."
	}
	many := func(n int, one func() string, sep string) string {
		list := make([]string, n)
		for i := range list {
			list[i] = one()
		}
		return strings.Join(list, sep)
	}
	var s string
	switch q.Opt["of"] {
	case "w":
		s = many(n, word, " ")
	case "s":
		s = many(n, sentence, " ")
	default:
		s = many(n, func() string { return many(3+rand.IntN(4), sentence, " ") }, "\n\n")
	}
	return Result{Text: s, File: &File{Name: "text.txt"}}, nil
}

// plainRepeat находит {,3}: в PHP это повтор, а здесь обычный текст. Экранированное и то, что в [классе] или комментарии, не считается. Где
// кончается (?x), не разбирается: лучше промолчать, чем подсказать зря.
func plainRepeat(s string, loose bool) string {
	class, first := 0, 0
	for i := 0; i < len(s); i++ {
		switch c := s[i]; {
		case c == '\\':
			i++
		case class > 0 && c == '[' && s[i-1] == '-': // вычитание [a-z-[aeiou]]
			class++
		case class > 0:
			if c == ']' && i > first {
				class--
			}
		case c == '[':
			class, first = 1, i+1
			if strings.HasPrefix(s[first:], "^") {
				first++
				i++
			}
		case strings.HasPrefix(s[i:], "(?#"):
			for i < len(s) && s[i] != ')' {
				i++
			}
		case c == '(' && reLoose.MatchString(s[i:]):
			loose = true
		case loose && c == '#':
			for i < len(s) && s[i] != '\n' {
				i++
			}
		case c == '{':
			if m := reUpTo.FindStringSubmatch(s[i:]); m != nil {
				return m[1]
			}
		}
	}
	return ""
}

func matchRegex(ctx context.Context, q Request) (Result, error) {
	if q.More == "" {
		return Result{}, errors.New("нужно выражение")
	}
	if len(q.Text) > maxRegex {
		return Result{}, errors.New("для регулярных выражений текст до 1 МБ")
	}
	opt := regexp2.None
	for k, v := range map[string]regexp2.RegexOptions{"i": regexp2.IgnoreCase, "m": regexp2.Multiline, "s": regexp2.Singleline, "x": regexp2.IgnorePatternWhitespace} {
		if q.on(k) {
			opt |= v
		}
	}
	re, err := regexp2.Compile(q.More, opt)
	if err != nil {
		return Result{}, &Fault{Text: "выражение не разобрать: проверь скобки, повторы и косые черты", Offset: -1, More: true}
	}
	re.MatchTimeout = patience
	slow := errors.New("выражение слишком долго ищет: упрости вложенные повторы вида (a+)+")
	text := []rune(q.Text)
	var r Result
	if most := plainRepeat(q.More, q.on("x")); most != "" && !q.Whole {
		r.Notes = append(r.Notes, note("info", "Здесь {,%s} ищется как текст, а не повтор. Повтор пишется {0,%s}", most, most))
	}
	t := &Table{Head: []string{"Место", "Совпадение"}}
	names := re.GetGroupNames()[1:]
	if len(names) > maxGroups && !q.Whole {
		names = names[:maxGroups]
		r.Notes = append(r.Notes, note("warn", "Показаны первые %d групп", maxGroups))
	}
	for _, n := range names {
		if n[0] >= '0' && n[0] <= '9' {
			n = "Группа " + n
		}
		t.Head = append(t.Head, n)
	}
	// Вложенные группы могут каждая держать весь текст, поэтому в таблице только начало.
	short := func(from, n int) string {
		if n > maxCell && !q.Whole {
			return string(text[from:from+maxCell]) + "..."
		}
		return string(text[from : from+n])
	}
	var all strings.Builder
	end, size, hollow, first := 0, 0, 0, q.on("first")
	m, err := re.FindRunesMatch(text)
	for ; m != nil && err == nil; m, err = re.FindNextMatch(m) {
		if ctx.Err() != nil {
			return Result{}, slow
		}
		t.All++
		if q.Whole && (t.All > maxWhole || size > maxOut) {
			return Result{}, errors.New("совпадений слишком много: сузь выражение")
		}
		if !q.Whole && t.All > maxMatches {
			break
		}
		if m.Index > end {
			r.Marks = append(r.Marks, Span{Text: string(text[end:m.Index])})
		}
		if m.Length == 0 {
			hollow++
		}
		r.Marks = append(r.Marks, Span{string(text[m.Index : m.Index+m.Length]), true})
		end = max(end, m.Index+m.Length)
		row := []string{itoa(m.Index + 1), short(m.Index, m.Length)}
		all.WriteString(m.String() + "\n")
		for _, n := range names {
			cell := "-"
			if g := m.GroupByName(n); g != nil && len(g.Captures) > 0 {
				cell = short(g.Index, g.Length)
			}
			if size += len(cell); q.Whole && size > maxOut {
				return Result{}, errors.New("группы не помещаются в 32 МБ: сузь выражение")
			}
			row = append(row, cell)
		}
		t.Rows = append(t.Rows, row)
		if first {
			break
		}
	}
	if err != nil {
		return Result{}, slow
	}
	r.Marks = append(r.Marks, Span{Text: string(text[end:])})
	r.Facts = []Fact{{Key: "Совпадений", Value: itoa(len(t.Rows))}}
	if t.All > maxMatches && !q.Whole {
		r.Notes = append(r.Notes, note("warn", "Показаны первые %d совпадений", maxMatches))
	}
	if len(t.Rows) == 0 {
		r.Notes, r.Facts = append(r.Notes, note("info", "Совпадений нет")), nil
		return r, nil
	}
	if first && !q.Whole {
		r.Facts[0].Value = "1 - только первое"
	}
	if hollow > 0 && !q.Whole {
		r.Notes = append(r.Notes, note("info", "Пустых совпадений: %d. Вертикальная метка показывает позицию без символа", hollow))
	}
	r.Table = t
	t.All = len(t.Rows)
	r.Text = all.String()
	return r, nil
}
