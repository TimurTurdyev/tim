package pics

import (
	"bytes"
	"context"
	"errors"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func sample(t *testing.T) []byte {
	t.Helper()
	m := image.NewNRGBA(image.Rect(0, 0, 40, 30))
	for i := range 40 * 30 {
		m.Set(i%40, i/40, color.NRGBA{uint8(i), uint8(i / 7), 90, 255})
	}
	var b bytes.Buffer
	if err := png.Encode(&b, m); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

func put(t *testing.T, path string, data []byte) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, data, 0o600); err != nil {
		t.Fatal(err)
	}
}

func names(t *testing.T, dir string) []string {
	t.Helper()
	list, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	var out []string
	for _, e := range list {
		out = append(out, e.Name())
	}
	return out
}

func quiet(int, Picture) {}

func TestQueue(t *testing.T) {
	dir, pic := t.TempDir(), sample(t)
	src := filepath.Join(dir, "снимки")
	for _, name := range []string{"a.png", "A.PNG", "b/a.png", "c/a.jpg", ".скрытое/x.png", "прошлое-сжато/old.png", "прошлое-сжато 2/old.png", "note.txt"} {
		put(t, filepath.Join(src, name), pic)
	}
	put(t, filepath.Join(src, "bad.png"), []byte("не картинка"))
	put(t, filepath.Join(src, "cut.png"), pic[:len(pic)/2])
	put(t, filepath.Join(src, "phone.heic"), []byte("x"))
	put(t, filepath.Join(dir, "чужое", "secret.png"), pic)
	for from, to := range map[string]string{"link.png": "чужое/secret.png", "linkdir": "чужое"} {
		if err := os.Symlink(filepath.Join(dir, to), filepath.Join(src, from)); err != nil {
			t.Fatal(err)
		}
	}
	p, err := New(context.Background(), []string{src}, "", "webp")
	if err != nil {
		t.Fatal(err)
	}
	if real, _ := filepath.EvalSymlinks(src); p.Out != real+suffix || p.Links != 2 || len(p.Old) != 2 {
		t.Fatalf("план: %+v", p)
	}
	if _, err := os.Lstat(p.Out); err == nil {
		t.Fatal("план создал папку")
	}
	if err := p.Run(context.Background(), map[string]string{"to": "webp"}, quiet); err != nil {
		t.Fatal(err)
	}
	total, got := p.Total(), names(t, p.Out)
	// На диске Mac a.png и A.PNG - один файл, на Linux два.
	want := []string{"a 2.webp", "a 3.webp", "a.webp"}
	if total.Done == 4 {
		want = []string{"a 2.webp", "a 3.webp", "a 4.webp", "A.webp"}
		for i := range got {
			got[i] = strings.ToLower(got[i])
		}
		want[3] = "a.webp"
	}
	if !slices.Equal(got, want) || total.Failed != 3 || total.Left != 0 || total.Done != len(want) {
		t.Fatalf("итог %+v, файлы %q", total, got)
	}
}

func TestQueueKeepsForeign(t *testing.T) {
	dir, pic := t.TempDir(), sample(t)
	src, out := filepath.Join(dir, "src"), filepath.Join(dir, "src", "готово")
	put(t, filepath.Join(src, "a.png"), pic)
	put(t, filepath.Join(src, "b.png"), pic)
	put(t, filepath.Join(out, "A.webp"), []byte("прежнее"))
	p, err := New(context.Background(), []string{src}, out, "webp")
	if err != nil {
		t.Fatal(err)
	}
	if len(p.Pictures) != 2 || p.Pictures[0].Name != "a 2.webp" {
		t.Fatalf("план: %+v", p.Pictures)
	}
	// Имя заняли уже после плана, причем ссылкой.
	target := filepath.Join(dir, "target")
	put(t, target, []byte("цель"))
	if err := os.Symlink(target, filepath.Join(out, "b.webp")); err != nil {
		t.Fatal(err)
	}
	if err := p.Run(context.Background(), map[string]string{"to": "webp"}, quiet); err != nil {
		t.Fatal(err)
	}
	if got := names(t, out); !slices.Equal(got, []string{"A.webp", "a 2.webp", "b 2.webp", "b.webp"}) {
		t.Fatalf("файлы %q", got)
	}
	for path, want := range map[string]string{filepath.Join(out, "A.webp"): "прежнее", target: "цель"} {
		if b, _ := os.ReadFile(path); string(b) != want {
			t.Errorf("%s: %q", path, b)
		}
	}
	if b, _ := os.ReadFile(filepath.Join(src, "a.png")); !bytes.Equal(b, pic) {
		t.Error("исходный файл изменился")
	}
}

