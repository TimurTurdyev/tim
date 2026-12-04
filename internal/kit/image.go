package kit

import (
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/gif"
	"image/jpeg"
	"image/png"
	"path"
	"runtime"
	"runtime/debug"
	"strings"

	"github.com/deepteams/webp"
	"golang.org/x/image/bmp"
	"golang.org/x/image/draw"
	"golang.org/x/image/tiff"
)

const (
	maxPreview = 1400
	maxGIF     = 10_000_000 // подбор 256 цветов на большей картинке не укладывается в срок
)

// photo: раскрытая картинка и то, что при пересохранении теряется.
type photo struct {
	img   image.Image
	kind  string
	notes []Note
	turn  int // поворот из EXIF, который еще не сделан
}

// openImage: картинка до 20 мегапикселей, уже повернутая.
func openImage(ctx context.Context, data []byte) (photo, error) {
	p, err := readPhoto(ctx, data, false)
	if err == nil {
		p.img, p.turn = turn(p.img, p.turn), 1
	}
	return p, err
}

func readPhoto(ctx context.Context, data []byte, photos bool) (photo, error) {
	if len(data) == 0 {
		return photo{}, errors.New("выбери картинку: PNG, JPEG, WebP, GIF, BMP или TIFF")
	}
	conf, kind, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil {
		return photo{}, errors.New("это не картинка или формат не поддержан: нужен PNG, JPEG, WebP, GIF, BMP или TIFF")
	}
	if err := roomFor(data, kind, conf.Width, conf.Height, photos); err != nil {
		return photo{}, err
	}
	if kind != "jpeg" && len(data) > MaxFile {
		return photo{}, errors.New("файл больше 16 МБ: до 32 МБ бывает только JPEG")
	}
	img, err := decodeStream(ctx, data)
	if ctx.Err() != nil {
		return photo{}, stopped(ctx)
	}
	if err != nil {
		return photo{}, errors.New("картинка повреждена: до конца не читается")
	}
	p := photo{img: img, kind: kind, turn: 1}
	if kind == "jpeg" {
		p.turn = orientation(data)
	}
	if moving(kind, data) {
		p.notes = append(p.notes, note("warn", "Картинка движется: берется только первый кадр"))
	}
	if bytes.Contains(data[:min(len(data), 1<<20)], []byte("ICC_PROFILE")) || bytes.Contains(data[:min(len(data), 1<<20)], []byte("iCCP")) || bytes.Contains(data[:min(len(data), 64)], []byte("ICCP")) {
		p.notes = append(p.notes, note("warn", "В файле есть цветовой профиль, он не переносится: яркие цвета могут немного измениться"))
	}
	return p, nil
}

func moving(kind string, data []byte) bool {
	switch kind {
	case "gif":
		return frames(data) > 1
	case "webp":
		f, err := webp.GetFeatures(bytes.NewReader(data))
		return err == nil && f.HasAnimation
	case "png":
		return bytes.Contains(data[:min(len(data), 4096)], []byte("acTL"))
	}
	return false
}

// frames считает кадры GIF по блокам, не раскрывая их.
func frames(b []byte) int {
	if len(b) < 13 {
		return 0
	}
	i, n := 13, 0
	if b[10]&0x80 != 0 {
		i += 3 << (b[10]&7 + 1)
	}
	blocks := func() {
		for i < len(b) && b[i] != 0 {
			i += int(b[i]) + 1
		}
		i++
	}
	for i < len(b) {
		switch b[i] {
		case 0x21:
			i += 2
			blocks()
		case 0x2c:
			n++
			if i+9 >= len(b) {
				return n
			}
			table := b[i+9]
			i += 10
			if table&0x80 != 0 {
				i += 3 << (table&7 + 1)
			}
			i++
			blocks()
		default:
			return n
		}
	}
	return n
}

// orientation: тег 0x0112 из EXIF; 1 - как есть.
func orientation(b []byte) int {
	for i := 2; i+4 <= len(b) && b[i] == 0xff && b[i+1] != 0xda; {
		size := int(binary.BigEndian.Uint16(b[i+2:]))
		if i+2+size > len(b) || size < 2 {
			return 1
		}
		seg := b[i+4 : i+2+size]
		i += 2 + size
		if b[i-size-1] != 0xe1 || !bytes.HasPrefix(seg, []byte("Exif\x00\x00")) || len(seg) < 14 {
			continue
		}
		t := seg[6:]
		var order binary.ByteOrder = binary.BigEndian
		if t[0] == 'I' {
			order = binary.LittleEndian
		}
		at := int(order.Uint32(t[4:]))
		if at < 8 || at+2 > len(t) {
			return 1
		}
		for k := range int(order.Uint16(t[at:])) {
			e := at + 2 + k*12
			if e+12 > len(t) {
				return 1
			}
			if order.Uint16(t[e:]) == 0x0112 {
				if v := int(order.Uint16(t[e+8:])); v >= 1 && v <= 8 {
					return v
				}
				return 1
			}
		}
		return 1
	}
	return 1
}

