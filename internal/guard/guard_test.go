package guard

import (
	"net/http"
	"testing"
)

func TestLook(t *testing.T) {
	const (
		qrator = `<!DOCTYPE html><html><head><meta name="referrer" content="no-referrer" /><script src="/__qrator/qauth.js" charset="utf-8"></script></head><body></body></html>`
		pipe   = `<!DOCTYPE html><html><head><noscript><meta http-equiv="refresh" content="0; url=/exhkqyad"></noscript></head><body><js-challenge-loader class="spinner-loader"></js-challenge-loader></body></html>`
		wall   = `<!DOCTYPE html><html><head><title>Attention Required! | Cloudflare</title><link rel="stylesheet" href="/cdn-cgi/styles/cf.errors.css" /></head></html>`
		ban    = `<html><head><title>Access denied | shop.invalid used Cloudflare to restrict access</title></head></html>`
		origin = `<html><head><title>shop.invalid | 522: Connection timed out</title><link rel="stylesheet" href="/cdn-cgi/styles/cf.errors.css" /></head></html>`
		wb     = `<!doctype html><html><head><script type="module" src="/__wbaas/challenges/antibot/__static/v2/index.js"></script></head></html>`
	)
	cases := []struct {
		name   string
		status int
		header []string
		body   string
		want   Seen
	}{
		{"Qrator", 401, []string{"Server", "QRATOR"}, qrator, Seen{Name: "Qrator"}},
		{"свой 401 за Qrator", 401, []string{"Server", "QRATOR"}, "<h1>Вход</h1>", Seen{}},
		{"Servicepipe кодом 200", 200, []string{"X-Sp-Crid", "1:1"}, pipe, Seen{Name: "Servicepipe"}},
		{"сайт за Servicepipe", 200, []string{"X-Sp-Crid", "1:1"}, "<h1>Каталог</h1>", Seen{}},
		{"проверка Cloudflare", 403, []string{"Cf-Mitigated", "challenge"}, "", Seen{Name: "Cloudflare"}},
		{"отказ Cloudflare", 403, nil, wall, Seen{Name: "Cloudflare", Wall: true}},
		{"бан Cloudflare", 403, nil, ban, Seen{Name: "Cloudflare", Wall: true}},
		{"сервер за Cloudflare лежит", 522, nil, origin, Seen{}},
		{"AWS WAF", 202, []string{"X-Amzn-Waf-Action", "challenge"}, "", Seen{Name: "AWS WAF"}},
		{"Wildberries", 498, nil, wb, Seen{Name: "Wildberries"}},
		{"статья о защите", 200, nil, "<pre>" + qrator + "</pre>", Seen{}},
		{"обычный 403", 403, []string{"Server", "nginx"}, "<center><h1>403 Forbidden</h1></center>", Seen{}},
	}
	for _, c := range cases {
		h := http.Header{}
		for i := 0; i+1 < len(c.header); i += 2 {
			h.Set(c.header[i], c.header[i+1])
		}
		var got Seen
		if s := Look(c.status, h, []byte(c.body)); s != nil {
			got = *s
		}
		if got != c.want {
			t.Errorf("%s: %+v, ждали %+v", c.name, got, c.want)
		}
	}
}
