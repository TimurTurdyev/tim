package httpreq

import (
	"bytes"
	"context"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/TimurTurdyev/tim/internal/kit"
)

const compareTime = 10 * time.Second

// Difference: чем второй ответ отличается от первого.
type Difference struct {
	Same    bool           `json:"same"`
	Was     int            `json:"was_status"`
	Now     int            `json:"now_status"`
	Headers []HeaderChange `json:"headers"`
	// Body: same, diff, none - сравнивать нечего, unread - построчно сравнить нельзя, причина в Notes.
	Body  string    `json:"body"`
	Rows  []kit.Row `json:"rows,omitempty"`
	Patch string    `json:"-"` // то же в виде unified diff
	Notes []string  `json:"notes,omitempty"`
}

// HeaderChange: Was и Now пусты у добавленного и пропавшего.
type HeaderChange struct {
	Name   string   `json:"name"`
	Was    []string `json:"was,omitempty"`
	Now    []string `json:"now,omitempty"`
	Secret bool     `json:"secret,omitempty"`
}

// Compare сравнивает код, заголовки и тело. pretty - JSON с отступами, если он с обеих сторон.
func Compare(ctx context.Context, a, b *Response, pretty bool) Difference {
	d := Difference{Was: a.Status, Now: b.Status, Headers: headerChanges(a.Headers, b.Headers)}
	if !a.Whole() || !b.Whole() {
		d.Notes = append(d.Notes, "Сравнивается то, что пришло: "+map[bool]string{true: "первый", false: "второй"}[!a.Whole()]+" ответ неполный")
	}
	d.body(ctx, a, b, pretty)
	d.Same = d.Was == d.Now && len(d.Headers) == 0 && (d.Body == "same" || d.Body == "none") && a.Whole() && b.Whole()
	return d
}

func (d *Difference) body(ctx context.Context, a, b *Response, pretty bool) {
	x, y := a.Read(), b.Read()
	if len(a.Body) == 0 && len(b.Body) == 0 {
		d.Body = "none"
		return
	}
	if bytes.Equal(a.Body, b.Body) {
		d.Body = "same"
		return
	}
	d.Body = "unread"
	if x.Kind == KindBinary || y.Kind == KindBinary {
		d.Notes = append(d.Notes, fmt.Sprintf("Тела разные. Это байты, построчно не сравнить: %d и %d байт", len(a.Body), len(b.Body)))
		return
	}
	left, right := x.Text, y.Text
	if pretty {
		l, err1 := x.Pretty()
		r, err2 := y.Pretty()
		if err1 == nil && err2 == nil {
			left, right = l, r
		} else {
			d.Notes = append(d.Notes, "JSON не с обеих сторон, сравнивается исходный текст")
		}
	}
	if left == right {
		d.Body = "same"
		d.Notes = append(d.Notes, "Отличаются только пробелы между частями JSON")
		return
	}
	if len(left) > kit.MaxText || len(right) > kit.MaxText {
		d.Notes = append(d.Notes, "Тела разные. Построчно сравнивается до 2 МБ")
		return
	}
	r := kit.Run(ctx, kit.Request{Tool: "diff", Text: left, More: right, Time: compareTime})
	if r.Fault != nil {
		d.Notes = append(d.Notes, "Тела разные, построчно сравнить не вышло: "+r.Fault.Quiet())
		return
	}
	d.Body, d.Rows, d.Patch = "diff", r.Diff, r.Text
	for _, n := range r.Notes {
		d.Notes = append(d.Notes, n.Text)
	}
}

// headerChanges: различия по именам; у одного имени важен и порядок значений.
func headerChanges(a, b []Field) []HeaderChange {
	collect := func(list []Field) map[string][]string {
		out := map[string][]string{}
		for _, h := range list {
			out[h.Name] = append(out[h.Name], h.Value)
		}
		return out
	}
	was, now := collect(a), collect(b)
	names := []string{}
	for _, h := range slices.Concat(a, b) {
		if !slices.Contains(names, h.Name) {
			names = append(names, h.Name)
		}
	}
	slices.SortFunc(names, strings.Compare)
	out := []HeaderChange{}
	for _, n := range names {
		if !slices.Equal(was[n], now[n]) {
			out = append(out, HeaderChange{Name: n, Was: was[n], Now: now[n], Secret: SecretName(n)})
		}
	}
	return out
}
