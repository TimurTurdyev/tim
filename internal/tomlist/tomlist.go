package tomlist

import (
	"bytes"
	"errors"
	"fmt"
	"maps"
	"reflect"
	"slices"
	"strconv"
	"strings"

	"github.com/BurntSushi/toml"
)

// inline: до скольких строк список пишется в одну строку.
const inline = 3

// List: список key верхнего уровня. Set=false - ключа в файле нет.
type List struct {
	Items []string
	Set   bool

	src []byte
	key string
}

// patch: правка по местам исходного файла - что вырезать и что вставить перед каким байтом.
type patch struct {
	cut []bool
	put map[int]string
}

// Read разбирает файл. Ключ, записанный другими буквами, не трогается: настоящий разборщик его принял бы, а мы завели
// бы второй.
func Read(src []byte, key string) (List, error) {
	l := List{src: src, key: key}
	all, err := decode(src)
	if err != nil {
		return l, err
	}
	for k := range all {
		if k != key && strings.EqualFold(k, key) {
			return l, fmt.Errorf("ключ %s записан как %s, поправь руками", key, k)
		}
	}
	raw, ok := all[key]
	if !ok {
		return l, nil
	}
	list, ok := raw.([]any)
	if !ok {
		return l, fmt.Errorf("%s - не список, поправь руками", key)
	}
	l.Set = true
	for _, v := range list {
		s, ok := v.(string)
		if !ok {
			return l, fmt.Errorf("в %s есть не строка, поправь руками", key)
		}
		l.Items = append(l.Items, s)
	}
	return l, nil
}

// Write: новый текст файла со списком next. Прежние строки списка, которые остались, стоят где стояли, вместе со своими
// комментариями; новые добавляются в конец. drop - номера прежних строк, которых больше нет, swap - на что их заменить.
func (l List) Write(drop map[int]bool, swap map[int]string, add []string) ([]byte, error) {
	var want []string
	for i, v := range l.Items {
		if s, ok := swap[i]; ok {
			want = append(want, s)
		} else if !drop[i] {
			want = append(want, v)
		}
	}
	want = append(want, add...)
	out, lost, err := l.edit(drop, swap, add, want)
	if err != nil {
		return nil, fmt.Errorf("список %s %w", l.key, err)
	}
	if err := l.verify(out, want, lost); err != nil {
		return nil, fmt.Errorf("список %s %w", l.key, err)
	}
	return out, nil
}

// edit отдает и комментарии, которые уходят вместе со своей строкой.
func (l List) edit(drop map[int]bool, swap map[int]string, add, want []string) (out []byte, lost []string, err error) {
	f, err := scan(l.src, l.key)
	if err != nil {
		return nil, nil, err
	}
	nl := "\n"
	if bytes.Contains(l.src, []byte("\r\n")) {
		nl = "\r\n"
	}
	p := patch{cut: make([]bool, len(l.src)), put: map[int]string{}}
	if f.list == nil {
		head, tail := "", nl
		if f.root > 0 && l.src[f.root-1] != '\n' {
			head = nl
		}
		if f.root == 0 && len(l.src) > 0 {
			tail += nl
		}
		p.put[f.root] = head + l.key + " = " + render(want, nl) + tail
		return p.apply(l.src), nil, nil
	}
	if len(f.items) != len(l.Items) {
		return nil, nil, errShape
	}
	for i, it := range f.items {
		if s, ok := swap[i]; ok {
			p.drop(it)
			p.put[it.from] = strconv.Quote(s)
		} else if drop[i] {
			p.drop(l.cut(f, i, drop))
		}
	}
	if len(add) > 0 {
		l.append(p, f, add, nl)
	}
	for _, c := range f.comments {
		// Комментарий уходит только со своей строкой: вырезанный заодно чужой сверка заметит, и правки не будет.
		own := func(i int) bool {
			line, alone := l.line(f.items[i])
			return alone && drop[i] && c.from >= line.from && c.to <= line.to
		}
		if slices.ContainsFunc(slices.Collect(maps.Keys(drop)), own) {
			lost = append(lost, string(l.src[c.from:c.to]))
		}
	}
	return p.apply(l.src), lost, nil
}

