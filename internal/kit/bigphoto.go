package kit

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"image"
	"image/color"
	"io"
	"math"
	"runtime/debug"
)

const (
	MaxPhoto   = 32 << 20 // файл JPEG для сжатия картинки
	maxJPEG    = 64_000_000
	maxDecoded = 768 << 20
)

// heavy: большие снимки раскрываются по одному, иначе память складывается.
var heavy = make(chan struct{}, 1)

// alone занимает очередь больших снимков; leave возвращает место и память.
func alone(ctx context.Context, big bool) (leave func(), err error) {
	if !big {
		return func() {}, nil
	}
	select {
	case heavy <- struct{}{}:
	case <-ctx.Done():
		return nil, stopped(ctx)
	}
	return func() {
		debug.FreeOSMemory() // окно живет долго, и сотни мегабайт за ним остаться не должны
		<-heavy
	}, nil
}

// FileLimit: предел файла у инструмента.
func FileLimit(tool string) int {
	if tool == "image" || tool == "vision" {
		return MaxPhoto
	}
	return MaxFile
}

// stream обрывает разбор картинки, как только операцию остановили.
type stream struct {
	ctx context.Context
	r   io.Reader
}

func (s stream) Read(p []byte) (int, error) {
	if s.ctx.Err() != nil {
		return 0, stopped(s.ctx)
	}
	return s.r.Read(p)
}

func megapixels(w, h int) string {
	tenths := (w*h + 50_000) / 100_000
	return fmt.Sprintf("%d x %d, %d,%d Мп", w, h, tenths/10, tenths%10)
}

// roomFor: влезет ли картинка в пределы; JPEG раскрывается экономно, поэтому ему можно больше.
func roomFor(data []byte, kind string, w, h int, photo bool) error {
	if w <= 0 || h <= 0 {
		return errors.New("у картинки нет размера")
	}
	if w <= maxPixels/h {
		return nil
	}
	if !photo {
		return fmt.Errorf("картинка слишком большая: %s, а предел здесь 20 Мп. Уменьши ее в \"Сжать картинку\"", megapixels(w, h))
	}
	if kind != "jpeg" {
		return fmt.Errorf("картинка слишком большая: %s, а предел для %s 20 Мп. Сохрани ее как JPEG - до 64 Мп - или уменьши там, где она открывается", megapixels(w, h), kindName(kind))
	}
	if w > maxJPEG/h {
		return fmt.Errorf("снимок слишком большой: %s, а предел для JPEG 64 Мп. Уменьши его там, где он открывается", megapixels(w, h))
	}
	if cost, ok := jpegCost(data, w, h); !ok || cost > maxDecoded {
		return fmt.Errorf("снимок %s записан так, что не поместится в память. Пересохрани его обычным RGB JPEG, не прогрессивным", megapixels(w, h))
	}
	return nil
}

// jpegCost: сколько байт займет раскрытый JPEG. Прогрессивный держит в памяти еще и коэффициенты.
func jpegCost(b []byte, w, h int) (int, bool) {
	for i := 2; i+4 <= len(b) && b[i] == 0xff; {
		mark, size := b[i+1], int(b[i+2])<<8|int(b[i+3])
		if mark == 0xff {
			i++
			continue
		}
		if mark < 0xc0 || mark > 0xc2 {
			i += 2 + size
			continue
		}
		n := 0
		if i+9 < len(b) {
			n = int(b[i+9])
		}
		if n != 1 && n != 3 || i+10+3*n > len(b) {
			return 0, false
		}
		most, sum := 1, 0
		for k := range n {
			f := b[i+11+3*k]
			area := int(f>>4) * int(f&15)
			most, sum = max(most, area), sum+area
		}
		if n == 1 {
			sum = most
		}
		each := 1
		if mark == 0xc2 {
			each = 5
		}
		return w * h * sum / most * each, true
	}
	return 0, false
}

