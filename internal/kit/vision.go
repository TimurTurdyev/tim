package kit

import (
	"context"
	"errors"
	"fmt"
	"image"
	"image/color"
	"math"
	"runtime"

	"golang.org/x/image/draw"
)

const (
	visionPreview = 800
	visionQuality = 90
	bandRows      = 64 // кратно 16: столько строк за раз берет запись JPEG
)

// Матрицы Machado, Oliveira и Fernandes (2009) для полной потери одного вида колбочек, в линейных RGB.
var (
	visions = []struct {
		id, title string
		m         [9]float64
	}{
		{"protan", "Протанопия: не видно красного", [9]float64{0.152286, 1.052583, -0.204868, 0.114503, 0.786281, 0.099216, -0.003882, -0.048116, 1.051998}},
		{"deutan", "Дейтеранопия: не видно зеленого", [9]float64{0.367322, 0.860646, -0.227968, 0.280085, 0.672501, 0.047413, -0.011820, 0.042940, 0.968881}},
		{"tritan", "Тританопия: не видно синего", [9]float64{1.255528, -0.076749, -0.178779, -0.078411, 0.930809, 0.147602, 0.004733, 0.691367, 0.303900}},
		{"gray", "Ахроматопсия: только яркость", [9]float64{0.2126, 0.7152, 0.0722, 0.2126, 0.7152, 0.0722, 0.2126, 0.7152, 0.0722}},
	}
	smooth = draw.ApproxBiLinear
	toLine = func() (t [256]float64) {
		for i := range t {
			if v := float64(i) / 255; v <= 0.04045 {
				t[i] = v / 12.92
			} else {
				t[i] = math.Pow((v+0.055)/1.055, 2.4)
			}
		}
		return t
	}()
	toByte = func() (t [4096]uint8) {
		for i := range t {
			v := float64(i) / 4095
			if v <= 0.0031308 {
				v *= 12.92
			} else {
				v = 1.055*math.Pow(v, 1/2.4) - 0.055
			}
			t[i] = uint8(v*255 + 0.5)
		}
		return t
	}()
)

func tone(v float64) uint8 { return toByte[int(max(0, min(v, 1))*4095+0.5)] }

func recolor(m *[9]float64, r8, g8, b8 uint8) (r, g, b uint8) {
	x, y, z := toLine[r8], toLine[g8], toLine[b8]
	return tone(m[0]*x + m[1]*y + m[2]*z), tone(m[3]*x + m[4]*y + m[5]*z), tone(m[6]*x + m[7]*y + m[8]*z)
}

func seen(src *image.NRGBA, m [9]float64) *image.NRGBA {
	out := image.NewNRGBA(src.Rect)
	seeInto(out, src, &m)
	return out
}

// seeInto: out и src могут быть одной картинкой.
func seeInto(out, src *image.NRGBA, m *[9]float64) {
	for i := 0; i+3 < len(src.Pix); i += 4 {
		out.Pix[i], out.Pix[i+1], out.Pix[i+2] = recolor(m, src.Pix[i], src.Pix[i+1], src.Pix[i+2])
		out.Pix[i+3] = src.Pix[i+3]
	}
}

// simulateVision показывает все варианты уменьшенными. Полный размер готовится отдельно и только для выбранного:
// по "Сохранить" в окне и всегда в команде.
func simulateVision(ctx context.Context, q Request) (Result, error) {
	big := bigPhoto(q.File)
	leave, err := alone(ctx, big)
	if err != nil {
		return Result{}, err
	}
	defer leave()
	p, err := readPhoto(ctx, q.File, true)
	if err != nil {
		return Result{}, err
	}
	if q.Whole || q.Opt["do"] == "save" {
		return saveVision(ctx, q, p, big)
	}
	small := nrgba(turn(fit(p.img, visionPreview, smooth), p.turn))
	first, err := picture("Оригинал", small, 0)
	if err != nil {
		return Result{}, err
	}
	s := p.img.Bounds()
	if first.Width, first.Height = s.Dx(), s.Dy(); p.turn >= 5 {
		first.Width, first.Height = s.Dy(), s.Dx()
	}
	p.img = nil
	r := Result{Shots: []Picture{first}, Notes: p.notes}
	for _, v := range visions {
		shot, err := picture(v.title, seen(small, v.m), 0)
		if ctx.Err() != nil {
			return Result{}, stopped(ctx)
		}
		if err != nil {
			return Result{}, err
		}
		shot.Width, shot.Height = first.Width, first.Height
		r.Shots = append(r.Shots, shot)
	}
	return r, nil
}

