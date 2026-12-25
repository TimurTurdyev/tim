package release

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"os"
	"strings"
	"testing"
)

func TestParseChecksums(t *testing.T) {
	sum := strings.Repeat("a", 64)
	m := ParseChecksums(strings.NewReader(sum + "  tim_1.2.0_darwin_all.tar.gz\nbroken line\n" + strings.Repeat("B", 64) + " *x.tar.gz\n"))
	if m["tim_1.2.0_darwin_all.tar.gz"] != sum || m["x.tar.gz"] != strings.Repeat("b", 64) || len(m) != 2 {
		t.Errorf("%v", m)
	}
}

func TestNewer(t *testing.T) {
	cases := []struct {
		l, c string
		want bool
	}{
		{"v1.2.0", "v1.1.9", true},
		{"v1.2.0", "1.2.0", false},
		{"v1.10.0", "v1.9.3", true},
		{"v1.2.0", "dev", true},
		{"v1.2.0", "0b4497d", true},
		{"v1.2.0", "1234567", true},
		{"v1.2.0", "v1.2.1-3-gabc-dirty", false},
	}
	for _, c := range cases {
		if got := Newer(c.l, c.c); got != c.want {
			t.Errorf("%s vs %s: %v", c.l, c.c, got)
		}
	}
}

// Tim 9da05e5 и раньше выбирает архив по словам darwin и _all: окно ему попасться не должно, в каком порядке ни стой.
func TestAssetsApart(t *testing.T) {
	list := []Asset{{Name: "tim_1.2.0_darwin_all.tar.gz"}, {Name: "tim_1.2.0_linux_arm64.tar.gz"}, {Name: "tim_window_1.2.0_mac.tar.gz"}, {Name: "checksums.txt"}}
	if a, ok := PickAsset(list, "darwin", "arm64"); !ok || a.Name != "tim_1.2.0_darwin_all.tar.gz" || strings.Contains(list[2].Name, "darwin") {
		t.Errorf("%+v", a)
	}
	if a, ok := WindowAsset(list); !ok || a.Name != "tim_window_1.2.0_mac.tar.gz" {
		t.Errorf("%+v", a)
	}
	if a, ok := PickAsset(list, "linux", "amd64"); ok {
		t.Errorf("чужой процессор: %+v", a)
	}
}

func TestExtractStaysInside(t *testing.T) {
	for name, h := range map[string]tar.Header{
		"наружу":         {Name: "../evil", Typeflag: tar.TypeReg, Size: 1},
		"от корня":       {Name: "/tmp/evil", Typeflag: tar.TypeReg, Size: 1},
		"ссылка":         {Name: "link", Typeflag: tar.TypeSymlink, Linkname: "/etc/passwd"},
		"жесткая ссылка": {Name: "link", Typeflag: tar.TypeLink, Linkname: "/etc/passwd"},
	} {
		var b bytes.Buffer
		gz := gzip.NewWriter(&b)
		tw := tar.NewWriter(gz)
		if err := tw.WriteHeader(&h); err != nil {
			t.Fatal(err)
		}
		if h.Size > 0 {
			_, _ = tw.Write([]byte("x"))
		}
		_, _ = tw.Close(), gz.Close()
		dir := t.TempDir()
		if err := Extract(&b, dir); err == nil {
			t.Errorf("%s: принято", name)
		}
		if left, _ := os.ReadDir(dir); len(left) != 0 {
			t.Errorf("%s: осталось %v", name, left)
		}
	}
}