// shrink уменьшает плоскости JPEG по отдельности: ни промежуточной копии, ни перевода в RGB.
func shrink(ctx context.Context, img image.Image, side int) (image.Image, error) {
	b := img.Bounds()
	w, h := fitted(b.Dx(), b.Dy(), side)
	switch m := img.(type) {
	case *image.Gray:
		out := image.NewGray(image.Rect(0, 0, w, h))
		return out, resample(ctx, out.Pix, out.Stride, w, h, m.Pix, m.Stride, b.Dx(), b.Dy())
	case *image.YCbCr:
		out := image.NewYCbCr(image.Rect(0, 0, w, h), m.SubsampleRatio)
		cw, ch := chroma(m.SubsampleRatio, w, h)
		sw, sh := chroma(m.SubsampleRatio, b.Dx(), b.Dy())
		return out, errors.Join(
			resample(ctx, out.Y, out.YStride, w, h, m.Y, m.YStride, b.Dx(), b.Dy()),
			resample(ctx, out.Cb, out.CStride, cw, ch, m.Cb, m.CStride, sw, sh),
			resample(ctx, out.Cr, out.CStride, cw, ch, m.Cr, m.CStride, sw, sh))
	}
	return nil, errors.New("такая запись цвета не поддержана")
}

func chroma(r image.YCbCrSubsampleRatio, w, h int) (int, int) {
	switch r {
	case image.YCbCrSubsampleRatio422:
		return (w + 1) / 2, h
	case image.YCbCrSubsampleRatio420:
		return (w + 1) / 2, (h + 1) / 2
	case image.YCbCrSubsampleRatio440:
		return w, (h + 1) / 2
	case image.YCbCrSubsampleRatio411:
		return (w + 3) / 4, h
	case image.YCbCrSubsampleRatio410:
		return (w + 3) / 4, (h + 1) / 2
	}
	return w, h
}

// taps: веса Кэтмулла-Рома для одной точки результата.
type taps struct {
	from int
	w    []float32
}

func kernel(dst, src int) []taps {
	scale := float64(src) / float64(dst)
	wide := max(scale, 1)
	out := make([]taps, dst)
	for i := range out {
		mid := (float64(i)+0.5)*scale - 0.5
		lo, hi := max(0, int(math.Ceil(mid-2*wide))), min(src-1, int(math.Floor(mid+2*wide)))
		t := taps{lo, make([]float32, hi-lo+1)}
		sum := float32(0)
		for k := range t.w {
			x := math.Abs(float64(lo+k)-mid) / wide
			v := 0.0
			if x < 1 {
				v = (1.5*x-2.5)*x*x + 1
			} else if x < 2 {
				v = ((-0.5*x+2.5)*x-4)*x + 2
			}
			t.w[k] = float32(v)
			sum += t.w[k]
		}
		for k := range t.w {
			t.w[k] /= sum
		}
		out[i] = t
	}
	return out
}

// resample держит в памяти только строки, которые нужны очередной строке результата.
func resample(ctx context.Context, dst []byte, ds, dw, dh int, src []byte, ss, sw, sh int) error {
	across, down := kernel(dw, sw), kernel(dh, sh)
	keep := 0
	for _, t := range down {
		keep = max(keep, len(t.w))
	}
	ring := make([][]float32, keep)
	for i := range ring {
		ring[i] = make([]float32, dw)
	}
	sum := make([]float32, dw)
	ready := 0
	for y, t := range down {
		if ctx.Err() != nil {
			return stopped(ctx)
		}
		for ready = max(ready, t.from); ready < t.from+len(t.w); ready++ {
			row, line := src[ready*ss:][:sw], ring[ready%keep]
			for x, a := range across {
				v := float32(0)
				for k, p := range row[a.from:][:len(a.w)] {
					v += float32(p) * a.w[k]
				}
				line[x] = v
			}
		}
		clear(sum)
		for k, w := range t.w {
			for x, v := range ring[(t.from+k)%keep] {
				sum[x] += v * w
			}
		}
		out := dst[y*ds:][:dw]
		for x, v := range sum {
			out[x] = uint8(max(0, min(v+0.5, 255)))
		}
	}
	return nil
}

