package report

import (
	"encoding/json"
	"fmt"
	"time"
)

// Encode: отчёт в том же JSON, который читает Decode. Data не пишется: это форма для показа.
func Encode(r Report) ([]byte, error) {
	type fact struct {
		Key   string `json:"key"`
		Value string `json:"value"`
		Level Level  `json:"level"`
	}
	type step struct {
		Text    string `json:"text"`
		Command string `json:"command"`
	}
	out := struct {
		Title   string           `json:"title,omitempty"`
		Verdict map[string]any   `json:"verdict,omitempty"`
		Blocks  []map[string]any `json:"blocks"`
	}{Title: r.Title, Blocks: []map[string]any{}}
	if r.Verdict.Text != "" {
		out.Verdict = map[string]any{"level": r.Verdict.Level, "text": r.Verdict.Text}
	}
	for _, b := range r.Blocks {
		key, val := "", any(nil)
		switch b := b.(type) {
		case Heading:
			key, val = "heading", string(b)
		case Note:
			key, val = "note", string(b)
		case Facts:
			list := make([]fact, 0, len(b))
			for _, f := range b {
				list = append(list, fact(f))
			}
			key, val = "facts", list
		case Findings:
			key, val = "findings", b
		case Next:
			list := make([]step, 0, len(b))
			for _, s := range b {
				list = append(list, step(s))
			}
			key, val = "next", list
		case Table:
			key, val = "table", encodeTable(b)
		default:
			return nil, fmt.Errorf("неизвестный блок %T", b)
		}
		out.Blocks = append(out.Blocks, map[string]any{key: val})
	}
	return json.Marshal(out)
}

func encodeTable(t Table) map[string]any {
	name := func(words map[string]int, v int) string {
		for w, n := range words {
			if w != "" && n == v {
				return w
			}
		}
		return ""
	}
	kindWords, styleWords := map[string]int{}, map[string]int{}
	for w, k := range kinds {
		kindWords[w] = int(k)
	}
	for w, s := range styles {
		styleWords[w] = int(s)
	}
	cols := make([]map[string]string, 0, len(t.Columns))
	for _, c := range t.Columns {
		cols = append(cols, map[string]string{"title": c.Title, "kind": name(kindWords, int(c.Kind)), "style": name(styleWords, int(c.Style))})
	}
	rows := make([][]any, 0, len(t.Rows))
	for _, r := range t.Rows {
		row := make([]any, 0, len(r))
		for _, v := range r {
			switch v := v.(type) {
			case Mark:
				row = append(row, map[string]any{"text": v.Text, "level": v.Level})
			case time.Duration:
				row = append(row, v.Seconds())
			case nil, string, int, int64, float64:
				row = append(row, v)
			default:
				row = append(row, fmt.Sprint(v))
			}
		}
		rows = append(rows, row)
	}
	return map[string]any{"columns": cols, "rows": rows}
}
