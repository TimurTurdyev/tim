package kit

import (
	"bytes"
	"context"
	"image"
	"image/jpeg"
	"image/png"
	"math/rand/v2"
	"slices"
	"strings"
	"testing"
	"time"
)

func noisy(b []byte, seed uint64) {
	r := rand.New(rand.NewPCG(seed, 1))
	for i := range b {
		b[i] = uint8(r.Uint32())
	}
}

// Полосы дают те же точки, что полный поворот и перекраска, при любом повороте и записи цвета.
func TestVisionOnFly(t *testing.T) {
	size := image.Rect(0, 0, 131, 77)
	gray, rgb := image.NewGray(size), image.NewRGBA(size)
	noisy(gray.Pix, 1)
	noisy(rgb.Pix, 2)
	for i := 3; i < len(rgb.Pix); i += 4 {
		rgb.Pix[i] = 255
	}
	list := []image.Image{gray, rgb}
	for _, ratio := range []image.YCbCrSubsampleRatio{image.YCbCrSubsampleRatio444, image.YCbCrSubsampleRatio422, image.YCbCrSubsampleRatio420, image.YCbCrSubsampleRatio440} {
		m := image.NewYCbCr(size, ratio)
		noisy(m.Y, 3)
		noisy(m.Cb, 4)
		noisy(m.Cr, 5)
		list = append(list, m)
	}
	for n, src := range list {
		for how := 1; how <= 8; how++ {
			m := &visions[(n+how)%len(visions)].m
			want := seen(nrgba(turn(src, how)), *m)
			got := newOnFly(context.Background(), src, how, m)
			if got.Bounds() != want.Rect {
				t.Fatal(n, how, got.Bounds(), want.Rect)
			}
			var b bytes.Buffer
			if err := png.Encode(&b, got); err != nil {
				t.Fatal(err)
			}
			back, err := png.Decode(&b)
			if err != nil || !bytes.Equal(nrgba(back).Pix, want.Pix) {
				t.Error("точки не совпали: вид", n, "поворот", how, err)
			}
			// JPEG читает квадратами, а не строками.
			var one, two bytes.Buffer
			_, _ = jpeg.Encode(&one, got, nil), jpeg.Encode(&two, want, nil)
			if !bytes.Equal(one.Bytes(), two.Bytes()) {
				t.Error("JPEG не совпал: вид", n, "поворот", how)
			}
		}
	}
}

func TestVisionSave(t *testing.T) {
	run := func(file []byte, opt ...string) Result {
		// Свой срок: с -race на слабой машине обычных 20 секунд не хватает.
		q := Request{Tool: "vision", File: file, Opt: map[string]string{"do": "save"}, Time: 3 * time.Minute}
		for i := 0; i < len(opt); i += 2 {
			q.Opt[opt[i]] = opt[i+1]
		}
		return Run(context.Background(), q)
	}
	size := func(r Result) string {
		c, kind, err := image.DecodeConfig(bytes.NewReader(good(t, r).File.Data))
		if err != nil {
			t.Fatal(err)
		}
		return strings.Join([]string{kind, itoa(c.Width), itoa(c.Height)}, " ")
	}
	soft := image.NewNRGBA(image.Rect(0, 0, 40, 30))
	noisy(soft.Pix, 6)
	before := slices.Clone(soft.Pix)
	var b bytes.Buffer
	_ = png.Encode(&b, soft)
	r := run(b.Bytes(), "kind", "tritan")
	back, err := png.Decode(bytes.NewReader(good(t, r).File.Data))
	if err != nil || !bytes.Equal(nrgba(back).Pix, seen(&image.NRGBA{Pix: before, Stride: soft.Stride, Rect: soft.Rect}, visions[2].m).Pix) {
		t.Error("PNG с прозрачностью изменился", err)
	}
	if r.File.Name != "vision-tritan.png" || len(r.Shots) != 0 {
		t.Error(r.File.Name, len(r.Shots))
	}
	if r := good(t, run(b.Bytes(), "do", "")); r.File != nil || len(r.Shots) != 5 || r.Shots[4].Width != 40 {
		t.Error("просмотр готовит файл или показывает не все варианты")
	}
	// Шум не сжимается: PNG выходит больше предела, а JPEG и уменьшение - нет.
	hard := image.NewYCbCr(image.Rect(0, 0, 3600, 3600), image.YCbCrSubsampleRatio420)
	noisy(hard.Y, 7)
	noisy(hard.Cb, 8)
	noisy(hard.Cr, 9)
	b.Reset()
	_ = jpeg.Encode(&b, hard, &jpeg.Options{Quality: 60})
	if f := run(b.Bytes()).Fault; f == nil || !f.Large || !strings.Contains(f.Text, "3600 x 3600") {
		t.Errorf("%+v", f)
	}
	if got := size(run(b.Bytes(), "side", "1920")); got != "png 1920 1920" {
		t.Error(got)
	}
	if got := size(run(b.Bytes(), "to", "jpeg")); got != "jpeg 3600 3600" {
		t.Error(got)
	}
}