// upright поворачивает плоскости JPEG по EXIF; остальное поворачивает turn.
func upright(img image.Image, how int) image.Image {
	if how == 1 {
		return img
	}
	b := img.Bounds()
	w, h := b.Dx(), b.Dy()
	W, H := w, h
	if how >= 5 {
		W, H = h, w
	}
	switch m := img.(type) {
	case *image.Gray:
		out := image.NewGray(image.Rect(0, 0, W, H))
		turnPlane(out.Pix, out.Stride, m.Pix, m.Stride, w, h, how)
		return out
	case *image.YCbCr:
		ratio := m.SubsampleRatio
		if how >= 5 {
			switch ratio {
			case image.YCbCrSubsampleRatio422:
				ratio = image.YCbCrSubsampleRatio440
			case image.YCbCrSubsampleRatio440:
				ratio = image.YCbCrSubsampleRatio422
			case image.YCbCrSubsampleRatio411, image.YCbCrSubsampleRatio410:
				m, ratio = fullColor(m), image.YCbCrSubsampleRatio444
			}
		}
		out := image.NewYCbCr(image.Rect(0, 0, W, H), ratio)
		cw, ch := chroma(m.SubsampleRatio, w, h)
		turnPlane(out.Y, out.YStride, m.Y, m.YStride, w, h, how)
		turnPlane(out.Cb, out.CStride, m.Cb, m.CStride, cw, ch, how)
		turnPlane(out.Cr, out.CStride, m.Cr, m.CStride, cw, ch, how)
		return out
	}
	return turn(img, how)
}

// planar: JPEG, в котором записан сразу RGB, - в те же плоскости.
func planar(m *image.RGBA) *image.YCbCr {
	out := image.NewYCbCr(m.Rect, image.YCbCrSubsampleRatio444)
	for y := range m.Rect.Dy() {
		row, to := m.Pix[y*m.Stride:], y*out.YStride
		for x := range m.Rect.Dx() {
			out.Y[to+x], out.Cb[to+x], out.Cr[to+x] = color.RGBToYCbCr(row[4*x], row[4*x+1], row[4*x+2])
		}
	}
	return out
}

func turnPlane(dst []byte, ds int, src []byte, ss, w, h, how int) {
	for y := range h {
		for x, v := range src[y*ss:][:w] {
			X, Y := place(how, x, y, w, h)
			dst[Y*ds+X] = v
		}
	}
}

func fullColor(m *image.YCbCr) *image.YCbCr {
	out := image.NewYCbCr(m.Rect, image.YCbCrSubsampleRatio444)
	for y := range m.Rect.Dy() {
		copy(out.Y[y*out.YStride:], m.Y[y*m.YStride:][:m.Rect.Dx()])
		for x := range m.Rect.Dx() {
			from, to := m.COffset(x, y), y*out.CStride+x
			out.Cb[to], out.Cr[to] = m.Cb[from], m.Cr[from]
		}
	}
	return out
}

func decodeStream(ctx context.Context, data []byte) (image.Image, error) {
	img, _, err := image.Decode(stream{ctx, bytes.NewReader(data)})
	if ctx.Err() != nil {
		return nil, stopped(ctx)
	}
	return img, err
}

// Look читает только заголовок картинки: какой это формат и войдет ли она в пределы.
func Look(r io.Reader, size int64) (string, error) {
	conf, kind, err := image.DecodeConfig(r)
	switch {
	case err != nil:
		return "", errors.New("это не картинка или она повреждена")
	case size > MaxPhoto:
		return kind, errors.New("файл больше 32 МБ")
	case kind != "jpeg" && size > MaxFile:
		return kind, errors.New("файл больше 16 МБ: до 32 МБ бывает только JPEG")
	case kind == "jpeg" && conf.Width > 0 && conf.Height > 0 && conf.Width <= maxJPEG/conf.Height:
		return kind, nil
	}
	return kind, roomFor(nil, kind, conf.Width, conf.Height, true)
}

// Ext: расширение файла для формата, без точки.
func Ext(kind string) string { return extOf(kind) }
