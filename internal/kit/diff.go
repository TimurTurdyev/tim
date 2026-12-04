package kit

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"unicode"
)

const (
	around   = 3    // сколько одинаковых строк видно рядом с изменением
	maxRows  = 4000 // больше строк на экране не показываем
	maxEdits = 2000 // дальше точный поиск дорог: участок считается замененным целиком
)

// Row: строка сравнения. Kind: "=" одинаковые, "~" изменена, "-" только слева, "+" только справа,
// "." - пропущено Skip одинаковых.
type Row struct {
	Kind  string `json:"k"`
	A     int    `json:"a,omitempty"`
	B     int    `json:"b,omitempty"`
	Left  []Span `json:"l,omitempty"`
	Right []Span `json:"r,omitempty"`
	Skip  int    `json:"skip,omitempty"`
}

// edit: строки a[A0:A1] заменены на b[B0:B1].
type edit struct{ a0, a1, b0, b1 int }

func compareTexts(ctx context.Context, q Request) (Result, error) {
	if q.Text == "" && q.More == "" {
		return Result{}, errors.New("пусто: нужны два текста")
	}
	a, b := lines(q.Text), lines(q.More)
	key := func(s string) string {
		if q.on("space") {
			s = strings.Join(strings.Fields(s), " ")
		}
		if q.on("case") {
			s = strings.ToLower(s)
		}
		return s
	}
	edits, err := diff(ctx, index(a, key), index(b, key))
	if err != nil {
		return Result{}, err
	}
	rows, minus, plus, changed := present(a, b, edits)
	r := Result{Diff: rows, Text: patch(a, b, edits)}
	if len(edits) == 0 {
		text := "Тексты совпадают"
		if q.Text != q.More {
			text = "Отличаются только пробелами, регистром или концами строк"
		}
		r.Diff, r.Text = nil, ""
		r.Notes = append(r.Notes, note("ok", "%s", text))
		return r, nil
	}
	r.Facts = []Fact{{Key: "Изменено", Value: fmt.Sprint(changed)}, {Key: "Удалено", Value: fmt.Sprint(minus)}, {Key: "Добавлено", Value: fmt.Sprint(plus)}}
	if len(rows) > maxRows && !q.Whole {
		r.Diff = rows[:maxRows]
		r.Notes = append(r.Notes, note("warn", "Показаны первые %d строк сравнения, целиком - в копии и файле", maxRows))
	}
	r.File = &File{Name: "changes.diff"}
	return r, nil
}

// lines: \r\n и \n считаются одним переносом.
func lines(s string) []string {
	if s == "" {
		return nil
	}
	return strings.Split(strings.TrimSuffix(strings.ReplaceAll(s, "\r\n", "\n"), "\n"), "\n")
}

func index(list []string, key func(string) string) []string {
	out := make([]string, len(list))
	for i, s := range list {
		out[i] = key(s)
	}
	return out
}

// diff: общие начало и конец, затем строки, которые есть в обоих текстах по одному разу, между ними - Майерс.
func diff(ctx context.Context, a, b []string) ([]edit, error) {
	var out []edit
	add := func(e edit) {
		if e.a0 == e.a1 && e.b0 == e.b1 {
			return
		}
		if n := len(out); n > 0 && out[n-1].a1 == e.a0 && out[n-1].b1 == e.b0 {
			out[n-1].a1, out[n-1].b1 = e.a1, e.b1
			return
		}
		out = append(out, e)
	}
	var walk func(a0, a1, b0, b1 int) error
	walk = func(a0, a1, b0, b1 int) error {
		if err := ctx.Err(); err != nil {
			return stopped(ctx)
		}
		for a0 < a1 && b0 < b1 && a[a0] == b[b0] {
			a0, b0 = a0+1, b0+1
		}
		for a0 < a1 && b0 < b1 && a[a1-1] == b[b1-1] {
			a1, b1 = a1-1, b1-1
		}
		if a0 == a1 || b0 == b1 {
			add(edit{a0, a1, b0, b1})
			return nil
		}
		if marks := anchors(a, b, a0, a1, b0, b1); len(marks) > 0 {
			for _, m := range marks {
				if err := walk(a0, m[0], b0, m[1]); err != nil {
					return err
				}
				a0, b0 = m[0], m[1]
			}
			// Последний якорь совпадает, поэтому участок с него уменьшится на общее начало.
			return walk(a0, a1, b0, b1)
		}
		for _, e := range myers(ctx, a[a0:a1], b[b0:b1]) {
			add(edit{e.a0 + a0, e.a1 + a0, e.b0 + b0, e.b1 + b0})
		}
		return nil
	}
	return out, walk(0, len(a), 0, len(b))
}

