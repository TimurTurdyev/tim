package sites

import (
	"crypto/x509"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/TimurTurdyev/tim/internal/cache"
	"github.com/TimurTurdyev/tim/internal/domaudit"
	"github.com/TimurTurdyev/tim/internal/health"
	"github.com/TimurTurdyev/tim/internal/inspect"
	"github.com/TimurTurdyev/tim/internal/level"
	"github.com/TimurTurdyev/tim/internal/paths"
	"github.com/TimurTurdyev/tim/report"
)

func saveSite(host string, bad string) {
	r := health.Row{Name: host}
	for _, n := range []string{"сайт", "сертификат", "почта", "домен"} {
		c := health.Check{Name: n, Level: level.OK, Text: "ок"}
		if n == bad {
			c.Level, c.Text = level.Bad, "плохо"
		}
		r.Checks = append(r.Checks, c)
	}
	health.SaveRows([]health.Row{r})
}

func levelOf(host, check string) level.Level {
	r, _ := health.SavedRow(host)
	return r.Get(check).Level
}

// Сертификат обновляет только свой сайт и только с порта 443; отказ - такая же беда, как в обычной проверке.
func TestCertAnswers(t *testing.T) {
	t.Setenv("TIM_STATE_DIR", t.TempDir())
	hosts := []string{"example.com", "www.example.com"}
	leaf := &inspect.CertInfo{Chain: []*x509.Certificate{{NotAfter: time.Now().Add(90 * 24 * time.Hour)}}}
	unverified := &inspect.CertInfo{Chain: leaf.Chain, VerifyErr: errors.New("unknown authority")}
	cert := func(port string, info *inspect.CertInfo, err error) certJSON {
		c := certJSON{Host: "Example.com", Port: port, check: health.CertOf("example.com", info, err)}
		c.check.At = time.Now()
		return c
	}
	for name, c := range map[string]struct {
		was  string
		data any
		err  error
		want level.Level
	}{
		"исправлен":        {"сертификат", cert("443", leaf, nil), nil, level.OK},
		"списком":          {"сертификат", certList{cert("8443", leaf, nil), cert("443", leaf, nil)}, nil, level.OK},
		"чужой порт":       {"сертификат", cert("8443", leaf, nil), nil, level.Bad},
		"не прошел":        {"", cert("443", unverified, nil), nil, level.Bad},
		"не получен":       {"", nil, certError{errors.New("x"), cert("443", nil, errors.New("refused"))}, level.Bad},
		"не получен чужой": {"", nil, certError{errors.New("x"), cert("8443", nil, errors.New("refused"))}, level.OK},
		"другая ошибка":    {"сертификат", nil, errors.New("x"), level.Bad},
	} {
		saveSite("example.com", c.was)
		saveSite("www.example.com", c.was)
		other := levelOf("www.example.com", "сертификат")
		var r *report.Report
		if c.data != nil {
			r = &report.Report{Data: c.data}
		}
		time.Sleep(time.Millisecond)
		for _, a := range Answers(r, c.err) {
			a.Check.At = time.Now()
			Keep(hosts, []Answer{a}, time.Now())
		}
		if got := levelOf("example.com", "сертификат"); got != c.want {
			t.Errorf("%s: %v, жду %v", name, got, c.want)
		}
		if levelOf("www.example.com", "сертификат") != other {
			t.Errorf("%s: задел соседний сайт", name)
		}
	}
}

