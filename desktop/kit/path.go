package kit

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/theory/jsonpath"
	"github.com/theory/jsonpath/spec"
)

const maxPathDoc = 1 << 20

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
