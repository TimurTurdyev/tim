package sites

import (
	"errors"
	"net/netip"
	"net/url"
	"strings"
)

// OneName: имя для разовой проверки из того, что вписали. Из целой ссылки берется только имя, trimmed говорит об этом.
func OneName(in string) (host string, trimmed bool, err error) {
	in = strings.TrimSpace(in)
	full := in
	if !strings.Contains(in, "://") {
		full = "https://" + in
	}
	u, err := url.Parse(full)
	switch {
	case in == "":
		return "", false, errors.New("впиши имя сайта, например example.com")
	case err != nil || u.Hostname() == "" || u.Scheme != "https" && u.Scheme != "http":
		return "", false, errors.New("не похоже на имя сайта")
	case u.User != nil:
		return "", false, errors.New("вход и пароль в адресе не нужны: впиши одно имя сайта")
	}
	if _, ip := netip.ParseAddr(u.Hostname()); ip == nil {
		return "", false, errors.New("впиши имя, а не адрес: сертификат и записи проверяются по имени")
	}
	host, err = CleanSite(u.Hostname())
	return host, err == nil && strings.TrimSuffix(in, ".") != u.Hostname(), err
}
