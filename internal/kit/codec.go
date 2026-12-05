package kit

import (
	"bytes"
	"compress/gzip"
	"context"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"html"
	"image"
	"image/color"
	"io"
	"net/url"
	"strings"
	"unicode/utf8"

	"github.com/makiuchi-d/gozxing"
	"github.com/makiuchi-d/gozxing/qrcode"
	"golang.org/x/net/idna"
	"rsc.io/qr"

	"github.com/TimurTurdyev/tim/internal/conv"
)

// bytesResult: текст показываем, остальное отдаем файлом, а не портим заменой символов.
func bytesResult(b []byte, name string) Result {
	if utf8.Valid(b) && bytes.IndexByte(b, 0) < 0 {
		return Result{Text: string(b), File: &File{Name: name + ".txt"}}
	}
	return Result{File: &File{Name: name + ".bin", Data: b}, Text: hex.Dump(b[:min(len(b), 512)]), Partial: true,
		Notes: []Note{note("warn", "Внутри не текст, а %d байт данных: показано начало, целиком - в файле", len(b))}}
}

func convertBase64(ctx context.Context, q Request) (Result, error) {
	in := q.File
	if in == nil {
		in = []byte(q.Text)
	}
	if q.Opt["mode"] == "off" {
		b, err := decode64(string(in))
		if err != nil {
			return Result{}, err
		}
		return bytesResult(b, "decoded"), nil
	}
	enc := base64.StdEncoding
	if q.on("url") {
		enc = base64.RawURLEncoding
	}
	return Result{Text: enc.EncodeToString(in), File: &File{Name: "base64.txt"}}, nil
}

func decode64(s string) ([]byte, error) {
	b, err := conv.Base64Decode(s)
	if err == nil {
		return b, nil
	}
	for i, r := range s {
		if !(r < 0x80 && (isWord(byte(r)) || strings.ContainsRune("+/=- \t\r\n", r))) {
			return nil, at(s, i, "такого символа в Base64 не бывает")
		}
	}
	return nil, errors.New("Base64 не разобрать: не хватает символов или смешаны два алфавита")
}

func convertImageText(ctx context.Context, q Request) (Result, error) {
	if q.Opt["mode"] != "off" {
		p, err := openImage(ctx, q.File)
		if err != nil {
			return Result{}, err
		}
		s := base64.StdEncoding.EncodeToString(q.File)
		if q.on("uri") {
			s = "data:image/" + p.kind + ";base64," + s
		}
		shot, err := picture("Картинка", p.img, len(q.File))
		return Result{Text: s, Shots: []Picture{shot}, File: &File{Name: "image-base64.txt"}}, err
	}
	s := strings.TrimSpace(q.Text)
	if q.File != nil {
		s = strings.TrimSpace(string(q.File))
	}
	if strings.HasPrefix(s, "data:") {
		head, body, ok := strings.Cut(s, ",")
		if !ok || !strings.HasSuffix(head, ";base64") {
			return Result{}, errors.New("после data: нужна приставка вида image/png;base64,")
		}
		s = body
	}
	b, err := decode64(s)
	if err != nil {
		return Result{}, err
	}
	p, err := openImage(ctx, b)
	if err != nil {
		return Result{}, err
	}
	shot, err := picture("Картинка", p.img, len(b))
	return Result{Shots: []Picture{shot}, File: &File{Name: "image." + extOf(p.kind), Data: b}, Facts: []Fact{{Key: "Формат", Value: strings.ToUpper(p.kind)}}}, err
}

func convertHTML(_ context.Context, q Request) (Result, error) {
	if q.Opt["mode"] == "off" {
		return Result{Text: html.UnescapeString(q.Text), File: &File{Name: "text.txt"}}, nil
	}
	s := html.EscapeString(q.Text)
	if q.on("all") {
		var b strings.Builder
		for _, r := range s {
			// Коды 128-159 при разборе HTML становятся другими знаками, поэтому остаются сами собой.
			if r < 0xa0 {
				b.WriteRune(r)
			} else {
				fmt.Fprintf(&b, "&#%d;", r)
			}
		}
		s = b.String()
	}
	return Result{Text: s, File: &File{Name: "text.html"}}, nil
}

