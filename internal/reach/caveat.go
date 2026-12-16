package reach

import (
	"net/netip"
	"slices"
	"strings"
)

// Caveats: чего эта проверка не доказывает. Считается по готовому результату, поэтому есть и у прежних записей, а шаги
// и их уровни не меняются.
func (r *Result) Caveats() []string {
	var out []string
	if r.Canceled || r.Proxy {
		return out
	}
	switch inner := r.inner(); {
	case len(inner) == 1:
		out = append(out, inner[0]+" - внутренний адрес. Доступность из интернета по нему не проверить.")
	case len(inner) > 1:
		out = append(out, "Все адреса внутренние: "+strings.Join(inner, ", ")+". Доступность из интернета по ним не проверить.")
	}
	if r.Stop == TLS && r.CertTill.IsZero() && r.Way != nil && r.Way.Tunnel {
		out = append(out, "TCP через VPN установлен, ответа HTTPS пока нет. Отвечает ли сам сайт, неизвестно.")
	}
	return out
}

// inner: внутренний адрес, с которым соединились. Без соединения выбранного адреса нет, и внутренним имя считается,
// только если таковы все его адреса.
func (r *Result) inner() []string {
	list := r.Addrs
	if r.Peer != "" {
		list = []string{r.Peer}
	}
	if slices.ContainsFunc(list, func(s string) bool {
		a, err := netip.ParseAddr(s)
		return err != nil || !a.Unmap().IsPrivate()
	}) {
		return nil
	}
	return list
}