func saveVision(ctx context.Context, q Request, p photo, big bool) (Result, error) {
	chosen, to := visions[0], q.Opt["to"]
	for _, v := range visions {
		if v.id == q.Opt["kind"] {
			chosen = v
		}
	}
	if to != "jpeg" {
		to = "png"
	}
	img, err := resize(ctx, p.img, q.num("side", 0, 0, 20000))
	if err != nil {
		return Result{}, err
	}
	p.img = nil
	if big {
		runtime.GC()
	}
	if o := newOnFly(ctx, img, p.turn, &chosen.m); o != nil && p.kind == "jpeg" {
		img = o
	} else {
		n := nrgba(turn(img, p.turn))
		seeInto(n, n, &chosen.m)
		img = n
	}
	s := img.Bounds()
	data, notes, err := encodeImage(ctx, img, to, visionQuality, false)
	if errors.Is(err, errHeavy) {
		return Result{}, &Fault{Offset: -1, Large: true, Text: fmt.Sprintf("%s %d x %d вышел бы больше 32 МБ", kindName(to), s.Dx(), s.Dy())}
	}
	if err != nil {
		return Result{}, err
	}
	return Result{File: &File{Name: "vision-" + chosen.id + "." + extOf(to), Data: data}, Notes: append(p.notes, notes...),
		Facts: []Fact{{Key: "Размер", Value: fmt.Sprintf("%d x %d", s.Dx(), s.Dy())}}}, nil
}

// onFly: повернутый и перекрашенный снимок, который считается полосами по мере записи в файл.
type onFly struct {
	ctx        context.Context
	src        image.Image
	m          *[9]float64
	back, w, h int // back - обратный поворот; w и h - уже повернутые
	from, to   int // какие строки лежат в band
	band       []uint8
	now        color.RGBA
}

// newOnFly: nil, если такую запись цвета быстрее раскрыть целиком.
func newOnFly(ctx context.Context, src image.Image, how int, m *[9]float64) *onFly {
	switch src.(type) {
	case *image.YCbCr, *image.Gray, *image.RGBA:
	default:
		return nil
	}
	b := src.Bounds()
	o := &onFly{ctx: ctx, src: src, m: m, back: how, w: b.Dx(), h: b.Dy()}
	switch how {
	case 6:
		o.back = 8
	case 8:
		o.back = 6
	}
	if how >= 5 {
		o.w, o.h = o.h, o.w
	}
	o.band = make([]uint8, 3*o.w*min(bandRows, o.h))
	return o
}

func (o *onFly) ColorModel() color.Model { return color.RGBAModel }
func (o *onFly) Bounds() image.Rectangle { return image.Rect(0, 0, o.w, o.h) }
func (o *onFly) Opaque() bool            { return true }

// At отдает указатель на одно и то же место: цвет на каждую точку не выделяется.
func (o *onFly) At(x, y int) color.Color {
	if y < o.from || y >= o.to {
		o.fill(y - y%bandRows)
	}
	i := 3 * ((y-o.from)*o.w + x)
	o.now = color.RGBA{o.band[i], o.band[i+1], o.band[i+2], 255}
	return &o.now
}

func (o *onFly) fill(from int) {
	o.from, o.to = from, min(from+bandRows, o.h)
	if o.ctx.Err() != nil {
		return // запись остановится на ближайшем куске файла
	}
	step := func(X, Y int) {
		x, y := place(o.back, X, Y, o.w, o.h)
		var r, g, b uint8
		switch m := o.src.(type) {
		case *image.YCbCr:
			c := m.COffset(x, y)
			r, g, b = color.YCbCrToRGB(m.Y[y*m.YStride+x], m.Cb[c], m.Cr[c])
		case *image.Gray:
			r = m.Pix[y*m.Stride+x]
			g, b = r, r
		case *image.RGBA:
			p := m.Pix[y*m.Stride+4*x:]
			r, g, b = p[0], p[1], p[2]
		}
		i := 3 * ((Y-from)*o.w + X)
		o.band[i], o.band[i+1], o.band[i+2] = recolor(o.m, r, g, b)
	}
	if o.back >= 5 { // строка исходника стала столбцом: идем вдоль нее
		for X := range o.w {
			for Y := from; Y < o.to; Y++ {
				step(X, Y)
			}
		}
		return
	}
	for Y := from; Y < o.to; Y++ {
		for X := range o.w {
			step(X, Y)
		}
	}
}
