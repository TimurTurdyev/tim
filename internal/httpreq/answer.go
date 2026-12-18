package httpreq

import (
	"bytes"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"mime"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"golang.org/x/text/encoding/htmlindex"

	"github.com/TimurTurdyev/tim/internal/kit"
)

const (
	snapshotSchema = "tim.response/1"
	maxSnapshot    = 2*MaxAnswer + 1<<20
	hexShown       = 256
	bom            = "\ufeff"
)

// Виды тела ответа.
const (
	KindNone   = "none"   // тела нет и быть не должно
	KindEmpty  = "empty"  // тело пустое
	KindText   = "text"   // читается как текст
	KindBinary = "binary" // байты
)

// Reading: тело ответа для чтения.
type Reading struct {
	Kind    string `json:"kind"`
	Text    string `json:"text,omitempty"` // у байтов - начало в шестнадцатеричном виде
	JSON    bool   `json:"json,omitempty"`
	Type    string `json:"type,omitempty"`
	Charset string `json:"charset,omitempty"` // из какой кодировки переведено
}

// snapshot: ответ в файле. Тело - текстом, если это UTF-8, иначе в base64: байты возвращаются те же.
type snapshot struct {
	Schema  string      `json:"schema"`
	At      time.Time   `json:"at"`
	Method  string      `json:"method"`
	Status  int         `json:"status"`
	Reason  string      `json:"reason,omitempty"`
	Whole   bool        `json:"complete"`
	Took    int64       `json:"took_ms"`
	Headers [][2]string `json:"headers"`
	HasBody bool        `json:"has_body"`
	Text    *string     `json:"text,omitempty"`
	Base64  *string     `json:"base64,omitempty"`
}

// Value: первое значение заголовка.
func (r *Response) Value(name string) string {
	for _, h := range r.Headers {
		if strings.EqualFold(h.Name, name) {
			return h.Value
		}
	}
	return ""
}

func (r *Response) Read() Reading {
	kind, params, _ := mime.ParseMediaType(r.Value("Content-Type"))
	out := Reading{Kind: KindText, Type: kind}
	switch {
	case !r.HasBody:
		out.Kind = KindNone
		return out
	case len(r.Body) == 0:
		out.Kind = KindEmpty
		return out
	}
	body := r.Body
	if name := strings.ToLower(params["charset"]); r.Packed == "" && name != "" && name != "utf-8" && name != "utf8" && name != "us-ascii" {
		if enc, err := htmlindex.Get(name); err == nil {
			if plain, err := enc.NewDecoder().Bytes(body); err == nil {
				body, out.Charset = plain, name
			}
		}
	}
	if !r.Whole() {
		body = wholeRunes(body)
	}
	if r.Packed != "" || !readable(body) {
		out.Kind, out.Charset = KindBinary, ""
		out.Text = hex.Dump(r.Body[:min(hexShown, len(r.Body))])
		return out
	}
	out.Text = string(body)
	out.JSON = r.Whole() && len(body) <= kit.MaxText && looksJSON(body) && kit.CheckJSON(strings.TrimPrefix(out.Text, bom)) == nil
	return out
}

// Pretty: JSON с отступами.
func (r Reading) Pretty() (string, error) {
	if !r.JSON {
		return "", errors.New("это не JSON")
	}
	return kit.PrettyJSON(strings.TrimPrefix(r.Text, bom))
}

func looksJSON(b []byte) bool {
	b = bytes.TrimLeft(bytes.TrimPrefix(b, []byte(bom)), " \t\r\n")
	return len(b) > 0 && bytes.IndexByte([]byte("{[\"-0123456789tfn"), b[0]) >= 0
}

// wholeRunes отрезает недописанный знак в конце оборванного текста.
func wholeRunes(b []byte) []byte {
	for n := 0; n < utf8.UTFMax && len(b) > n; n++ {
		if part := b[len(b)-n-1:]; utf8.RuneStart(part[0]) {
			if !utf8.FullRune(part) {
				return b[:len(b)-n-1]
			}
			return b
		}
	}
	return b
}

