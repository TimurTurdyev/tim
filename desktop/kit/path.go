package kit

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"strconv"
	"strings"

	"github.com/theory/jsonpath"
	"github.com/theory/jsonpath/spec"
)

const maxPathDoc = 1 << 20

// twig: узел документа рядом с его видом для библиотеки. Обход свой: библиотека перебирает ключи объекта
// в случайном порядке, а порядок и повторы выборки - часть ответа.
type twig struct {
	src  *value
	raw  any
	keys map[string]int
	kids []*twig
}

func grow(v *value) *twig {
	t := &twig{src: v}
	switch v.kind {
	case '{':
		last := map[string]int{} // повтор ключа: действует последнее значение
		for i, k := range v.keys {
			last[k.str()] = i
		}
		m := make(map[string]any, len(last))
		t.keys = make(map[string]int, len(last))
		for i, k := range v.keys {
			name := k.str()
			if last[name] != i {
				continue
			}
			kid := grow(v.kids[i])
			m[name], t.keys[name], t.kids = kid.raw, len(t.kids), append(t.kids, kid)
		}
		t.raw = m
	case '[':
		list := make([]any, len(v.kids))
		for i, k := range v.kids {
			kid := grow(k)
			list[i], t.kids = kid.raw, append(t.kids, kid)
		}
		t.raw = list
	case '"':
		t.raw = v.str()
	case '0':
		t.raw = json.Number(v.raw)
	case 'n':
	default:
		t.raw = v.kind == 't'
	}
	return t
}

func (t *twig) pick(s spec.Selector, root any, add func(*twig) error) error {
	n := len(t.kids)
	switch s := s.(type) {
	case spec.Name:
		if i, ok := t.keys[string(s)]; ok {
			return add(t.kids[i])
		}
	case spec.Index:
		i := int(s)
		if i < 0 {
			i += n
		}
		if t.src.kind == '[' && i >= 0 && i < n {
			return add(t.kids[i])
		}
	case spec.SliceSelector:
		if t.src.kind != '[' {
			return nil
		}
		low, high := s.Bounds(n)
		i := low
		if s.Step() < 0 {
			i = high
		}
		for ; s.Step() > 0 && i < high || s.Step() < 0 && i > low; i += s.Step() {
			if err := add(t.kids[i]); err != nil {
				return err
			}
		}
	case spec.WildcardSelector, *spec.FilterSelector:
		f, _ := s.(*spec.FilterSelector)
		for _, k := range t.kids {
			if f != nil && !f.Eval(k.raw, root) {
				continue
			}
			if err := add(k); err != nil {
				return err
			}
		}
	default:
		return errors.New("такой выбор не поддержан")
	}
	return nil
}

func (t *twig) walk(ctx context.Context, path *spec.PathQuery) ([]*twig, error) {
	now := []*twig{t}
	for _, part := range path.Segments() {
		var next []*twig
		add := func(k *twig) error {
			if len(next) >= maxNodes {
				return errLarge
			}
			next = append(next, k)
			return nil
		}
		var visit func(k *twig) error
		visit = func(k *twig) error {
			if ctx.Err() != nil {
				return stopped(ctx)
			}
			for _, s := range part.Selectors() {
				if err := k.pick(s, t.raw, add); err != nil {
					return err
				}
			}
			if part.IsDescendant() {
				for _, kid := range k.kids {
					if err := visit(kid); err != nil {
						return err
					}
				}
			}
			return nil
		}
		for _, k := range now {
			if err := visit(k); err != nil {
				return nil, err
			}
		}
		now = next
	}
	return now, nil
}

func selectJSON(ctx context.Context, q Request) (Result, error) {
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
	found, err := grow(v).walk(ctx, path.Query())
	if err != nil {
		return Result{}, err
	}
	hits := make([]*value, len(found))
	for i, t := range found {
		hits[i] = t.src
	}
	all := &value{kind: '[', kids: hits}
	out, err := all.pretty(indentOf(q))
	if err != nil {
		return Result{}, err
	}
	return Result{Notes: twins(p), Facts: []Fact{{Key: "Найдено", Value: fmt.Sprint(len(hits))}}, File: &File{Name: "selected.json"}, Text: out}, nil
}