// anchors: самая длинная возрастающая цепочка строк, единственных в обоих участках.
func anchors(a, b []string, a0, a1, b0, b1 int) [][2]int {
	type seen struct{ na, nb, ia, ib int }
	count := map[string]*seen{}
	for i := a0; i < a1; i++ {
		s := count[a[i]]
		if s == nil {
			s = &seen{}
			count[a[i]] = s
		}
		s.na, s.ia = s.na+1, i
	}
	for i := b0; i < b1; i++ {
		if s := count[b[i]]; s != nil {
			s.nb, s.ib = s.nb+1, i
		}
	}
	var pairs [][2]int
	for i := a0; i < a1; i++ {
		if s := count[a[i]]; s.na == 1 && s.nb == 1 {
			pairs = append(pairs, [2]int{i, s.ib})
		}
	}
	var tails []int
	prev := make([]int, len(pairs))
	for i, p := range pairs {
		lo, hi := 0, len(tails)
		for lo < hi {
			if mid := (lo + hi) / 2; pairs[tails[mid]][1] < p[1] {
				lo = mid + 1
			} else {
				hi = mid
			}
		}
		prev[i] = -1
		if lo > 0 {
			prev[i] = tails[lo-1]
		}
		if lo == len(tails) {
			tails = append(tails, i)
		} else {
			tails[lo] = i
		}
	}
	if len(tails) == 0 {
		return nil
	}
	out := make([][2]int, len(tails))
	for i, k := len(tails)-1, tails[len(tails)-1]; i >= 0; i, k = i-1, prev[k] {
		out[i] = pairs[k]
	}
	return out
}

func myers(ctx context.Context, a, b []string) []edit {
	n, m := len(a), len(b)
	whole := []edit{{0, n, 0, m}}
	top := min(n+m, maxEdits)
	v := make([]int, 2*top+3)
	var trace [][]int
	for d := 0; d <= top; d++ {
		if ctx.Err() != nil {
			return whole
		}
		trace = append(trace, append([]int(nil), v[top+1-d-1:top+1+d+2]...))
		for k := -d; k <= d; k += 2 {
			c := top + 1 + k
			x := v[c-1] + 1
			if k == -d || k != d && v[c-1] < v[c+1] {
				x = v[c+1]
			}
			y := x - k
			for x < n && y < m && a[x] == b[y] {
				x, y = x+1, y+1
			}
			v[c] = x
			if x >= n && y >= m {
				return unwind(trace, n, m)
			}
		}
	}
	return whole
}

// unwind проходит записанные шаги от конца к началу. trace[d] - срез v от -d-1 до d+1 до шага d.
func unwind(trace [][]int, x, y int) []edit {
	var back []edit
	for d := len(trace) - 1; d > 0; d-- {
		v := trace[d]
		k, zero := x-y, d+1
		p := k - 1
		if k == -d || k != d && v[zero+k-1] < v[zero+k+1] {
			p = k + 1
		}
		px := v[zero+p]
		py := px - p
		e := edit{px, px, py, py}
		if p == k-1 {
			e.a1++
		} else {
			e.b1++
		}
		back = append(back, e)
		x, y = px, py
	}
	var out []edit
	for i := len(back) - 1; i >= 0; i-- {
		e := back[i]
		if n := len(out); n > 0 && out[n-1].a1 == e.a0 && out[n-1].b1 == e.b0 {
			out[n-1].a1, out[n-1].b1 = e.a1, e.b1
		} else {
			out = append(out, e)
		}
	}
	return out
}

