package kit

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"encoding/binary"
	"encoding/pem"
	"fmt"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	mrand "math/rand/v2"
	"slices"
	"strings"
	"testing"
	"time"

	"golang.org/x/image/draw"
)

func do(t *testing.T, tool, text, more string, opt ...string) Result {
	t.Helper()
	q := Request{Tool: tool, Text: text, More: more, Opt: map[string]string{}}
	for i := 0; i+1 < len(opt); i += 2 {
		q.Opt[opt[i]] = opt[i+1]
	}
	return Run(context.Background(), q)
}

func good(t *testing.T, r Result) Result {
	t.Helper()
	if r.Fault != nil {
		t.Fatalf("ошибка: %+v", *r.Fault)
	}
	return r
}

func TestThereAndBack(t *testing.T) {
	texts := []string{"", " ", "Привет, мир", "a\tb\r\nв \"кавычках\" \\ и 'так'", "emoji 👩‍👩‍👧 \u2028 \u0000\u001f", "<b title=\"x\">&amp; ё</b>", "100% + 5 = a+b&c=d/?#", "\\u0041 \\n"}
	for _, tool := range []string{"base64", "escape", "html", "url", "gzip"} {
		for _, opt := range [][]string{{}, {"url", "on"}, {"ascii", "on"}, {"all", "on"}} {
			for _, s := range texts {
				there := good(t, do(t, tool, s, "", append([]string{"mode", "on"}, opt...)...))
				back := good(t, do(t, tool, there.Text, "", "mode", "off"))
				got := back.Text
				if back.File != nil && back.File.Data != nil {
					got = string(back.File.Data)
				}
				if got != s {
					t.Errorf("%s %v: %q -> %q -> %q", tool, opt, s, there.Text, got)
				}
			}
		}
	}
}

func TestJSONKeepsWriting(t *testing.T) {
	src := `{"b":90071992547409931,"a":1.10,"e":1E400,"s":"\u0041<&>","list":[],"o":{},"b":[1,[2]]}`
	r := good(t, do(t, "json", src, "", "indent", "none"))
	if r.Text != src || len(r.Notes) != 1 {
		t.Errorf("запись изменилась или повтор ключа не замечен: %s %v", r.Text, r.Notes)
	}
	if r = good(t, do(t, "json", `{"b":1,"a":{"d":1,"c":2}}`, "", "sort", "on", "indent", "none")); r.Text != `{"a":{"c":2,"d":1},"b":1}` {
		t.Error(r.Text)
	}
	f := do(t, "json", "{\n  \"👍\": 1\n  \"b\": 2}", "").Fault
	if f == nil || f.Line != 3 || f.Col != 3 || f.Offset != 14 {
		t.Errorf("место ошибки: %+v", f)
	}
	if f = do(t, "json", strings.Repeat("[", 129)+strings.Repeat("]", 129), "").Fault; f == nil {
		t.Error("глубина не ограничена")
	}
}