// Регистрация - ответ реестра с его временем: кэш не становится свежей проверкой, а молчание не стирает срок.
func TestRegAnswers(t *testing.T) {
	t.Setenv("TIM_STATE_DIR", t.TempDir())
	hosts := []string{"example.com", "shop.example.com", "example.org"}
	d := &inspect.Domain{Expires: time.Now().Add(300 * 24 * time.Hour)}
	path := cache.Path(paths.State("whois"), "example.com")
	keep := func(d *inspect.Domain, err error) []string {
		var out []string
		for _, k := range Keep(hosts, regAnswer("example.com", d, err), time.Now()) {
			out = append(out, k.Host+" "+k.State)
		}
		return out
	}
	for _, h := range hosts {
		saveSite(h, "домен")
	}
	_ = cache.StoreAt(path, d, 0o644, time.Now().Add(-time.Hour))
	if got := keep(d, nil); !slices.Equal(got, []string{"example.com newer", "shop.example.com newer"}) || levelOf("example.com", "домен") != level.Bad {
		t.Errorf("ответ старше проверки: %v", got)
	}
	_ = cache.StoreAt(path, d, 0o644, time.Now().Add(-25*time.Hour))
	if got := keep(d, nil); !slices.Equal(got, []string{"example.com unknown", "shop.example.com unknown"}) || levelOf("example.com", "домен") != level.Bad {
		t.Errorf("просроченный кэш: %v", got)
	}
	if got := keep(nil, errors.New("x")); got[0] != "example.com unknown" || levelOf("example.com", "домен") != level.Bad {
		t.Errorf("реестр молчит: %v", got)
	}
	if got := keep(&inspect.Domain{}, nil); got != nil {
		t.Errorf("зона без срока: %v", got)
	}
	_ = cache.StoreAt(path, d, 0o644, time.Now())
	if got := keep(d, nil); got[1] != "shop.example.com taken" || levelOf("shop.example.com", "домен") != level.OK || levelOf("example.org", "домен") != level.Bad {
		t.Errorf("свежий ответ: %v", got)
	}
	// Обычная проверка началась раньше, а закончилась позже.
	late := health.RegOf(&inspect.Domain{Expires: time.Now().Add(24 * time.Hour)}, nil)
	late.At = time.Now().Add(-time.Minute)
	health.SaveRows([]health.Row{{Name: "example.com", Checks: []health.Check{late}}})
	if levelOf("example.com", "домен") != level.OK {
		t.Error("опоздавшая обычная проверка затерла свежую регистрацию")
	}
	_ = cache.StoreAt(path, d, 0o644, time.Now().Add(-12*time.Hour))
	if c := health.DomainReg("example.com"); time.Since(c.At) < 11*time.Hour {
		t.Errorf("вчерашний ответ реестра выдан за свежий: %v", c.At)
	}
}

// Отчет о поддомене несет регистрацию всего домена, но почту - только свою.
func TestDomainAnswers(t *testing.T) {
	t.Setenv("TIM_STATE_DIR", t.TempDir())
	about := domainAbout{regErr: errors.New("x"), mail: &inspect.Mail{At: time.Now()}}
	r := domainReport(&domaudit.Report{Domain: "shop.example.com"}, about, nil, time.Time{})
	var got []string
	for _, a := range Answers(&r, nil) {
		got = append(got, a.Check.Name+" "+a.Domain)
	}
	if !slices.Equal(got, []string{"домен example.com", "почта shop.example.com"}) {
		t.Error(got)
	}
	if data, err := report.Encode(r); err != nil || !strings.Contains(string(data), "shop.example.com") {
		t.Errorf("отчет не собрался: %v", err)
	}
}

func TestAsked(t *testing.T) {
	hosts := []string{"example.com", "shop.example.com", "example.org"}
	for line, want := range map[string]string{
		"mail example.com":           "почта: example.com shop.example.com",
		"mail shop.example.com":      "почта: ",
		"cert shop.example.com":      "сертификат: shop.example.com",
		"cert Example.com:443":       "сертификат: example.com",
		"cert example.com:8443":      ": ",
		"domain shop.example.com":    ": example.com shop.example.com",
		"domain --fast example.org":  ": example.org",
		"domain example.com --twins": ": ",
		"site example.com":           ": example.com",
		"audit example.com":          ": ",
		"http https://example.com":   ": ",
		"cert":                       ": ",
	} {
		check, about := Asked(strings.Fields(line), hosts)
		if got := check + ": " + strings.Join(about, " "); got != want {
			t.Errorf("%s: %q, жду %q", line, got, want)
		}
	}
}
