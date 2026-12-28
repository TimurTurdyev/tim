// Package guard: узнать по ответу, что вместо сайта ответила его защита от роботов. Сам сайт за такой страницей не виден:
// ни работает ли он, ни что на нем.
package guard

import (
	"bytes"
	"net/http"
	"regexp"
	"strings"
)

// Limit: сколько байт начала страницы хватает, чтобы узнать защиту.
const Limit = 8 << 10

// denied: страницы отказа Cloudflare. Ошибки самого сайта он показывает в похожей рамке, но с другим заголовком.
var denied = regexp.MustCompile(`(?i)<title>[^<]*(?:Attention Required! \| Cloudflare|used Cloudflare to restrict access)[^<]*</title>`)

// Seen: чья защита ответила. Wall - это отказ, а не проверка, которую браузер проходит сам.
type Seen struct {
	Name string `json:"name"`
	Wall bool   `json:"wall,omitempty"`
}

// Worth: без начала страницы по этому ответу защиту не узнать. Обычный ответ 200 читать ради нее не нужно.
func Worth(status int, h http.Header) bool {
	return status/100 == 4 || status == http.StatusAccepted || status == http.StatusServiceUnavailable || h.Get("X-Sp-Crid") != ""
}

// Look: nil, если это ответ самого сайта или защита незнакомая. body - начало страницы.
func Look(status int, h http.Header, body []byte) *Seen {
	if !Worth(status, h) {
		return nil
	}
	body = body[:min(len(body), Limit)]
	has := func(s string) bool { return bytes.Contains(body, []byte(s)) }
	waf := strings.ToLower(h.Get("X-Amzn-Waf-Action"))
	switch {
	case has("/__qrator/qauth"):
		return &Seen{Name: "Qrator"}
	case h.Get("X-Sp-Crid") != "" && has("<js-challenge-loader"):
		return &Seen{Name: "Servicepipe"}
	case strings.EqualFold(h.Get("Cf-Mitigated"), "challenge"):
		return &Seen{Name: "Cloudflare"}
	case status/100 == 4 && denied.Match(body):
		return &Seen{Name: "Cloudflare", Wall: true}
	case waf == "challenge" || waf == "captcha":
		return &Seen{Name: "AWS WAF"}
	case has("/__wbaas/challenges/"):
		return &Seen{Name: "Wildberries"}
	}
	return nil
}

// Said: что произошло, одной фразой.
func (s *Seen) Said() string {
	if s.Wall {
		return "Защита " + s.Name + " не пустила проверку на сайт"
	}
	return "Вместо сайта ответила его защита " + s.Name
}