// Отступы раздувают два мегабайта до сотен: предел должен сработать до сборки результата.
func TestMarkdownStops(t *testing.T) {
	for _, s := range []string{"[a](", "_a*"} {
		if r := do(t, "markdown", strings.Repeat(s, 100_000), ""); r.Fault == nil || strings.Contains(r.Fault.Text, "5 секунд") {
			t.Errorf("%q: %+v", s, r.Fault)
		}
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := markdown(ctx, Request{Text: "[a](b)"}); err == nil {
		t.Error("после отмены разбор продолжается")
	}
	if r := do(t, "markdown", strings.Repeat("- *a* [b](c)\n", 50_000), ""); r.Fault != nil {
		t.Errorf("обычный длинный список: %v", r.Fault)
	}
}

func TestSmallInputBigOutput(t *testing.T) {
	links := "[x]: " + strings.Repeat("a", 35_000) + "\n\n" + strings.Repeat("[x] ", 1000)
	wide := "[" + strings.Repeat("{},", 3000) + "[1" + strings.Repeat(",1", 999) + "]]"
	for tool, text := range map[string]string{"markdown": links, "table": wide} {
		if r := do(t, tool, text, ""); r.Fault == nil {
			t.Errorf("%s: принято, вышло %d байт", tool, len(r.Text)+len(r.Page))
		}
	}
	if r := do(t, "table", "[{},[]]", ""); r.Fault == nil {
		t.Error("пустая таблица без ошибки")
	}
	if r := do(t, "base64", "AA==", "", "mode", "off"); !r.Partial || !bytes.Equal(r.File.Data, []byte{0}) {
		t.Errorf("двоичные данные выданы за текст: %+v", r)
	}
}

func TestOutputIsBounded(t *testing.T) {
	deep := strings.Repeat("[", 120) + "0" + strings.Repeat(",0", 1_000_000) + strings.Repeat("]", 120)
	sql := "select " + strings.Repeat("(select ", 120) + "0" + strings.Repeat(",0", 1_000_000) + strings.Repeat(")", 120)
	xml := strings.Repeat("<a>", 120) + strings.Repeat("<b/>", 400_000) + strings.Repeat("</a>", 120)
	for name, r := range map[string]func() Result{
		"json": func() Result { return do(t, "json", deep, "", "indent", "4") },
		"yaml": func() Result { return do(t, "yaml", deep, "", "mode", "yaml") },
		"back": func() Result { return do(t, "yaml", deep, "", "mode", "json", "indent", "4") },
		"sql":  func() Result { return do(t, "sql", sql, "", "indent", "4") },
		"xml":  func() Result { return do(t, "xml", xml, "", "indent", "4") },
	} {
		start := time.Now()
		res := r()
		if res.Fault == nil {
			t.Errorf("%s: принято, вышло %d байт", name, len(res.Text))
		} else {
			t.Logf("%s: %s, %v", name, res.Fault.Text, time.Since(start).Round(time.Millisecond))
		}
	}
	v, _, err := parseJSON(`{"a":[1,{"b":[]},[]],"c":{}}`)
	if err != nil {
		t.Fatal(err)
	}
	for _, in := range []string{"", "  ", "\t"} {
		if got := len(v.text(in)); got != v.length(in, 0) {
			t.Errorf("длина с отступом %q: %d, посчитано %d", in, got, v.length(in, 0))
		}
	}
}

func TestYAML(t *testing.T) {
	src := `{"yes":"no","n":"012","date":"2026-12-23","num":"1e3","null":"null","t":"~","empty":"","big":123456789012345678901234567890,"f":1.10,"e":1e5,"ok":true,"nil":null,"text":"a\nb\n","lead":"  x\ny","tail":"x \n\n","hash":"a # b","colon":"a: b","merge":"<<","list":[],"o":{},"deep":[[1,[2]],{"k":[{}]}],"ctl":"\u0001\u0085\u2028","emoji":"👍"}`
	y := good(t, do(t, "yaml", src, "", "mode", "yaml"))
	back := good(t, do(t, "yaml", y.Text, "", "mode", "json", "indent", "none"))
	want := good(t, do(t, "json", src, "", "indent", "none")).Text
	want = strings.NewReplacer(`\u0085`, "\u0085").Replace(want)
	if back.Text != want {
		t.Errorf("не сошлось:\n%s\n%s\nчерез\n%s", want, back.Text, y.Text)
	}
	for in, want := range map[string]string{
		"a: 0x1F\nb: 0o17\nc: 1_000\nd: +5\ne: .5\nf: 1.\ng: -.5e3":          `{"a":31,"b":15,"c":1000,"d":5,"e":0.5,"f":1,"g":-0.5e3}`,
		"base: &b {x: 1, y: 2}\nmine:\n  <<: *b\n  y: 3":                     `{"base":{"x":1,"y":2},"mine":{"y":3,"x":1}}`,
		"a: 2026-12-23\n1: one\ntrue: yes":                                   `{"a":"2026-12-23","1":"one","true":"yes"}`,
		"---\na: 1\n---\n- b":                                                `[{"a":1},["b"]]`,
		"s: |\n  one\n  two\nt: >\n  one\n  two\nu: 'it''s'\nv: \"\\u0041\"": `{"s":"one\ntwo\n","t":"one two\n","u":"it's","v":"A"}`,
	} {
		if r := good(t, do(t, "yaml", in, "", "mode", "json", "indent", "none")); r.Text != want {
			t.Errorf("%s\n получено %s\n нужно %s", in, r.Text, want)
		}
	}
	bomb := "a: &a [x,x,x,x,x,x,x,x,x,x]\n"
	for c := 'b'; c < 'k'; c++ {
		p := string(c - 1)
		bomb += string(c) + ": &" + string(c) + " [" + strings.Repeat("*"+p+",", 9) + "*" + p + "]\n"
	}
	for _, bad := range []string{bomb, "a: .inf", "a: 1\na: 2", "a:\n\t- b", "[a, b", "? [a]\n: b", "a: *no"} {
		if r := do(t, "yaml", bad, "", "mode", "json"); r.Fault == nil {
			t.Errorf("принято: %.40q -> %.80s", bad, r.Text)
		}
	}
	if r := do(t, "yaml", `{"a":"\ud800"}`, "", "mode", "yaml"); r.Fault == nil {
		t.Error("половина символа тихо заменена")
	}
}

func TestTable(t *testing.T) {
	r := good(t, do(t, "table", `[{"a":"x,\"y\"\nz","b":1.10},{"c":null,"a":"=1+1"},[1]]`, ""))
	if want := "a,b,c,колонка 1\n\"x,\"\"y\"\"\nz\",1.10,,\n=1+1,,,\n,,,1\n"; r.Text != want || len(r.Notes) != 2 {
		t.Errorf("%q %v", r.Text, r.Notes)
	}
}

func TestDiffRestoresBoth(t *testing.T) {
	rnd := mrand.New(mrand.NewPCG(1, 2))
	for range 3000 {
		make := func() []string {
			out := []string{}
			for range rnd.IntN(12) {
				out = append(out, string(rune('a'+rnd.IntN(5))))
			}
			return out
		}
		a, b := make(), make()
		edits, err := diff(context.Background(), a, b)
		if err != nil {
			t.Fatal(err)
		}
		var got []string
		at, to := 0, 0
		for _, e := range edits {
			if !slices.Equal(a[at:e.a0], b[to:e.b0]) {
				t.Fatalf("%v %v: %v", a, b, edits)
			}
			got = append(append(got, a[at:e.a0]...), b[e.b0:e.b1]...)
			at, to = e.a1, e.b1
		}
		if got = append(got, a[at:]...); !slices.Equal(got, b) {
			t.Fatalf("%v %v: %v -> %v", a, b, edits, got)
		}
	}
	r := good(t, do(t, "diff", "a\nпорт 80\nc", "a\nпорт 90\nc\nd"))
	if r.Text != "--- было\n+++ стало\n@@ -1,3 +1,4 @@\n a\n-порт 80\n+порт 90\n c\n+d\n" {
		t.Error(r.Text)
	}
	x, y := "", ""
	for i := range 40_000 {
		x += string(rune('a'+i%26)) + "\n"
		y += string(rune('a'+i*7%26)) + "\n"
	}
	start := time.Now()
	good(t, do(t, "diff", x, y))
	t.Log("80 тысяч непохожих строк:", time.Since(start).Round(time.Millisecond))
}

func TestSQL(t *testing.T) {
	src := "select a, count(*) c, f(x, y) from t left outer join u on t.id=u.id and u.k = 'a;--b' where x between 1 and 2 and y in (select id from z where q is not null) or z='it''s' group by a order by c desc limit 5, 10; update t set a = 1, b=2 where id = $1 -- конец"
	want := `SELECT a,
  COUNT(*) c,
  f(x, y)
FROM t
LEFT OUTER JOIN u ON t.id = u.id AND u.k = 'a;--b'
WHERE x BETWEEN 1 AND 2
  AND y IN (
    SELECT id
    FROM z
    WHERE q IS NOT NULL
  )
  OR z = 'it''s'
GROUP BY a
ORDER BY c DESC
LIMIT 5, 10;

UPDATE t
SET a = 1,
  b = 2
WHERE id = $1 -- конец`
	if r := good(t, do(t, "sql", src, "")); r.Text != strings.Replace(want, "COUNT", "count", 1) {
		t.Error(r.Text)
	}
	for dialect, list := range map[string][]string{
		"postgres": {`select data->>'k', '{1}'::int[], E'a\'b', $fn$ select 'x' $fn$ from "T" where a @> b -- x` + "\nand c", "insert into t(a,b) values (1,-2),(3,4) on conflict (a) do update set b = excluded.b returning *"},
		"mysql":    {"select `a`, 'it\\'s' from t # заметка\nwhere a=-5", "insert into t values (1) on duplicate key update a=1"},
		"mssql":    {"select top 5 [my col], N'x' from [dbo].[t] where @id = 1"},
		"any":      {"with a as (select 1) select * from a union all select case when x then 1 else 2 end from b /* в\nдве */ where t.from = 1", "select 'a' || b, x - 1, x-1, -1 from t;;"},
	} {
		for _, s := range list {
			for _, indent := range []string{"2", "none"} {
				r := good(t, do(t, "sql", s, "", "dialect", dialect, "indent", indent))
				if again := good(t, do(t, "sql", r.Text, "", "dialect", dialect, "indent", indent)); again.Text != r.Text {
					t.Errorf("второй проход меняет:\n%s\n---\n%s", r.Text, again.Text)
				}
			}
		}
	}
	if f := do(t, "sql", "select 'abc", "").Fault; f == nil || f.Col != 8 {
		t.Errorf("%+v", f)
	}
}

func TestXML(t *testing.T) {
	src := `<?xml version="1.0" encoding="windows-1251"?><!DOCTYPE a [<!ENTITY x ">">]><a k="1>2"><!-- c --><b>текст <i>и</i> еще</b> <c/><d> </d><e><![CDATA[<x>]]></e><f xml:space="preserve"> <g/> </f></a>`
	want := "<?xml version=\"1.0\" encoding=\"windows-1251\"?>\n<!DOCTYPE a [<!ENTITY x \">\">]>\n<a k=\"1>2\">\n  <!-- c -->\n  <b>текст <i>и</i> еще</b>\n  <c/>\n  <d> </d>\n  <e><![CDATA[<x>]]></e>\n  <f xml:space=\"preserve\"> <g/> </f>\n</a>"
	r := good(t, do(t, "xml", src, ""))
	if r.Text != want {
		t.Error(r.Text)
	}
	if r = good(t, do(t, "xml", r.Text, "", "indent", "none")); r.Text != strings.Replace(src, "</b> <c/>", "</b><c/>", 1) {
		t.Error(r.Text)
	}
	for _, bad := range []string{"<a><b></a>", "<a/><b/>", "<a>&file;</a>", "x<a/>", "<a b=1/>", "<a>"} {
		if r := do(t, "xml", bad, ""); r.Fault == nil {
			t.Errorf("принято: %s", bad)
		}
	}
}

func TestSchema(t *testing.T) {
	schema := `<xs:schema xmlns:xs="http://www.w3.org/2001/XMLSchema"><xs:element name="a"><xs:complexType><xs:sequence><xs:element name="n" type="xs:decimal"/></xs:sequence></xs:complexType></xs:element></xs:schema>`
	if r := good(t, do(t, "xsd", "<a><n>1.5</n></a>", schema)); r.Notes[0].Level != "ok" {
		t.Error(r)
	}
	if r := good(t, do(t, "xsd", "<a>\n<n>x</n></a>", schema)); r.Notes[0].Level != "bad" || r.Table.Rows[0][0] != "2" {
		t.Error(r)
	}
	for _, loc := range []string{"http://127.0.0.1:1/x.xsd", "/etc/hosts", "../../secret.xsd", "file:///etc/hosts"} {
		r := do(t, "xsd", "<a/>", `<xs:schema xmlns:xs="http://www.w3.org/2001/XMLSchema"><xs:include schemaLocation="`+loc+`"/><xs:element name="a"/></xs:schema>`)
		if r.Fault == nil && r.Notes[0].Level != "warn" {
			t.Errorf("%s: о ссылке не сказано: %+v", loc, r)
		}
	}
}

func TestJWT(t *testing.T) {
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	private := string(pem.EncodeToMemory(&pem.Block{Type: "RSA PRIVATE KEY", Bytes: x509.MarshalPKCS1PrivateKey(key)}))
	der, _ := x509.MarshalPKIXPublicKey(&key.PublicKey)
	public := string(pem.EncodeToMemory(&pem.Block{Type: "PUBLIC KEY", Bytes: der}))
	level := func(token, key string) string { return good(t, do(t, "jwt", token, key)).Notes[0].Level }

	hs := good(t, do(t, "jwt", `{"id":90071992547409931}`, "secret", "mode", "make", "alg", "HS256"))
	if !strings.Contains(good(t, do(t, "jwt", hs.Text, "secret")).Text, "90071992547409931") {
		t.Error("большое число потеряло точность")
	}
	rs := good(t, do(t, "jwt", `{"sub":"x"}`, private, "mode", "make", "alg", "RS256")).Text
	// Открытый ключ RSA, взятый как секрет HMAC, - известная подмена алгоритма.
	fake := good(t, do(t, "jwt", `{"sub":"x"}`, "k", "mode", "make", "alg", "HS256")).Text
	for name, c := range map[string][3]string{
		"верный секрет": {hs.Text, "secret", "ok"}, "чужой секрет": {hs.Text, "other", "bad"}, "без ключа": {hs.Text, "", "warn"},
		"испорчен": {hs.Text[:len(hs.Text)-4] + "AAAA", "secret", "bad"}, "rsa": {rs, public, "ok"}, "rsa и секрет": {rs, "secret", "bad"},
		"подмена": {fake, public, "bad"}, "none": {"eyJhbGciOiJub25lIn0.e30.", "secret", "bad"},
	} {
		if got := level(c[0], c[1]); got != c[2] {
			t.Errorf("%s: %s вместо %s", name, got, c[2])
		}
	}
}

func TestPath(t *testing.T) {
	doc := `{"z":[{"n":90071992547409931,"q":2},{"n":1.10,"q":1}],"a":{"n":"x"}}`
	for expr, want := range map[string]string{"$.z[*].n": `[90071992547409931,1.10]`, "$..n": `[90071992547409931,1.10,"x"]`, "$.z[?@.q > 1].q": `[2]`, "$.нет": `[]`, "$['a']['n']": `["x"]`,
		"$.z[::-1].q": `[1,2]`, "$.z[1,0,1].q": `[1,2,1]`, "$.*": `[[{"n":90071992547409931,"q":2},{"n":1.10,"q":1}],{"n":"x"}]`, "$.z[-1:].q": `[1]`} {
		if r := good(t, do(t, "jsonpath", doc, expr, "indent", "none")); r.Text != want {
			t.Errorf("%s: %s", expr, r.Text)
		}
	}
	if f := do(t, "jsonpath", doc, "$.z[").Fault; f == nil || !f.More {
		t.Errorf("%+v", f)
	}
}

func TestRegex(t *testing.T) {
	r := good(t, do(t, "regex", "👍 a1 b22", `(?<l>[a-z])(\d+)`))
	if r.Text != "a1\nb22\n" || r.Table.Rows[1][0] != "6" || !slices.Contains(r.Table.Rows[1], "22") {
		t.Errorf("%+v", r.Table)
	}
	whole := ""
	for _, s := range r.Marks {
		whole += s.Text
	}
	if whole != "👍 a1 b22" {
		t.Errorf("текст изменился: %q", whole)
	}
	start := time.Now()
	if r := do(t, "regex", strings.Repeat("a", 60)+"!", `(a+)+$`); r.Fault == nil || time.Since(start) > 4*time.Second {
		t.Error("зависшее выражение не остановлено", time.Since(start))
	}
	good(t, do(t, "regex", strings.Repeat("a", maxRegex), strings.Repeat("(", 50)+".*"+strings.Repeat(")", 50)))
}

func TestKnownSums(t *testing.T) {
	r := good(t, do(t, "hash", "hello", "", "want", " 5D41402ABC4B2A76B9719D911017C592 "))
	if r.Facts[0].Level != "ok" || r.Facts[4].Value != "3610a686" || !strings.HasPrefix(r.Facts[2].Value, "2cf24dba5fb0a30e") {
		t.Errorf("%+v", r.Facts)
	}
	r = good(t, do(t, "hash", "what do ya want for nothing?", "", "key", "Jefe"))
	if r.Facts[2].Value != "5bdcc146bf60754e6a042426089575c75a003f089d2739839dec58b964ec3843" {
		t.Error("HMAC не сошелся с RFC 4231")
	}
}

func TestNumbers(t *testing.T) {
	for in, want := range map[[2]string]string{{"0xff", "auto"}: "255", {"0b11", "16"}: "2833", {"-0b101", "auto"}: "-5", {"1 000_000", "auto"}: "1000000", {"777", "8"}: "511"} {
		if r := good(t, do(t, "number", in[0], "", "base", in[1])); r.Facts[0].Value != want {
			t.Errorf("%v: %s", in, r.Facts[0].Value)
		}
	}
	for _, bad := range []string{"", "--5", "1.5", "0xzz", "+-1"} {
		if r := do(t, "number", bad, "", "base", "auto"); r.Fault == nil {
			t.Errorf("принято %q: %v", bad, r.Facts)
		}
	}
}

func TestGzipBomb(t *testing.T) {
	r := Run(context.Background(), Request{Tool: "gzip", File: make([]byte, MaxFile), Opt: map[string]string{"mode": "on"}})
	bomb := r.File.Data
	r = Run(context.Background(), Request{Tool: "gzip", File: slices.Concat(bomb, bomb, bomb), Opt: map[string]string{"mode": "off"}})
	if r.Fault == nil {
		t.Error("распаковано больше предела")
	}
}

func TestQR(t *testing.T) {
	made := good(t, do(t, "qr", "Привет, https://example.com/меню 👍", "", "mode", "on"))
	r := good(t, Run(context.Background(), Request{Tool: "qr", File: made.File.Data, Opt: map[string]string{"mode": "off"}}))
	if r.Text != "Привет, https://example.com/меню 👍" {
		t.Error(r.Text)
	}
}

func TestPhotoIsTurned(t *testing.T) {
	src := image.NewRGBA(image.Rect(0, 0, 32, 16))
	for i := range src.Pix {
		src.Pix[i] = 255
	}
	for y := range 8 {
		for x := range 8 {
			src.Set(x, y, color.RGBA{255, 0, 0, 255})
		}
	}
	var b bytes.Buffer
	_ = jpeg.Encode(&b, src, &jpeg.Options{Quality: 100})
	tiff := []byte("MM\x00*\x00\x00\x00\x08\x00\x01\x01\x12\x00\x03\x00\x00\x00\x01\x00\x06\x00\x00\x00\x00\x00\x00")
	app := binary.BigEndian.AppendUint16([]byte{0xff, 0xe1}, uint16(len(tiff)+8))
	data := slices.Concat(b.Bytes()[:2], app, []byte("Exif\x00\x00"), tiff, b.Bytes()[2:])
	r := good(t, Run(context.Background(), Request{Tool: "image", File: data, Name: "../фото.jpg", Opt: map[string]string{"to": "png"}}))
	img, err := png.Decode(bytes.NewReader(r.File.Data))
	if err != nil || img.Bounds().Dx() != 16 || img.Bounds().Dy() != 32 {
		t.Fatal("размер после поворота", err)
	}
	if red, green, _, _ := img.At(12, 3).RGBA(); red < 0xc000 || green > 0x4000 {
		t.Error("красный угол не там")
	}
	if r.File.Name != "фото-new.png" {
		t.Error(r.File.Name)
	}
}

func TestCertificate(t *testing.T) {
	s, err := Sample("cert")
	if err != nil {
		t.Fatal(err)
	}
	r := good(t, do(t, "cert", s, ""))
	if !slices.ContainsFunc(r.Facts, func(f Fact) bool { return f.Key == "Имена" && f.Value == "shop.example.com, www.example.com" }) {
		t.Errorf("%+v", r.Facts)
	}
}

// Плоскости JPEG поворачиваются и уменьшаются сами по себе: сверка с обычным путем через RGB.
func TestPlanesMatchRGB(t *testing.T) {
	near := func(name string, a, b image.Image) {
		t.Helper()
		if a.Bounds() != b.Bounds() {
			t.Fatalf("%s: размер %v вместо %v", name, a.Bounds(), b.Bounds())
		}
		for y := range a.Bounds().Dy() {
			for x := range a.Bounds().Dx() {
				p, q := color.NRGBAModel.Convert(a.At(x, y)).(color.NRGBA), color.NRGBAModel.Convert(b.At(x, y)).(color.NRGBA)
				for _, d := range []int{int(p.R) - int(q.R), int(p.G) - int(q.G), int(p.B) - int(q.B)} {
					if d < -8 || d > 8 {
						t.Fatalf("%s: точка %d,%d: %v вместо %v", name, x, y, p, q)
					}
				}
			}
		}
	}
	for _, ratio := range []image.YCbCrSubsampleRatio{image.YCbCrSubsampleRatio444, image.YCbCrSubsampleRatio422, image.YCbCrSubsampleRatio420, image.YCbCrSubsampleRatio440, image.YCbCrSubsampleRatio411, image.YCbCrSubsampleRatio410} {
		src := image.NewYCbCr(image.Rect(0, 0, 161, 95), ratio)
		for y := range 95 {
			for x := range 161 {
				src.Y[src.YOffset(x, y)] = uint8(40 + x)
				src.Cb[src.COffset(x, y)], src.Cr[src.COffset(x, y)] = uint8(90+y/2), uint8(100+x/4)
			}
		}
		for how := 1; how <= 8; how++ {
			near(fmt.Sprint(ratio, " поворот ", how), upright(src, how), turn(src, how))
		}
		small, err := shrink(context.Background(), src, 60)
		if err != nil {
			t.Fatal(err)
		}
		near(fmt.Sprint(ratio, " меньше"), small, fit(nrgba(src), 60, draw.CatmullRom))
	}
}

// Регрессия: выбранный алгоритм сверялся с суммами всех остальных.
func TestHashChecksOnlyChosen(t *testing.T) {
	const md5abc = "900150983cd24fb0d6963f7d28e17f72"
	for algo, level := range map[string]string{"sha256": "bad", "md5": "ok", "all": "ok", "": "ok"} {
		if r := good(t, do(t, "hash", "abc", "", "algo", algo, "want", md5abc)); r.Notes[0].Level != level {
			t.Errorf("%q: %+v", algo, r.Notes)
		}
	}
}

func TestHTMLReturnsBytes(t *testing.T) {
	src := "\u0080\u0091\u009f\u00a0<b>\r\n\u20ac&amp;\U0001f389"
	r := good(t, do(t, "html", src, "", "mode", "on", "all", "on"))
	if back := good(t, do(t, "html", r.Text, "", "mode", "off")); back.Text != src {
		t.Errorf("%q вместо %q", back.Text, src)
	}
}

// Соседние и пустые совпадения остаются отдельными, а исходный текст собирается из кусков без потерь.
func TestRegexBounds(t *testing.T) {
	for _, c := range []struct{ text, expr, first, want string }{
		{"hello", `\D{0,1}`, "on", "[h]ello"},
		{"hello", `\D{0,1}`, "", "[h][e][l][l][o][]"},
		{"hello42", `\D{0,1}`, "", "[h][e][l][l][o][]4[]2[]"},
		{"hello42", `\D{0,1}`, "on", "[h]ello42"},
		{"a\nb", `\D{0,1}`, "", "[a][\n][b][]"},
		{"👍я", `\D{0,1}`, "", "[👍][я][]"},
		{"42", `\D{0,1}`, "on", "[]42"},
		{"42", `\D+`, "", "42"},
	} {
		r := good(t, do(t, "regex", c.text, c.expr, "first", c.first))
		got, n := "", 0
		for _, s := range r.Marks {
			if s.On {
				got, n = got+"["+s.Text+"]", n+1
			} else {
				got += s.Text
			}
		}
		if got != c.want || n > 0 && len(r.Table.Rows) != n {
			t.Errorf("%q first=%q: %s", c.text, c.first, got)
		}
	}
	r := good(t, do(t, "regex", strings.Repeat("a", maxMatches+5), "a"))
	if len(r.Table.Rows) != maxMatches || r.Marks[len(r.Marks)-1].Text != "aaaaa" {
		t.Errorf("ограничение: %d строк", len(r.Table.Rows))
	}
}

func TestPlainRepeat(t *testing.T) {
	for in, want := range map[string]string{
		`\D{,3}`: "3", `A{,3}`: "3", `(a|b){,12}?`: "12", `[a-z]{,2}`: "2", `[]{,2}]{,4}`: "4", `[^]{,2}]{,4}`: "4", `[a-z-[aeiou]]{,5}`: "5", `\\{,3}`: "3", `\[{,3}`: "3",
		`\D{0,3}`: "", `a{3}`: "", `a{3,}`: "", `a{,}`: "", `a\{,3}`: "", `[{,3}]`: "", `[^{,3}]`: "", `[\]{,3}]`: "", `[a-z-[{,3}]]`: "", ``: "", `[{,3}`: "", `a{,x}`: "",
		`a(?# {,3})`: "", `a(?# x)b{,3}`: "3", `(?x)a # {,3}`: "", "(?i-m)a # {,3}": "3", "(?ix-m:a # {,3}\nb{,4})": "4",
	} {
		if got := plainRepeat(in, false); got != want {
			t.Errorf("%s: %q, нужно %q", in, got, want)
		}
	}
	if plainRepeat("a # {,3}\nb", true) != "" || plainRepeat("a # x\nb{,3}", true) != "3" {
		t.Error("комментарий при флаге x")
	}
	for _, whole := range []bool{false, true} {
		r := good(t, Run(context.Background(), Request{Tool: "regex", Text: "hello x{,3}", More: `x{,3}`, Opt: map[string]string{}, Whole: whole}))
		if r.Text != "x{,3}\n" || strings.Contains(joined(r.Notes), "{0,3}") == whole {
			t.Errorf("%v %q %v", whole, r.Text, r.Notes)
		}
	}
}

func joined(list []Note) string {
	var b strings.Builder
	for _, n := range list {
		b.WriteString(n.Text + "\n")
	}
	return b.String()
}