func TestQueueRefuses(t *testing.T) {
	dir, pic := t.TempDir(), sample(t)
	src, link := filepath.Join(dir, "src"), filepath.Join(dir, "link")
	put(t, filepath.Join(src, "a.png"), pic)
	if err := os.Symlink(src, link); err != nil {
		t.Fatal(err)
	}
	for name, c := range map[string]struct {
		from []string
		out  string
	}{
		"исходная ссылкой": {[]string{link}, ""}, "результат ссылкой": {[]string{src}, link}, "результат в исходной": {[]string{src}, src},
		"рядом с файлом": {[]string{filepath.Join(src, "a.png")}, src}, "негде создать": {[]string{src}, filepath.Join(dir, "нет", "x")}, "нет исходной": {[]string{src, filepath.Join(dir, "нет")}, ""},
	} {
		if _, err := New(context.Background(), c.from, c.out, ""); err == nil {
			t.Errorf("%s: отказа нет", name)
		}
	}
	for i := range Most {
		put(t, filepath.Join(src, "n", string(rune('a'+i%26))+strings.Repeat("x", i/26)+".png"), pic)
	}
	if _, err := New(context.Background(), []string{src}, "", ""); err == nil {
		t.Error("больше предела: отказа нет")
	}
}

// Отмена оставляет готовое, не оставляет недописанного, а продолжение кладет остальное туда же.
func TestQueueStops(t *testing.T) {
	dir, pic := t.TempDir(), sample(t)
	src := filepath.Join(dir, "src")
	for _, n := range []string{"a.png", "b.png", "c.png", "d.png"} {
		put(t, filepath.Join(src, n), pic)
	}
	p, err := New(context.Background(), []string{src}, "", "png")
	if err != nil {
		t.Fatal(err)
	}
	ctx, stop := context.WithCancel(context.Background())
	err = p.Run(ctx, map[string]string{"to": "png"}, func(i int, one Picture) {
		if i == 2 && one.State == Work {
			stop()
		}
	})
	if !Stopped(err) || p.Total() != (Total{Done: 2, Left: 2, Before: p.Total().Before, After: p.Total().After}) {
		t.Fatalf("ошибка %v, итог %+v", err, p.Total())
	}
	if got := names(t, p.Out); !slices.Equal(got, []string{"a.png", "b.png"}) {
		t.Fatalf("после отмены %q", got)
	}
	// Подмена исходного за время паузы видна.
	put(t, filepath.Join(dir, "other.png"), pic)
	if err := os.Rename(filepath.Join(dir, "other.png"), filepath.Join(src, "d.png")); err != nil {
		t.Fatal(err)
	}
	if err := p.Run(context.Background(), map[string]string{"to": "png"}, quiet); err != nil {
		t.Fatal(err)
	}
	if got := names(t, p.Out); !slices.Equal(got, []string{"a.png", "b.png", "c.png"}) || p.Total().Failed != 1 {
		t.Fatalf("после продолжения %q, %+v", got, p.Total())
	}
}

func TestQueueNowhereToWrite(t *testing.T) {
	if os.Getuid() == 0 {
		t.Skip("root пишет везде")
	}
	dir, pic := t.TempDir(), sample(t)
	src, out := filepath.Join(dir, "src"), filepath.Join(dir, "out")
	put(t, filepath.Join(src, "a.png"), pic)
	put(t, filepath.Join(src, "b.png"), pic)
	if err := os.Mkdir(out, 0o500); err != nil {
		t.Fatal(err)
	}
	p, err := New(context.Background(), []string{src}, out, "")
	if err != nil {
		t.Fatal(err)
	}
	if err := p.Run(context.Background(), nil, quiet); err == nil || p.Total() != (Total{Failed: 1, Left: 1}) {
		t.Fatalf("ошибка %v, итог %+v", err, p.Total())
	}
}

