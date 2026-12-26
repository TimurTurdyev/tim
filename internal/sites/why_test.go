package sites

import (
	"context"
	"strings"
	"testing"

	"github.com/TimurTurdyev/tim/internal/webnet"
	"github.com/TimurTurdyev/tim/internal/webnet/fakenet"
)

// Первый ответ оборвался, а повторный отправил дальше: беда там, куда он отправил.
func TestWhyFollow(t *testing.T) {
	asked := 0
	n, err := fakenet.New(func() map[string]fakenet.Site {
		home := fakenet.Site{Addrs: []string{"192.0.2.17"}, Status: 301, Location: "https://www.shop.invalid/ru/?from=a"}
		if asked < 2 {
			home.HTTP = fakenet.Cut
		}
		return map[string]fakenet.Site{"shop.invalid": home, "www.shop.invalid": {Addrs: []string{"192.0.2.18"}, Status: 502}}
	}, func(_ context.Context, _, stage string) error {
		if stage == "dns" {
			asked++
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	webnet.Use(n)
	t.Cleanup(func() { webnet.Use(webnet.Net{}) })
	v, page := follow(context.Background(), "shop.invalid", "/", func(string) {})
	if v.First.Host != "www.shop.invalid" || v.First.Status != 502 || page != "/ru/?from=a" || v.Blip == "" || asked != 3 {
		t.Errorf("%s%s: %s, обрыв %q, запросов %d", v.First.Host, page, v.First.Text, v.Blip, asked)
	}
}

func TestSitePage(t *testing.T) {
	for arg, want := range map[string]string{
		"shop.example.com":                             "shop.example.com /",
		"https://shop.example.com/":                    "shop.example.com /",
		"shop.example.com/catalog?page=2#top":          "shop.example.com /catalog?page=2",
		"https://Shop.example.com/Каталог/":            "shop.example.com /%D0%9A%D0%B0%D1%82%D0%B0%D0%BB%D0%BE%D0%B3/",
		"shop.example.com?utm=1":                       "shop.example.com /?utm=1",
		"http://shop.example.com/a":                    "",
		"https://user:pass@shop.example.com/a":         "",
		"shop.example.com:8443/a":                      "",
		"shop.example.com/a?x='||1":                    "",
		"shop.example.com/" + strings.Repeat("a", 300): "",
	} {
		host, page, err := sitePage(arg)
		if got := host + " " + page; want == "" && err == nil || want != "" && (err != nil || got != want) {
			t.Errorf("%s: %q, %v; жду %q", arg, got, err, want)
		}
	}
}
