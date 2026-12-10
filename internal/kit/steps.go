package kit

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"
)

const (
	MaxSteps      = 12
	MaxStepsBytes = 64 << 10
	// NoteCut: на экране начало текста, весь он в File.
	NoteCut     = "Показаны первые 2 МБ, целиком - в файле"
	stepsSample = `[{"tool":"base64","opt":{"mode":"off"}},{"tool":"json"},{"tool":"redact"}]`
)

// stepTools: что можно поставить в цепочку - только текст в текст, без файлов, сети, ключей и выражений.
// opts - все допустимые значения настроек; need - без этой настройки шаг не понять.
var stepTools = map[string]stepTool{
	"json":   {run: formatJSON, opts: map[string][]string{"indent": indents, "sort": {"on"}}},
	"sql":    {run: formatSQL, opts: map[string][]string{"dialect": {"any", "postgres", "mysql", "mssql"}, "words": {"upper", "lower", "keep"}, "indent": indents}},
	"xml":    {run: formatXML, opts: map[string][]string{"indent": indents}},
	"yaml":   {run: jsonYAML, need: "mode", opts: map[string][]string{"mode": {"yaml", "json"}, "indent": indents}},
	"table":  {run: tableJSON, fixed: map[string]string{"show": "csv"}, opts: map[string][]string{"sep": {",", ";", "tab"}}},
	"text":   {run: changeText, need: "do", opts: map[string][]string{"do": {"upper", "lower", "title", "sentence", "camel", "pascal", "snake", "kebab", "const", "trim", "blank", "sort", "back", "unique"}}},
	"redact": {run: redactText, opts: map[string][]string{"keep-secrets": {"on"}, "keep-mail": {"on"}, "keep-ip": {"on"}}},
	"escape": {run: escapeText, need: "mode", opts: map[string][]string{"mode": bothWays, "ascii": {"on"}}},
	"base64": {run: convertBase64, need: "mode", opts: map[string][]string{"mode": bothWays, "url": {"on"}}},
	"url":    {run: handleURL, need: "mode", opts: map[string][]string{"mode": bothWays, "plus": {"on"}}},
	"html":   {run: convertHTML, need: "mode", opts: map[string][]string{"mode": bothWays, "all": {"on"}}},
	"gzip":   {run: handleGzip, need: "mode", opts: map[string][]string{"mode": bothWays}},
}

var (
	indents  = []string{"2", "4", "tab", "none"}
	bothWays = []string{"on", "off"}
)

type stepTool struct {
	run   func(context.Context, Request) (Result, error)
	need  string
	fixed map[string]string
	opts  map[string][]string
}

// Step: один шаг цепочки. В Opt только значения из списка, свободного текста здесь не бывает.
type Step struct {
	Tool string            `json:"tool"`
	Opt  map[string]string `json:"opt,omitempty"`
}

// CanStep: инструмент годится в цепочку.
func CanStep(id string) bool { return stepTools[id].run != nil }

// CheckSteps проверяет цепочку и убирает пустые настройки. Ошибка называет шаг, но не чужие слова.
func CheckSteps(steps []Step) ([]Step, error) {
	if len(steps) == 0 {
		return nil, errors.New("в цепочке нет шагов")
	}
	if len(steps) > MaxSteps {
		return nil, fmt.Errorf("в цепочке может быть до %d шагов", MaxSteps)
	}
	out := make([]Step, len(steps))
	for i, s := range steps {
		t := stepTools[s.Tool]
		if t.run == nil {
			return nil, fmt.Errorf("шаг %d: такого действия в цепочке нет", i+1)
		}
		out[i] = Step{Tool: s.Tool, Opt: map[string]string{}}
		for k, v := range s.Opt {
			if v == "" {
				continue
			}
			if !slices.Contains(t.opts[k], v) {
				return nil, fmt.Errorf("шаг %d: настройка не подходит действию", i+1)
			}
			out[i].Opt[k] = v
		}
		if t.need != "" && out[i].Opt[t.need] == "" {
			return nil, fmt.Errorf("шаг %d: не сказано, что сделать", i+1)
		}
	}
	return out, nil
}

// ParseSteps читает цепочку из JSON; незнакомое поле - ошибка.
func ParseSteps(data string) ([]Step, error) {
	if len(data) > MaxStepsBytes {
		return nil, errors.New("описание цепочки больше 64 КБ")
	}
	var steps []Step
	if StrictJSON([]byte(data), &steps) != nil {
		return nil, errors.New("описание цепочки не разобрать")
	}
	return CheckSteps(steps)
}

