package sites

import (
	"context"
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
	v, page := follow(context.Background(), "shop.invalid", func(string) {})
	if v.First.Host != "www.shop.invalid" || v.First.Status != 502 || page != "/ru/?from=a" || v.Blip == "" || asked != 3 {
		t.Errorf("%s%s: %s, обрыв %q, запросов %d", v.First.Host, page, v.First.Text, v.Blip, asked)
	}
}
