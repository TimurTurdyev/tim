package kit

import (
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"image"
	"image/color"
	"image/gif"
	"image/jpeg"
	"image/png"
	"path"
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
}

func openImage(data []byte) (photo, error) {
	if len(data) == 0 {
		return photo{}, errors.New("выбери картинку: PNG, JPEG, WebP, GIF, BMP или TIFF")
	}
	conf, kind, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil {
		return photo{}, errors.New("это не картинка или формат не поддержан: нужен PNG, JPEG, WebP, GIF, BMP или TIFF")
	}
	if conf.Width <= 0 || conf.Height <= 0 || conf.Width > maxPixels/conf.Height {
		return photo{}, errors.New("картинка больше 20 мегапикселей")
	}
	img, _, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		return photo{}, errors.New("картинка повреждена: до конца не читается")
	}
	p := photo{img: img, kind: kind}
	if kind == "jpeg" {
		p.img = turn(img, orientation(data))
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
			var X, Y int
			switch how {
			case 2:
				X, Y = w-1-x, y
			case 3:
				X, Y = w-1-x, h-1-y
			case 4:
				X, Y = x, h-1-y
			case 5:
				X, Y = y, x
			case 6:
				X, Y = h-1-y, x
			case 7:
				X, Y = h-1-y, w-1-x
			case 8:
				X, Y = y, w-1-x
			}
			copy(out.Pix[out.PixOffset(X, Y):][:4], src.Pix[src.PixOffset(x, y):][:4])
		}
	}
	return out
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

// fit уменьшает до длинной стороны side; 0 и большее значение - не трогать.
func fit(img image.Image, side int, how draw.Scaler) image.Image {
	b := img.Bounds()
	w, h := b.Dx(), b.Dy()
	if side <= 0 || max(w, h) <= side {
		return img
	}
	if w >= h {
		w, h = side, max(1, h*side/w)
	} else {
		w, h = max(1, w*side/h), side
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

func extOf(kind string) string {
	if kind == "jpeg" {
		return "jpg"
	}
	return kind
}

func convertImage(ctx context.Context, q Request) (Result, error) {
	p, err := openImage(q.File)
	if err != nil {
		return Result{}, err
	}
	to := q.Opt["to"]
	if to == "" || to == "same" {
		to = p.kind
	}
	img := fit(p.img, q.num("side", 0, 0, 20000), draw.CatmullRom)
	if ctx.Err() != nil {
		return Result{}, stopped(ctx)
	}
	data, notes, err := encodeImage(ctx, img, to, q.num("quality", 80, 1, 100), q.on("exact"))
	if err != nil {
		return Result{}, err
	}
	if ctx.Err() != nil {
		return Result{}, stopped(ctx)
	}
	made, _, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		return Result{}, errors.New("результат не читается обратно, файл не отдаю")
	}
	before, err := picture("До", p.img, len(q.File))
	if err != nil {
		return Result{}, err
	}
	after, err := picture("После", made, len(data))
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
