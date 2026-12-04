package kit

import (
	"context"
	"image"
	"math"

	"golang.org/x/image/draw"
)

const visionPreview = 800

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

func seen(src *image.NRGBA, m [9]float64) *image.NRGBA {
	out := image.NewNRGBA(src.Rect)
	put := func(v float64) uint8 { return toByte[int(max(0, min(v, 1))*4095+0.5)] }
	for i := 0; i+3 < len(src.Pix); i += 4 {
		r, g, b := toLine[src.Pix[i]], toLine[src.Pix[i+1]], toLine[src.Pix[i+2]]
		out.Pix[i] = put(m[0]*r + m[1]*g + m[2]*b)
		out.Pix[i+1] = put(m[3]*r + m[4]*g + m[5]*b)
		out.Pix[i+2] = put(m[6]*r + m[7]*g + m[8]*b)
		out.Pix[i+3] = src.Pix[i+3]
	}
	return out
}

func simulateVision(ctx context.Context, q Request) (Result, error) {
	p, err := openImage(ctx, q.File)
	if err != nil {
		return Result{}, err
	}
	small := nrgba(fit(p.img, visionPreview, smooth))
	first, err := picture("Оригинал", small, 0)
	if err != nil {
		return Result{}, err
	}
	r := Result{Shots: []Picture{first}, Notes: p.notes}
	chosen := visions[0]
	for _, v := range visions {
		shot, err := picture(v.title, seen(small, v.m), 0)
		if err != nil || ctx.Err() != nil {
			return Result{}, stopped(ctx)
		}
		r.Shots = append(r.Shots, shot)
		if v.id == q.Opt["kind"] {
			chosen = v
		}
	}
	data, _, err := encodeImage(ctx, seen(nrgba(p.img), chosen.m), "png", 0, false)
	if err != nil {
		return Result{}, err
	}
	r.File = &File{Name: "vision-" + chosen.id + ".png", Data: data}
	return r, nil
}
