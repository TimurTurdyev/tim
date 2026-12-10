package kit

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"strings"
	"sync"
	"testing"
)

func steps(t *testing.T, text, list string, opt ...string) Result {
	return do(t, "steps", text, "", append([]string{"steps", list}, opt...)...)
}

func TestSteps(t *testing.T) {
	e, _ := Find("steps")
	q, _ := e.Example()
	want := "{\n  \"user\": \"[EMAIL-1]\",\n  \"token\": \"[SECRET-1]\",\n  \"ip\": \"[IP-1]\"\n}"
	if r := good(t, Run(context.Background(), q)); r.Text != want {
		t.Error(r.Text)
	}
	if r := good(t, steps(t, q.Text, stepsSample, "until", "1")); !strings.HasPrefix(r.Text, `{"user":"anna@`) || r.Notes[0].Level != "info" {
		t.Error(r)
	}
	if r := good(t, steps(t, "  ", `[{"tool":"text","opt":{"do":"trim"}},{"tool":"base64","opt":{"mode":"on"}}]`)); r.Text != "" {
		t.Errorf("пустой промежуточный результат: %q", r.Text)
	}
	for list, say := range map[string]string{
		`[]`: "нет шагов", `[{"tool":"image"}]`: "шаг 1", `[{"tool":"steps"}]`: "шаг 1", `[{"tool":"json","opt":{"x":"y"}}]`: "шаг 1", `[{"tool":"json","opt":{"indent":"9"}}]`: "шаг 1",
		`[{"tool":"json"},{"tool":"base64"}]`: "шаг 2", `[{"tool":"json","text":"x"}]`: "не разобрать", `[{"tool":"json"}] 1`: "не разобрать", `[{"tool":"json"}]]`: "не разобрать", `[{"tool":"json"}]}`: "не разобрать", `[{"tool":"xml","Tool":"json"}]`: "не разобрать",
		"[" + strings.Repeat(`{"tool":"json"},`, MaxSteps) + `{"tool":"json"}]`: "до 12", strings.Repeat(" ", MaxStepsBytes) + "[]": "64 КБ",
	} {
		if f := steps(t, "1", list).Fault; f == nil || !strings.Contains(f.Text, say) {
			t.Errorf("%.60s: %+v", list, f)
		}
	}
	big := strings.Repeat("a", MaxText+1)
	zip := base64.StdEncoding.EncodeToString(good(t, Run(context.Background(), Request{Tool: "gzip", File: []byte(big), Opt: map[string]string{}})).File.Data)
	if r := good(t, steps(t, zip, `[{"tool":"gzip","opt":{"mode":"off"}}]`)); !r.Partial || string(r.File.Data) != big || len(r.Text) != MaxText {
		t.Error("большой текст последнего шага отдан не весь", r.Partial, len(r.Text))
	}
	if f := steps(t, zip, `[{"tool":"gzip","opt":{"mode":"off"}},{"tool":"json"}]`).Fault; f == nil || !strings.Contains(f.Text, "Шаг 1") || !strings.Contains(f.Text, "2 МБ") {
		t.Errorf("%+v", f)
	}
	back := `[{"tool":"base64","opt":{"mode":"off"}},{"tool":"json"}]`
	if f := steps(t, "AAEC/w==", back).Fault; f == nil || !strings.Contains(f.Text, "Шаг 1") || !strings.Contains(f.Text, "байты") {
		t.Errorf("%+v", f)
	}
	if f := steps(t, strings.Repeat("a", MaxText-10), `[{"tool":"base64","opt":{"mode":"on"}},{"tool":"text","opt":{"do":"upper"}}]`).Fault; f == nil || !strings.Contains(f.Text, "Шаг 2") {
		t.Errorf("%+v", f)
	}
}

// Ни ошибка, ни пояснение не повторяют вход, промежуточный текст и настройки.
func TestStepsKeepSecrets(t *testing.T) {
	const mark = "MARKERq7"
	b64 := func(s string) string { return base64.StdEncoding.EncodeToString([]byte(s)) }
	bad := []string{mark, `{"` + mark + `":1,"` + mark + `":2}`, `{"a":` + mark, "<" + mark + "><b></" + mark + ">", mark + ": [", mark + ": *" + mark, "a: !!" + mark + " x", "? {" + mark + ": 1}\n: 2", "%zz" + mark, `\x` + mark, "select '" + mark, "/*" + mark, "[1," + mark + "]", "\x00" + mark}
	for id, tool := range stepTools {
		opts := []map[string]string{nil}
		if tool.need != "" {
			opts = nil
			for _, v := range tool.opts[tool.need] {
				opts = append(opts, map[string]string{tool.need: v})
			}
		}
		for _, opt := range opts {
			for _, text := range bad {
				list, _ := json.Marshal([]Step{{"base64", map[string]string{"mode": "off"}}, {id, opt}, {"xml", nil}})
				r := steps(t, b64(text), string(list))
				seen, _ := json.Marshal(struct {
					N []Note
					F *Fault
				}{r.Notes, r.Fault})
				if strings.Contains(string(seen), mark) || strings.Contains(string(seen), b64(text)) {
					t.Errorf("%s %v: %s", id, opt, seen)
				}
			}
		}
	}
}

// Цепочки занимают по одному месту: полный набор одновременных запусков не ждет сам себя.
func TestStepsTogether(t *testing.T) {
	var all sync.WaitGroup
	for range cap(slots) * 4 {
		all.Go(func() {
			if r := steps(t, "a,b", `[{"tool":"base64","opt":{"mode":"on"}},{"tool":"base64","opt":{"mode":"off"}},{"tool":"text","opt":{"do":"upper"}}]`); r.Text != "A,B" {
				t.Errorf("%+v", r.Fault)
			}
		})
	}
	all.Wait()
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if r := Run(ctx, Request{Tool: "steps", Text: "a", Opt: map[string]string{"steps": stepsSample}}); r.Fault == nil {
		t.Error("отмененная цепочка дала результат")
	}
}