// append ставит новые строки после последней прежней: списком в столбик или в ту же строку.
func (l List) append(p patch, f found, add []string, nl string) {
	if len(f.items) == 0 {
		inside := span{f.list.from + 1, f.list.to - 1}
		if len(bytes.TrimSpace(l.src[inside.from:inside.to])) == 0 {
			p.drop(*f.list)
			p.put[f.list.from] = render(add, nl)
			return
		}
		// Внутри только комментарии: новые строки - перед закрывающей скобкой, комментарий до нее уже закончился.
		p.put[inside.to] = "  " + strings.Join(quoted(add), ","+nl+"  ") + "," + nl
		return
	}
	last := f.items[len(f.items)-1]
	line, alone := l.line(last)
	if !alone {
		p.put[last.to] = ", " + strings.Join(quoted(add), ", ")
		return
	}
	indent := string(l.src[line.from:last.from])
	p.put[line.to] = indent + strings.Join(quoted(add), ","+nl+indent) + "," + nl
	if !l.comma(last.to) {
		p.put[last.to] = ","
	}
}

// cut: что уходит вместе со строкой номер i. Если она на своей строке файла - вся эта строка.
func (l List) cut(f found, i int, drop map[int]bool) span {
	it := f.items[i]
	if line, alone := l.line(it); alone {
		return line
	}
	if i+1 < len(f.items) {
		return span{it.from, f.items[i+1].from}
	}
	// Последняя: уходит вместе с запятой перед ней, если прежняя остается.
	for j := i - 1; j >= 0; j-- {
		if !drop[j] {
			if _, alone := l.line(f.items[j]); !alone {
				return span{f.items[j].to, it.to}
			}
			break
		}
	}
	if l.comma(it.to) {
		return span{it.from, it.to + 1 + bytes.IndexByte(l.src[it.to:], ',')}
	}
	return it
}

// line: строка файла целиком и стоит ли значение на ней одно.
func (l List) line(it span) (span, bool) {
	from := bytes.LastIndexByte(l.src[:it.from], '\n') + 1
	end := bytes.IndexByte(l.src[it.to:], '\n')
	if end < 0 || len(bytes.TrimSpace(l.src[from:it.from])) > 0 {
		return span{}, false
	}
	to := it.to + end + 1
	rest := bytes.TrimSpace(l.src[it.to:to])
	rest = bytes.TrimSpace(bytes.TrimPrefix(rest, []byte(",")))
	return span{from, to}, len(rest) == 0 || rest[0] == '#'
}

func (l List) comma(at int) bool {
	return bytes.HasPrefix(bytes.TrimLeft(l.src[at:], " \t"), []byte(","))
}

// verify: настоящий разборщик видит нужный список и все прежнее остальное, а комментарии на месте.
func (l List) verify(out []byte, want, lost []string) error {
	old, err := decode(l.src)
	if err != nil {
		return err
	}
	now, err := decode(out)
	if err != nil {
		return errShape
	}
	got, err := Read(out, l.key)
	if err != nil || !got.Set || !slices.Equal(got.Items, want) {
		return errShape
	}
	delete(old, l.key)
	delete(now, l.key)
	if !reflect.DeepEqual(old, now) {
		return errShape
	}
	was, err1 := scan(l.src, l.key)
	is, err2 := scan(out, l.key)
	if errors.Join(err1, err2) != nil {
		return errShape
	}
	if !slices.Equal(texts(l.src, was.comments), slices.Sorted(slices.Values(append(texts(out, is.comments), lost...)))) {
		return errShape
	}
	return nil
}

func texts(src []byte, list []span) []string {
	var out []string
	for _, c := range list {
		out = append(out, string(src[c.from:c.to]))
	}
	slices.Sort(out)
	return out
}

func decode(src []byte) (map[string]any, error) {
	out := map[string]any{}
	return out, toml.Unmarshal(src, &out)
}

func quoted(list []string) []string {
	out := make([]string, len(list))
	for i, s := range list {
		out[i] = strconv.Quote(s)
	}
	return out
}

func render(list []string, nl string) string {
	if len(list) <= inline {
		return "[" + strings.Join(quoted(list), ", ") + "]"
	}
	return "[" + nl + "  " + strings.Join(quoted(list), ","+nl+"  ") + "," + nl + "]"
}

func (p patch) drop(at span) {
	for i := at.from; i < at.to; i++ {
		p.cut[i] = true
	}
}

func (p patch) apply(src []byte) []byte {
	var out []byte
	for i := range len(src) + 1 {
		out = append(out, p.put[i]...)
		if i < len(src) && !p.cut[i] {
			out = append(out, src[i])
		}
	}
	return out
}
