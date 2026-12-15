package sites

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/TimurTurdyev/tim/internal/config"
	"github.com/TimurTurdyev/tim/internal/history"
	"github.com/TimurTurdyev/tim/internal/safefile"
)

func listFile(t *testing.T, text string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "config.toml")
	t.Setenv("TIM_CONFIG", path)
	t.Setenv("TIM_STATE_DIR", t.TempDir())
	if text != "" {
		if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	return path
}

func change(t *testing.T, host, was string) {
	t.Helper()
	p, err := PlanList(host, was)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := ApplyList(host, was, p.Code); err != nil {
		t.Fatal(err)
	}
}

func shown(t *testing.T) string {
	t.Helper()
	cfg, err := config.Load()
	if err != nil {
		t.Fatal(err)
	}
	return strings.Join(Hosts(cfg), " ")
}

func TestCleanSite(t *testing.T) {
	for in, want := range map[string]string{
		"shop.invalid": "shop.invalid", " HTTPS://Shop.Invalid./ ": "shop.invalid", "shop.invalid:443": "shop.invalid", "пример.рф": "xn--e1afmkfd.xn--p1ai",
		"": "", "http://shop.invalid": "", "shop.invalid:8443": "", "shop.invalid:": "", "shop.invalid/admin": "", "shop.invalid?a=1": "", "shop.invalid/?": "",
		"shop.invalid#x": "", "user:pw@shop.invalid": "", "192.0.2.1": "", "https://[2001:db8::1]/": "", "1.2.3": "", "localhost": "", "shop": "",
		"shop.test": "", "shop..invalid": "", "sh op.invalid": "", "a_b.invalid": "", "-a.invalid": "", "shop.invalid\nevil.invalid": "",
	} {
		if got, err := CleanSite(in); got != want || (err == nil) != (want != "") {
			t.Errorf("%q: %q %v", in, got, err)
		}
	}
}

// Последний сайт старого списка убран: другая запись конфига и перезапуск не возвращают прежние цели.
func TestLastStaysGone(t *testing.T) {
	path := listFile(t, "dev = \"~/Dev\" # мое\n\n[[project]]\nname = \"shop\"\nurl = \"https://shop.invalid/\"\n")
	old, err := config.Load()
	if err != nil || shown(t) != "shop.invalid" {
		t.Fatal(err, shown(t))
	}
	change(t, "", "shop.invalid")
	if data, _ := os.ReadFile(path); shown(t) != "" || !strings.HasPrefix(string(data), "dev = \"~/Dev\" # мое\nsites = []\n") {
		t.Fatalf("%q\n%s", shown(t), data)
	}
	old.AddHost(config.Host{Addr: "192.0.2.1"})
	if err := config.Save(old); err != nil || shown(t) != "" {
		t.Errorf("после записи другой настройки вернулось %q, %v", shown(t), err)
	}
	if now, _ := config.Load(); len(now.Hosts) != 1 || len(now.Projects) != 1 {
		t.Errorf("%+v", now)
	}
	change(t, "blog.invalid", "")
	if shown(t) != "blog.invalid" {
		t.Error(shown(t))
	}
}

func TestListChange(t *testing.T) {
	path := listFile(t, "sites = [\"Shop.invalid\", \"https://shop.invalid/\", \"blog.invalid\"]\n")
	if _, err := PlanList("SHOP.invalid", ""); err == nil {
		t.Error("дубль принят")
	}
	if _, err := PlanList("blog.invalid", "blog.invalid"); !errors.Is(err, errSameList) {
		t.Errorf("пустая правка: %v", err)
	}
	if _, err := PlanList("", "none.invalid"); err == nil {
		t.Error("убран сайт, которого нет")
	}
	before := time.Now()
	change(t, "docs.invalid", "shop.invalid")
	if shown(t) != "docs.invalid blog.invalid" || !history.Removed("shop.invalid", before) || history.Removed("docs.invalid", before) {
		t.Errorf("%q", shown(t))
	}
	p, err := PlanList("", "docs.invalid")
	if err != nil || len(p.Diff) != 2 || p.Diff[0].Sign != "-" {
		t.Fatalf("%+v %v", p, err)
	}
	const other = "sites = [\"docs.invalid\"] # чужая правка\n"
	_ = os.WriteFile(path, []byte(other), 0o600)
	if _, err := ApplyList("", "docs.invalid", p.Code); !errors.Is(err, safefile.ErrChanged) || shown(t) != "docs.invalid" {
		t.Errorf("записано поверх чужой правки: %v", err)
	}
	_ = os.WriteFile(path, []byte("sites = ["), 0o600)
	if _, err := PlanList("x.invalid", ""); err == nil {
		t.Error("битый файл правится")
	}
	path = listFile(t, "")
	change(t, "shop.invalid", "")
	if data, _ := os.ReadFile(path); string(data) != "sites = [\"shop.invalid\"]\n" {
		t.Errorf("%q", data)
	}
}

// Непригодная запись не обрезается до имени и не проверяется, а поправить или убрать ее можно, не задев соседнюю.
func TestOddEntries(t *testing.T) {
	path := listFile(t, "sites = [\"Shop.invalid\", \"shop.invalid\", \"b.invalid\", \"https://b.invalid:8443/in?key=1\", \"mac.local\"]\n")
	cfg, err := config.Load()
	if err != nil {
		t.Fatal(err)
	}
	odd := OddOnes(cfg)
	if shown(t) != "shop.invalid b.invalid" || len(odd) != 1 || odd[0].Host != "b.invalid" || strings.Contains(odd[0].Why, "key") {
		t.Fatalf("%q %+v", shown(t), odd)
	}
	change(t, "", odd[0].Item)
	if data, _ := os.ReadFile(path); shown(t) != "shop.invalid b.invalid" || strings.Contains(string(data), "8443") {
		t.Errorf("%s", data)
	}
}