func turn(img image.Image, how int) image.Image {
	if how == 1 {
		return img
	}
	src := nrgba(img)
	w, h := src.Rect.Dx(), src.Rect.Dy()
	size := image.Rect(0, 0, w, h)
	if how >= 5 {
		size = image.Rect(0, 0, h, w)
	}
	out := image.NewNRGBA(size)
	for y := range h {
		for x := range w {
			X, Y := place(how, x, y, w, h)
			copy(out.Pix[out.PixOffset(X, Y):][:4], src.Pix[src.PixOffset(x, y):][:4])
		}
	}
	return out
}

// place: куда встает точка при повороте how.
func place(how, x, y, w, h int) (int, int) {
	switch how {
	case 2:
		return w - 1 - x, y
	case 3:
		return w - 1 - x, h - 1 - y
	case 4:
		return x, h - 1 - y
	case 5:
		return y, x
	case 6:
		return h - 1 - y, x
	case 7:
		return h - 1 - y, w - 1 - x
	case 8:
		return y, w - 1 - x
	}
	return x, y
}

func nrgba(img image.Image) *image.NRGBA {
	b := img.Bounds()
	if m, ok := img.(*image.NRGBA); ok && b.Min == (image.Point{}) {
		return m
	}
	out := image.NewNRGBA(image.Rect(0, 0, b.Dx(), b.Dy()))
	draw.Draw(out, out.Rect, img, b.Min, draw.Src)
	return out
}

func fitted(w, h, side int) (int, int) {
	switch {
	case side <= 0 || max(w, h) <= side:
		return w, h
	case w >= h:
		return side, max(1, h*side/w)
	}
	return max(1, w*side/h), side
}

// fit уменьшает до длинной стороны side; 0 и большее значение - не трогать.
func fit(img image.Image, side int, how draw.Scaler) image.Image {
	b := img.Bounds()
	w, h := fitted(b.Dx(), b.Dy(), side)
	if w == b.Dx() && h == b.Dy() {
		return img
	}
	out := image.NewNRGBA(image.Rect(0, 0, w, h))
	how.Scale(out, out.Rect, img, b, draw.Src, nil)
	return out
}

func opaque(img image.Image) bool {
	o, ok := img.(interface{ Opaque() bool })
	return ok && o.Opaque()
}

func picture(title string, img image.Image, size int) (Picture, error) {
	var b bytes.Buffer
	small := fit(img, maxPreview, draw.ApproxBiLinear)
	if err := (&png.Encoder{CompressionLevel: png.BestSpeed}).Encode(&b, small); err != nil {
		return Picture{}, errors.New("превью не собралось")
	}
	s := img.Bounds()
	return Picture{Title: title, Width: s.Dx(), Height: s.Dy(), Size: size, PNG: b.Bytes()}, nil
}

func encodeImage(ctx context.Context, img image.Image, to string, quality int, exact bool) ([]byte, []Note, error) {
	b := capped{ctx: ctx}
	var notes []Note
	var err error
	switch to {
	case "jpeg":
		if !opaque(img) {
			s := img.Bounds()
			flat := image.NewRGBA(image.Rect(0, 0, s.Dx(), s.Dy()))
			draw.Draw(flat, flat.Rect, image.NewUniform(color.White), image.Point{}, draw.Src)
			draw.Draw(flat, flat.Rect, img, s.Min, draw.Over)
			img = flat
			notes = append(notes, note("warn", "JPEG не хранит прозрачность: под нее положен белый фон"))
		}
		err = jpeg.Encode(&b, img, &jpeg.Options{Quality: quality})
	case "webp":
		o := webp.DefaultOptions()
		o.Quality, o.Lossless, o.Exact = float32(quality), exact, exact
		if s := img.Bounds(); s.Dx()*s.Dy() > 4_000_000 {
			o.Method = 1
		}
		err = webp.Encode(&b, img, o)
	case "png":
		level := png.BestCompression
		if s := img.Bounds(); s.Dx()*s.Dy() > 4_000_000 {
			level = png.DefaultCompression
		}
		err = (&png.Encoder{CompressionLevel: level}).Encode(&b, img)
	case "gif":
		if s := img.Bounds(); s.Dx()*s.Dy() > maxGIF {
			return nil, nil, errors.New("GIF собирается до 10 мегапикселей: уменьши длинную сторону")
		}
		notes = append(notes, note("warn", "В GIF не больше 256 цветов: плавные переходы станут зернистыми"))
		err = gif.Encode(&b, img, nil)
	case "bmp":
		err = bmp.Encode(&b, img)
	case "tiff":
		err = tiff.Encode(&b, img, &tiff.Options{Compression: tiff.Deflate, Predictor: true})
	default:
		return nil, nil, errors.New("такого формата нет")
	}
	if b.full {
		return nil, nil, errors.New("файл вышел бы больше 32 МБ: уменьши длинную сторону или выбери JPEG или WebP")
	}
	if ctx.Err() != nil {
		return nil, nil, stopped(ctx)
	}
	if err != nil {
		return nil, nil, errors.New("картинка не сохранилась в этом формате")
	}
	return b.Bytes(), notes, nil
}