func handleURL(_ context.Context, q Request) (Result, error) {
	switch q.Opt["mode"] {
	case "on":
		return Result{Text: strings.ReplaceAll(url.QueryEscape(q.Text), "+", "%20")}, nil
	case "off":
		s := q.Text
		if q.on("plus") {
			s = strings.ReplaceAll(s, "+", " ")
		}
		out, err := url.PathUnescape(s)
		if err != nil {
			for i := 0; i < len(s); i++ {
				if s[i] == '%' && (i+2 >= len(s) || strings.IndexByte("0123456789abcdefABCDEF", s[i+1]) < 0 || strings.IndexByte("0123456789abcdefABCDEF", s[i+2]) < 0) {
					return Result{}, at(q.Text, i, "после % нужны две шестнадцатеричные цифры")
				}
			}
			return Result{}, err
		}
		return bytesResult([]byte(out), "decoded"), nil
	}
	s := strings.TrimSpace(q.Text)
	u, err := url.Parse(s)
	if err != nil {
		return Result{}, errors.New("адрес не разобрать: проверь порт, скобки и знаки %")
	}
	var r Result
	add := func(group, k, v string) {
		if v != "" {
			r.Facts = append(r.Facts, Fact{Key: k, Value: v, Group: group})
		}
	}
	clean := func(s string) string {
		if v, err := url.PathUnescape(s); err == nil && utf8.ValidString(v) {
			return v
		}
		return s
	}
	add("", "Схема", u.Scheme)
	add("", "Узел", u.Hostname())
	if name, err := idna.Punycode.ToUnicode(u.Hostname()); err == nil && name != u.Hostname() {
		add("", "Узел по-человечески", name)
	}
	add("", "Порт", u.Port())
	if u.User != nil {
		add("", "Пользователь", u.User.Username())
		pass, _ := u.User.Password()
		add("", "Пароль", pass)
	}
	add("", "Путь", clean(u.EscapedPath()))
	add("", "Данные", u.Opaque)
	add("", "Якорь", u.Fragment)
	for part := range strings.SplitSeq(u.RawQuery, "&") {
		if part == "" {
			continue
		}
		k, v, has := strings.Cut(part, "=")
		if v = clean(strings.ReplaceAll(v, "+", " ")); v == "" {
			v = "(пусто)"
			if !has {
				v = "(без значения)"
			}
		}
		add("Параметры", clean(strings.ReplaceAll(k, "+", " ")), v)
	}
	if len(r.Facts) == 0 {
		return Result{}, errors.New("это не адрес")
	}
	if u.Scheme == "" {
		r.Notes = append(r.Notes, note("info", "Без https:// это путь, а не полный адрес"))
	}
	return r, nil
}