func present(a, b []string, edits []edit) (rows []Row, minus, plus, changed int) {
	i, j := 0, 0
	plain := func(s string) []Span { return []Span{{Text: s}} }
	same := func(upto int, tail bool) {
		n, head := upto-i, around
		if i == 0 {
			head = 0
		}
		foot := around
		if tail {
			foot = 0
		}
		for k := range n {
			if k >= head && k < n-foot && n-head-foot > 1 {
				if k == head {
					rows = append(rows, Row{Kind: ".", Skip: n - head - foot})
				}
				continue
			}
			rows = append(rows, Row{Kind: "=", A: i + k + 1, B: j + k + 1, Left: plain(a[i+k]), Right: plain(b[j+k])})
		}
		i, j = i+n, j+n
	}
	for _, e := range edits {
		same(e.a0, false)
		both := min(e.a1-e.a0, e.b1-e.b0)
		for k := range both {
			l, r := words(a[e.a0+k], b[e.b0+k])
			rows = append(rows, Row{Kind: "~", A: e.a0 + k + 1, B: e.b0 + k + 1, Left: l, Right: r})
		}
		for k := e.a0 + both; k < e.a1; k++ {
			rows = append(rows, Row{Kind: "-", A: k + 1, Left: plain(a[k])})
		}
		for k := e.b0 + both; k < e.b1; k++ {
			rows = append(rows, Row{Kind: "+", B: k + 1, Right: plain(b[k])})
		}
		changed, minus, plus = changed+both, minus+e.a1-e.a0-both, plus+e.b1-e.b0-both
		i, j = e.a1, e.b1
	}
	same(len(a), true)
	return rows, minus, plus, changed
}

// words отмечает в паре строк отличающиеся слова.
func words(a, b string) (left, right []Span) {
	x, y := split(a), split(b)
	if len(x)+len(y) > 2000 {
		return []Span{{a, true}}, []Span{{b, true}}
	}
	paint := func(list []string, from, to int, on bool, out []Span) []Span {
		if from == to {
			return out
		}
		return append(out, Span{strings.Join(list[from:to], ""), on})
	}
	i, j := 0, 0
	for _, e := range myers(context.Background(), x, y) {
		left, right = paint(x, i, e.a0, false, left), paint(y, j, e.b0, false, right)
		left, right = paint(x, e.a0, e.a1, true, left), paint(y, e.b0, e.b1, true, right)
		i, j = e.a1, e.b1
	}
	return paint(x, i, len(x), false, left), paint(y, j, len(y), false, right)
}

func split(s string) []string {
	var out []string
	start, was := 0, 0
	for i, r := range s {
		kind := 1
		switch {
		case unicode.IsLetter(r) || unicode.IsDigit(r) || r == '_':
			kind = 2
		case unicode.IsSpace(r):
			kind = 3
		}
		if i > 0 && (kind != was || kind == 1) {
			out = append(out, s[start:i])
			start = i
		}
		was = kind
	}
	if s != "" {
		out = append(out, s[start:])
	}
	return out
}

// patch: то же сравнение в виде unified diff.
func patch(a, b []string, edits []edit) string {
	var out strings.Builder
	out.WriteString("--- было\n+++ стало\n")
	for i := 0; i < len(edits); {
		last := i
		for last+1 < len(edits) && edits[last+1].a0-edits[last].a1 <= 2*around {
			last++
		}
		first, end := edits[i], edits[last]
		pre, post := min(around, first.a0), min(around, len(a)-end.a1)
		a0, b0 := first.a0-pre, first.b0-pre
		span := func(from, n int) string {
			if n == 0 {
				return fmt.Sprintf("%d,0", from)
			}
			return fmt.Sprintf("%d,%d", from+1, n)
		}
		fmt.Fprintf(&out, "@@ -%s +%s @@\n", span(a0, end.a1+post-a0), span(b0, end.b1+post-b0))
		put := func(sign string, list []string) {
			for _, s := range list {
				out.WriteString(sign + s + "\n")
			}
		}
		x := a0
		for _, e := range edits[i : last+1] {
			put(" ", a[x:e.a0])
			put("-", a[e.a0:e.a1])
			put("+", b[e.b0:e.b1])
			x = e.a1
		}
		put(" ", a[x:x+post])
		i = last + 1
	}
	return out.String()
}