// Отмена убирает свою пустую папку, но не то, что положили на ее место.
func TestQueueStopLeavesForeign(t *testing.T) {
	for _, what := range []string{"файл", "папка", "ничего"} {
		dir, pic := t.TempDir(), sample(t)
		src, out := filepath.Join(dir, "src"), filepath.Join(dir, "out")
		put(t, filepath.Join(src, "a.png"), pic)
		p, err := New(context.Background(), []string{src}, out, "")
		if err != nil {
			t.Fatal(err)
		}
		ctx, stop := context.WithCancel(context.Background())
		err = p.Run(ctx, nil, func(_ int, one Picture) {
			if one.State != Work {
				return
			}
			if what != "ничего" {
				_ = os.Rename(out, filepath.Join(dir, "saved"))
			}
			switch what {
			case "файл":
				put(t, out, []byte("чужое"))
			case "папка":
				_ = os.Mkdir(out, 0o755)
			}
			stop()
		})
		if !Stopped(err) {
			t.Fatal(err)
		}
		if _, err := os.Lstat(out); (err == nil) != (what != "ничего") {
			t.Errorf("%s: %v", what, err)
		}
	}
}

// Ссылка в названном пути - отказ до чтения и записи. Системные ссылки и путь из окна выбора проходят.
func TestQueueLinkAbove(t *testing.T) {
	dir, pic := t.TempDir(), sample(t)
	real, err := filepath.EvalSymlinks(dir)
	if err != nil {
		t.Fatal(err)
	}
	at := func(parts ...string) string { return filepath.Join(append([]string{dir}, parts...)...) }
	put(t, at("dest", "in", "a.png"), pic)
	put(t, at("src", "a.png"), pic)
	if err := os.Symlink("dest", at("link")); err != nil {
		t.Fatal(err)
	}
	t.Chdir(dir)
	for name, c := range map[string]struct{ from, out string }{
		"папка": {at("link", "in"), ""}, "файл": {at("link", "in", "a.png"), at("out")}, "глубже": {at("src"), at("link", "in", "out")},
		"результат": {at("src"), at("link", "sub")}, "от текущей": {"link/in", ""}, "результат от текущей": {"src", "link/sub"}, "с косой": {"src", "link/"},
	} {
		if _, err := New(context.Background(), []string{c.from}, c.out, ""); err == nil || !strings.Contains(err.Error(), "ссылка") {
			t.Errorf("%s: %v", name, err)
		}
	}
	if got := append(names(t, at("dest")), names(t, dir)...); !slices.Equal(got, []string{"in", "dest", "link", "src"}) {
		t.Errorf("после отказов на диске %q", got)
	}
	t.Chdir(at("link"))
	t.Setenv("PWD", at("link"))
	for name, c := range map[string]struct{ from, out, want string }{
		"из окна": {Picked(at("link", "in")), Picked(at("link", "sub")), "dest/sub"}, "текущая папка": {"in", "", "dest/in-сжато"}, "обычный": {at("src"), at("out"), "out"},
	} {
		p, err := New(context.Background(), []string{c.from}, c.out, "")
		if err != nil || p.Out != filepath.Join(real, c.want) {
			t.Errorf("%s: %+v, %v", name, p, err)
		}
	}
	if _, err := New(context.Background(), []string{Picked(at("link"))}, "", ""); err == nil {
		t.Error("выбранная ссылка прошла")
	}
}

// Подмена папки над результатом после плана останавливает запись.
func TestQueueParentSwapped(t *testing.T) {
	dir, pic := t.TempDir(), sample(t)
	dest := filepath.Join(dir, "dest")
	put(t, filepath.Join(dir, "src", "a.png"), pic)
	for _, link := range []bool{false, true} {
		_ = os.Mkdir(dest, 0o755)
		p, err := New(context.Background(), []string{filepath.Join(dir, "src")}, filepath.Join(dest, "sub"), "")
		if err != nil {
			t.Fatal(err)
		}
		other := t.TempDir()
		err = os.Rename(dest, filepath.Join(other, "old"))
		if link {
			err = errors.Join(err, os.Symlink(other, dest))
		} else {
			err = errors.Join(err, os.Mkdir(dest, 0o755))
		}
		if err != nil {
			t.Fatal(err)
		}
		if err := p.Run(context.Background(), nil, quiet); err == nil {
			t.Error("записано в подмененную папку")
		}
		if _, err := os.Lstat(filepath.Join(dest, "sub")); err == nil {
			t.Error("папка создана в чужом месте")
		}
		_ = os.Remove(dest)
	}
}