// StrictJSON: ровно одно значение без незнакомых и повторных полей. Decoder.More лишние ] и } после значения не замечает.
func StrictJSON(data []byte, v any) error {
	d := json.NewDecoder(bytes.NewReader(data))
	d.DisallowUnknownFields()
	if err := d.Decode(v); err != nil {
		return err
	}
	if _, err := d.Token(); err != io.EOF {
		return errors.New("после значения есть лишнее")
	}
	return noTwins(json.NewDecoder(bytes.NewReader(data)))
}

// noTwins: из повторных полей encoding/json молча берет последнее, а регистр имен не различает.
func noTwins(d *json.Decoder) error {
	t, err := d.Token()
	if err != nil || t != json.Delim('{') && t != json.Delim('[') {
		return err
	}
	seen := map[string]bool{}
	for d.More() {
		if t == json.Delim('{') {
			name, err := d.Token()
			if err != nil {
				return err
			}
			key := strings.Map(func(r rune) rune {
				low := r
				for f := unicode.SimpleFold(r); f != r; f = unicode.SimpleFold(f) {
					low = min(low, f)
				}
				return low
			}, name.(string))
			if seen[key] {
				return errors.New("поле повторяется")
			}
			seen[key] = true
		}
		if err := noTwins(d); err != nil {
			return err
		}
	}
	_, err = d.Token()
	return err
}

// runSteps выполняет цепочку внутри одного запуска: срок, отмена и место в очереди у нее общие.
func runSteps(ctx context.Context, q Request) (Result, error) {
	steps, err := ParseSteps(q.Opt["steps"])
	if err != nil {
		return Result{}, err
	}
	last, err := q.whole("until", len(steps), 1, len(steps), "до какого шага")
	if err != nil {
		return Result{}, err
	}
	var out Result
	text, total := q.Text, 0
	for i, s := range steps[:last] {
		if ctx.Err() != nil {
			return Result{}, stopped(ctx)
		}
		e, _ := Find(s.Tool)
		where := fmt.Sprintf("Шаг %d, %s: ", i+1, e.Title)
		if i > 0 && len(text) > MaxText {
			return Result{}, errors.New(where + "на вход пришло больше 2 МБ")
		}
		t := stepTools[s.Tool]
		opt := map[string]string{}
		for k, v := range t.fixed {
			opt[k] = v
		}
		for k, v := range s.Opt {
			opt[k] = v
		}
		r, err := t.run(ctx, Request{Tool: s.Tool, Text: text, Opt: opt, Whole: true})
		if err != nil {
			return Result{}, stepFault(where, err, i == 0)
		}
		size := len(r.Text)
		if r.Partial {
			data := r.File.Data
			if !utf8.Valid(data) || bytes.IndexByte(data, 0) >= 0 {
				return Result{}, errors.New(where + "получились байты, а не текст: дальше их не передать")
			}
			if i+1 < last {
				return Result{}, errors.New(where + "получилось больше 2 МБ: следующему шагу столько не передать")
			}
			out.Partial, out.File, size = true, &File{Data: data}, len(data)
		}
		if total += size; total > maxOut {
			return Result{}, errors.New(where + "результаты шагов вместе больше 32 МБ")
		}
		for _, n := range r.Notes {
			if n.Level != "info" && n.Text != NoteCut {
				out.Notes = append(out.Notes, Note{Level: n.Level, Text: where + n.Quiet()})
			}
		}
		text = r.Text
	}
	out.Text = text
	name := "result.txt"
	if last == len(steps) && steps[last-1].Tool == "json" {
		name = "data.json"
	}
	if out.Partial {
		out.File.Name = name
		out.Notes = append(out.Notes, note("warn", NoteCut))
	} else {
		out.File = &File{Name: name}
	}
	if last < len(steps) {
		out.Notes = append([]Note{note("info", "Показан промежуточный результат: шаг %d из %d", last, len(steps))}, out.Notes...)
	}
	return out, nil
}

// stepFault: место ошибки понятно только у первого шага, дальше текст человеку не виден.
func stepFault(where string, err error, first bool) *Fault {
	f, ok := errors.AsType[*Fault](err)
	if !ok {
		return &Fault{Text: where + err.Error(), Offset: -1}
	}
	out := &Fault{Text: where + f.Quiet(), Offset: -1}
	if first {
		out.Line, out.Col, out.Offset = f.Line, f.Col, f.Offset
	} else if f.Line > 0 {
		out.Text += fmt.Sprintf(" (строка %d, символ %d результата предыдущего шага)", f.Line, f.Col)
	}
	return out
}