func kindName(kind string) string {
	if kind == "webp" {
		return "WebP"
	}
	return strings.ToUpper(kind)
}

func extOf(kind string) string {
	if kind == "jpeg" {
		return "jpg"
	}
	return kind
}

func convertImage(ctx context.Context, q Request) (Result, error) {
	big := bigPhoto(q.File)
	if big {
		select {
		case heavy <- struct{}{}:
		case <-ctx.Done():
			return Result{}, stopped(ctx)
		}
		defer func() {
			debug.FreeOSMemory() // окно живет долго, и сотни мегабайт за ним остаться не должны
			<-heavy
		}()
	}
	p, err := readPhoto(ctx, q.File, true)
	if err != nil {
		return Result{}, err
	}
	if m, ok := p.img.(*image.RGBA); ok && big {
		p.img = planar(m)
	}
	to := q.Opt["to"]
	if to == "" || to == "same" {
		to = p.kind
	}
	if s := p.img.Bounds(); big && to != "jpeg" {
		w, h := fitted(s.Dx(), s.Dy(), q.num("side", 0, 0, 20000))
		if w > maxPixels/h {
			return Result{}, &Fault{Offset: -1, Large: true, Text: fmt.Sprintf("снимок %s: такой размер сохраняется только в JPEG. "+
				"Выбери JPEG или уменьши длинную сторону, например до 1920", megapixels(w, h))}
		}
	}
	before, err := shot("До", p.img, p.turn, len(q.File), q.Whole)
	if err != nil {
		return Result{}, err
	}
	img, err := resize(ctx, p.img, q.num("side", 0, 0, 20000))
	if err != nil {
		return Result{}, err
	}
	p.img = nil
	img = upright(img, p.turn)
	if big {
		runtime.GC()
	}
	data, notes, err := encodeImage(ctx, img, to, q.num("quality", 80, 1, 100), q.on("exact"))
	if err != nil {
		return Result{}, err
	}
	img = nil
	made, err := decodeStream(ctx, data)
	if ctx.Err() != nil {
		return Result{}, stopped(ctx)
	}
	if err != nil {
		return Result{}, errors.New("результат не читается обратно, файл не отдаю")
	}
	after, err := shot("После", made, 1, len(data), q.Whole)
	if err != nil {
		return Result{}, err
	}
	name := strings.TrimSuffix(path.Base(strings.ReplaceAll(q.Name, "\\", "/")), path.Ext(q.Name))
	if name == "" || name == "." {
		name = "image"
	}
	return Result{Shots: []Picture{before, after}, Notes: append(p.notes, notes...), File: &File{Name: name + "-new." + extOf(to), Data: data},
		Facts: []Fact{{Key: "Было", Value: strings.ToUpper(p.kind)}, {Key: "Стало", Value: strings.ToUpper(to)}}}, nil
}

// bigPhoto: снимок, которому нужны свой срок и своя очередь.
func bigPhoto(data []byte) bool {
	conf, kind, err := image.DecodeConfig(bytes.NewReader(data))
	return err == nil && kind == "jpeg" && conf.Height > 0 && conf.Width > maxPixels/conf.Height
}

func resize(ctx context.Context, img image.Image, side int) (image.Image, error) {
	s := img.Bounds()
	if w, h := fitted(s.Dx(), s.Dy(), side); w == s.Dx() && h == s.Dy() {
		return img, nil
	}
	switch img.(type) {
	case *image.YCbCr, *image.Gray:
		return shrink(ctx, img, side)
	}
	img = fit(img, side, draw.CatmullRom)
	if ctx.Err() != nil {
		return nil, stopped(ctx)
	}
	return img, nil
}

// shot: превью картинки, еще не повернутой; bare - только размеры.
func shot(title string, img image.Image, how, size int, bare bool) (Picture, error) {
	s := img.Bounds()
	p := Picture{Title: title, Size: size}
	if !bare {
		var err error
		if p, err = picture(title, turn(fit(img, maxPreview, draw.ApproxBiLinear), how), size); err != nil {
			return p, err
		}
	}
	p.Width, p.Height = s.Dx(), s.Dy()
	if how >= 5 {
		p.Width, p.Height = p.Height, p.Width
	}
	return p, nil
}
