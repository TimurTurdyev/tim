package httpreq

import (
	"errors"
	"net"
	"net/netip"
	"net/url"
	"os"
	"path"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"golang.org/x/net/http/httpproxy"

	"github.com/TimurTurdyev/tim/internal/runner"
)

const (
	systemFresh = 5 * time.Second
	brokenProxy = "?" // включен, но записан не целиком
)

var errSystem = errors.New("scutil ответил непонятно")

var system struct {
	sync.Mutex
	at  time.Time
	now systemProxy
}

// systemProxy: настройка прокси macOS.
type systemProxy struct {
	http, https, socks string // имя:порт, пусто - выключен
	except             []string
	simple             bool // имена без точки идут напрямую
	pac                bool
}

// proxyFor: через что пойдет запрос; nil - напрямую. Сначала окружение, без него на Mac - настройка системы.
func proxyFor(u *url.URL) (*url.URL, error) {
	env := httpproxy.FromEnvironment()
	return chooseProxy(u, env, firstEnv("ALL_PROXY", "all_proxy"), readSystem)
}

// chooseProxy смотрит переменную для схемы адреса: HTTP_PROXY ничего не говорит о https. Непонятная настройка - отказ:
// напрямую запрос ушел бы туда, где его не ждут.
func chooseProxy(u *url.URL, env *httpproxy.Config, all string, system func() (systemProxy, error)) (*url.URL, error) {
	if loopback(u.Hostname()) {
		return nil, nil
	}
	own := env.HTTPProxy
	if u.Scheme == "https" {
		own = env.HTTPSProxy
	}
	if own == "" {
		own = all
	}
	probe := httpproxy.Config{HTTPProxy: "http://probe.invalid", HTTPSProxy: "http://probe.invalid", NoProxy: env.NoProxy}
	if p, err := probe.ProxyFunc()(u); err == nil && p == nil {
		return nil, nil // NO_PROXY назвал этот узел
	}
	if own != "" {
		p, err := (&httpproxy.Config{HTTPProxy: own, HTTPSProxy: own}).ProxyFunc()(u)
		if err != nil || p == nil || p.Hostname() == "" || !slices.Contains([]string{"http", "https", "socks5", "socks5h"}, p.Scheme) {
			return nil, fault("url", "прокси из переменных окружения не разобрать, напрямую tim без спроса не идет: проверь HTTP_PROXY, HTTPS_PROXY и ALL_PROXY")
		}
		return p, nil
	}
	now, err := system()
	if err != nil {
		return nil, fault("url", "настройка прокси в системе не прочитана, напрямую tim без спроса не идет: попробуй еще раз")
	}
	return now.pick(u)
}

func readSystem() (systemProxy, error) {
	if runtime.GOOS != "darwin" {
		return systemProxy{}, nil
	}
	system.Lock()
	defer system.Unlock()
	if time.Since(system.at) > systemFresh {
		out, err := runner.OutputWithin(2*time.Second, "scutil", "--proxy")
		if err != nil {
			return systemProxy{}, err
		}
		if system.now, err = parseSystemProxy(out); err != nil {
			return systemProxy{}, err
		}
		system.at = time.Now()
	}
	return system.now, nil
}

func firstEnv(names ...string) string {
	for _, n := range names {
		if v := os.Getenv(n); v != "" {
			return v
		}
	}
	return ""
}

func loopback(host string) bool {
	ip, err := netip.ParseAddr(host)
	return host == "localhost" || err == nil && ip.IsLoopback()
}

// parseSystemProxy разбирает scutil --proxy.
func parseSystemProxy(out string) (systemProxy, error) {
	var p systemProxy
	if !strings.Contains(out, "<dictionary>") {
		return p, errSystem
	}
	set, list := map[string]string{}, false
	for _, line := range strings.Split(out, "\n") {
		key, value, ok := strings.Cut(strings.TrimSpace(line), " : ")
		switch {
		case key == "ExceptionsList":
			list = true
		case key == "}":
			list = false
		case ok && list:
			p.except = append(p.except, value)
		case ok:
			set[key] = value
		}
	}
	one := func(kind string) string {
		if set[kind+"Enable"] != "1" {
			return ""
		}
		port, err := strconv.Atoi(set[kind+"Port"])
		if set[kind+"Proxy"] == "" || err != nil || port < 1 || port > 65535 {
			return brokenProxy
		}
		return net.JoinHostPort(set[kind+"Proxy"], strconv.Itoa(port))
	}
	p.http, p.https, p.socks = one("HTTP"), one("HTTPS"), one("SOCKS")
	p.simple = set["ExcludeSimpleHostnames"] == "1"
	p.pac = set["ProxyAutoConfigEnable"] == "1" || set["ProxyAutoDiscoveryEnable"] == "1"
	return p, nil
}

func (p systemProxy) pick(u *url.URL) (*url.URL, error) {
	host := u.Hostname()
	if p.simple && !strings.Contains(host, ".") && !strings.Contains(host, ":") || slices.ContainsFunc(p.except, func(e string) bool { return excepted(e, host) }) {
		return nil, nil
	}
	if p.pac {
		return nil, fault("url", "прокси в системе выбирает сценарий (PAC), tim его не выполняет и напрямую без спроса не идет. Из терминала можно назвать прокси в HTTPS_PROXY или этот узел в NO_PROXY")
	}
	at, scheme := p.http, "http"
	if u.Scheme == "https" {
		at = p.https
	}
	if at == "" {
		at, scheme = p.socks, "socks5h"
	}
	switch at {
	case "":
		return nil, nil
	case brokenProxy:
		return nil, fault("url", "прокси в системе включен, но без имени или порта, напрямую tim без спроса не идет: проверь настройки сети")
	}
	return &url.URL{Scheme: scheme, Host: at}, nil
}

// excepted: имя подходит под исключение - образец *.local, адрес или сеть вида 169.254/16.
func excepted(rule, host string) bool {
	rule = strings.ToLower(rule)
	if ip, err := netip.ParseAddr(host); err == nil {
		if base, bits, ok := strings.Cut(rule, "/"); ok {
			for strings.Count(base, ".") < 3 && !strings.Contains(base, ":") {
				base += ".0"
			}
			if n, err := netip.ParsePrefix(base + "/" + bits); err == nil {
				return n.Contains(ip)
			}
		}
	}
	ok, err := path.Match(rule, host)
	return err == nil && ok
}