func handleGzip(ctx context.Context, q Request) (Result, error) {
	in := q.File
	if q.Opt["mode"] != "off" {
		if in == nil {
			in = []byte(q.Text)
		}
		var b bytes.Buffer
		w, _ := gzip.NewWriterLevel(&b, gzip.BestCompression)
		_, _ = w.Write(in)
		_ = w.Close()
		name := "data.gz"
		if q.Name != "" {
			name = base(q.Name) + ".gz"
		}
		r := Result{File: &File{Name: name, Data: b.Bytes()}, Facts: weights(len(in), b.Len())}
		if q.File == nil {
			r.Text = base64.StdEncoding.EncodeToString(b.Bytes())
			r.Notes = []Note{note("info", "На экране сжатые данные в Base64, в файле - сам архив .gz")}
		}
		return r, nil
	}
	if in == nil || len(in) > 0 && in[0] != 0x1f { // в файле может лежать и Base64
		b, err := decode64(q.Text + string(in))
		if err != nil && in != nil {
			return Result{}, errors.New("в файле не GZIP и не Base64 от него")
		}
		if err != nil {
			return Result{}, err
		}
		in = b
	}
	g, err := gzip.NewReader(bytes.NewReader(in))
	if err != nil {
		return Result{}, errors.New("это не GZIP")
	}
	out, err := io.ReadAll(io.LimitReader(g, maxOut+1))
	if len(out) > maxOut {
		return Result{}, errors.New("после распаковки больше 32 МБ: дальше не распаковываю")
	}
	if err != nil {
		return Result{}, errors.New("архив поврежден или обрезан: контрольная сумма не сошлась")
	}
	r := bytesResult(out, "unpacked")
	if q.Name != "" {
		r.File = &File{Name: strings.TrimSuffix(base(q.Name), ".gz"), Data: out}
	}
	r.Facts = weights(len(in), len(out))
	if len(r.Text) > MaxText {
		r.File.Data, r.Partial = out, true
		r.Text = strings.ToValidUTF8(r.Text[:MaxText], "")
		r.Notes = append(r.Notes, note("warn", "Показаны первые 2 МБ, целиком - в файле"))
	}
	return r, nil
}

func base(name string) string {
	return name[strings.LastIndexAny(name, `/\`)+1:]
}

func weights(was, now int) []Fact {
	f := []Fact{{Key: "Было", Value: plural(was, "байт", "байта", "байт")}, {Key: "Стало", Value: plural(now, "байт", "байта", "байт")}}
	if was > 0 {
		f[1].Value += strings.Replace(fmt.Sprintf(", %+.1f%%", (float64(now)/float64(was)-1)*100), ".", ",", 1)
	}
	return f
}

func handleQR(ctx context.Context, q Request) (Result, error) {
	if q.Opt["mode"] == "off" {
		p, err := openImage(ctx, q.File)
		if err != nil {
			return Result{}, err
		}
		img := fit(p.img, 1600, smooth)
		bmp, err := gozxing.NewBinaryBitmapFromImage(img)
		if err != nil {
			return Result{}, errors.New("картинка не читается")
		}
		got, err := qrcode.NewQRCodeReader().Decode(bmp, map[gozxing.DecodeHintType]any{gozxing.DecodeHintType_TRY_HARDER: true})
		if err != nil {
			return Result{}, errors.New("QR-код не найден: нужна ровная и четкая картинка, где код виден целиком")
		}
		shot, err := picture("Картинка", p.img, len(q.File))
		return Result{Text: got.GetText(), Shots: []Picture{shot}, File: &File{Name: "qr.txt"}}, err
	}
	level := map[string]qr.Level{"L": qr.L, "M": qr.M, "Q": qr.Q, "H": qr.H}[q.Opt["level"]]
	if q.Opt["level"] == "" {
		level = qr.M
	}
	code, err := qr.Encode(q.Text, level)
	if err != nil {
		return Result{}, errors.New("столько текста в QR-код не помещается: сократи его или уменьши запас на помехи")
	}
	const quiet = 4 // поле вокруг кода, без него часть камер код не видит
	side := code.Size + 2*quiet
	scale := max(1, q.num("size", 512, 128, 2048)/side)
	img := image.NewPaletted(image.Rect(0, 0, side*scale, side*scale), color.Palette{color.White, color.Black})
	for y := range side * scale {
		for x := range side * scale {
			if code.Black(x/scale-quiet, y/scale-quiet) {
				img.SetColorIndex(x, y, 1)
			}
		}
	}
	data, _, err := encodeImage(ctx, img, "png", 0, false)
	if err != nil {
		return Result{}, err
	}
	shot, err := picture("QR-код", img, len(data))
	return Result{Shots: []Picture{shot}, File: &File{Name: "qr.png", Data: data}}, err
}