func readable(b []byte) bool { return utf8.Valid(b) && bytes.IndexByte(b, 0) < 0 }

// FileName: имя для сохраненного тела; у неполного это видно по имени.
func (r *Response) FileName() string {
	kind, _, _ := mime.ParseMediaType(r.Value("Content-Type"))
	ext := map[string]string{"application/json": ".json", "text/html": ".html", "text/plain": ".txt", "text/csv": ".csv", "application/xml": ".xml",
		"text/xml": ".xml", "image/png": ".png", "image/jpeg": ".jpg", "image/webp": ".webp", "image/svg+xml": ".svg", "application/pdf": ".pdf", "application/zip": ".zip"}[kind]
	switch {
	case r.Packed != "", ext == "" && !readable(r.Body):
		ext = ".bin"
	case strings.HasSuffix(kind, "+json"):
		ext = ".json"
	case ext == "":
		ext = ".txt"
	}
	if !r.Whole() {
		return "response-part" + ext
	}
	return "response" + ext
}

// Snapshot: ответ файлом, чтобы сравнить его потом.
func (r *Response) Snapshot() ([]byte, error) {
	s := snapshot{Schema: snapshotSchema, At: r.At, Method: r.Method, Status: r.Status, Reason: r.Reason, Whole: r.Whole(), Took: r.Took,
		HasBody: r.HasBody, Headers: [][2]string{}}
	for _, h := range r.Headers {
		s.Headers = append(s.Headers, [2]string{h.Name, h.Value})
	}
	if text := string(r.Body); utf8.Valid(r.Body) && plainEnough(text) {
		s.Text = &text
	} else {
		text = base64.StdEncoding.EncodeToString(r.Body)
		s.Base64 = &text
	}
	var b bytes.Buffer
	e := json.NewEncoder(&b)
	e.SetEscapeHTML(false)
	e.SetIndent("", "  ")
	err := e.Encode(s)
	return b.Bytes(), err
}

// plainEnough: в JSON текст выйдет не длиннее base64. Иначе снимок большого ответа не влез бы в свой же предел.
func plainEnough(s string) bool {
	extra := 0
	for _, r := range s {
		switch {
		case r == '"' || r == '\\' || r == '\n' || r == '\t' || r == '\r':
			extra++
		case r < ' ' || r == '\u2028' || r == '\u2029':
			extra += 5
		}
	}
	return extra <= len(s)/3
}

// ReadSnapshot читает файл, записанный Snapshot.
func ReadSnapshot(data []byte) (*Response, error) {
	odd := errors.New("это не сохраненный ответ tim: нужен файл из --snapshot или кнопки \"Снимок\"")
	var s snapshot
	if len(data) > maxSnapshot || kit.StrictJSON(data, &s) != nil || s.Schema != snapshotSchema || (s.Text == nil) == (s.Base64 == nil) {
		return nil, odd
	}
	r := &Response{Method: s.Method, At: s.At, Status: s.Status, Reason: s.Reason, Took: s.Took, HasBody: s.HasBody, Headers: []Field{}}
	for _, h := range s.Headers {
		r.Headers = append(r.Headers, Field{Name: h[0], Value: h[1], Secret: SecretName(h[0])})
	}
	if s.Text != nil {
		r.Body = []byte(*s.Text)
	} else {
		b, err := base64.StdEncoding.DecodeString(*s.Base64)
		if err != nil {
			return nil, odd
		}
		r.Body = b
	}
	if !s.Whole {
		r.Broken = "Снимок неполного ответа"
	}
	return r, nil
}

// Printable: чужой текст для терминала. Переносы и табуляция остаются, управляющие символы видны как точки.
func Printable(s string) string {
	return strings.Map(func(r rune) rune {
		if r != '\n' && r != '\t' && (unicode.IsControl(r) || unicode.Is(unicode.Bidi_Control, r) || r == utf8.RuneError) {
			if r == '\r' {
				return -1
			}
			return '.'
		}
		return r
	}, s)
}
