package sites

import (
	"errors"
	"fmt"
	"net/netip"
	"net/url"
	"slices"
	"strings"

	"golang.org/x/net/idna"

	"github.com/TimurTurdyev/tim/internal/config"
	"github.com/TimurTurdyev/tim/internal/netinfo"
	"github.com/TimurTurdyev/tim/internal/safefile"
	"github.com/TimurTurdyev/tim/internal/tomlist"
	"github.com/TimurTurdyev/tim/internal/ui"
)

const (
	listKey = "sites"
	// maxDiff: больше такого числа строк разница не считается - значит, поменялось не то.
	maxDiff = 2000
	// ListRestoreNote: что еще сделает команда возврата.
	ListRestoreNote = "вернет весь файл настроек tim, каким он был до этой правки: более поздние правки тоже пропадут"
)

var (
	names = idna.New(idna.MapForLookup(), idna.BidiRule(), idna.StrictDomainName(true), idna.VerifyDNSLength(true))

	errSameList = errors.New("ничего не меняется")
)

// ListDiff: строка разницы, знак - минус или плюс.
type ListDiff struct {
	Line int    `json:"line"`
	Sign string `json:"sign"`
	Text string `json:"text"`
}

// ListPlan: что станет со списком сайтов в конфиге. Host пустой - сайт Was уходит, Was пустой - Host добавляется.
type ListPlan struct {
	Host  string     `json:"host,omitempty"`
	Was   string     `json:"was,omitempty"`
	File  string     `json:"file"`
	Diff  []ListDiff `json:"diff"`
	Code  string     `json:"code"`
	Notes []string   `json:"notes,omitempty"`

	old  safefile.File
	next []byte
	gone []string // под какими именами сайт был в списке
}

// CleanSite: имя сайта так, как оно лежит в списке. Проверяется только корень по https, поэтому лишнее в адресе не
// отбрасывается молча, а называется.
func CleanSite(in string) (string, error) {
	in = strings.TrimSpace(in)
	if in == "" {
		return "", errors.New("впиши имя сайта, например example.com")
	}
	full := in
	if !strings.Contains(in, "://") {
		full = "https://" + in
	}
	u, err := url.Parse(full)
	switch {
	case err != nil || u.Host == "":
		return "", errors.New("не похоже на имя сайта")
	case u.Scheme != "https":
		return "", fmt.Errorf("tim проверяет сайты по https, а здесь %s. Впиши одно имя: %s", u.Scheme, u.Hostname())
	case u.User != nil:
		return "", errors.New("вход и пароль в адресе не нужны: впиши одно имя сайта")
	case u.Port() != "" && u.Port() != "443" || strings.HasSuffix(u.Host, ":"):
		return "", errors.New("tim проверяет сайты на порту 443, другой порт в списке не хранится")
	case u.Path != "" && u.Path != "/" || u.RawQuery != "" || u.ForceQuery || strings.Contains(full, "#"):
		return "", fmt.Errorf("проверяется главная страница сайта, путь и параметры в списке не хранятся. Впиши одно имя: %s", u.Hostname())
	}
	host, err := names.ToASCII(strings.TrimSuffix(u.Hostname(), "."))
	if _, ip := netip.ParseAddr(strings.Trim(u.Hostname(), "[]")); ip == nil {
		return "", errors.New("Впиши доменное имя сайта")
	}
	zone := host[strings.LastIndex(host, ".")+1:]
	switch {
	case err != nil || strings.Trim(zone, "0123456789") == "":
		return "", errors.New("не похоже на имя сайта")
	case localHost(host):
		return "", errors.New("это имя видно только в своей сети, такие сайты tim снаружи не проверяет")
	}
	return host, nil
}

// PlanList: убрать was, добавить host или заменить одно другим. В сеть не ходит и ничего не пишет.
func PlanList(host, was string) (ListPlan, error) {
	place := config.Place()
	p := ListPlan{Was: was, File: place.Name}
	if host != "" || was == "" {
		clean, err := CleanSite(host)
		if err != nil {
			return p, err
		}
		p.Host = clean
	}
	f, err := place.ReadOrNone()
	if err != nil {
		return p, fmt.Errorf("%s не прочитан: %w", place.Name, err)
	}
	if f.Hand != "" {
		return p, fmt.Errorf("%s, поэтому tim его не правит: поправь список sites руками", f.Hand)
	}
	p.old = f
	cfg, err := config.Parse(f.Data)
	if err != nil {
		return p, fmt.Errorf("%s не разобран, сначала поправь его: %w", place.Name, err)
	}
	list, err := tomlist.Read(f.Data, listKey)
	if err != nil {
		return p, err
	}
	if p.next, err = p.change(list, cfg); err != nil {
		return p, err
	}
	if p.Diff, err = lineDiff(string(f.Data), string(p.next)); err != nil {
		return p, err
	}
	if f.Absent() {
		p.Notes = append(p.Notes, "Файла настроек еще нет, он появится с этим списком")
	}
	p.Code = f.Code(p.next)
	return p, nil
}

func (p *ListPlan) change(list tomlist.List, cfg *config.Config) ([]byte, error) {
	items := list.Items
	if !list.Set {
		hosts, odd := readList(cfg)
		items = hosts
		for _, o := range odd {
			items = append(items, o.Item)
		}
		if len(items) > 0 {
			p.Notes = append(p.Notes, "Список до сих пор брался из старых [[project]]. Теперь он записан в sites, и дальше tim смотрит только туда")
		}
	}
	drop, swap := map[int]bool{}, map[int]string{}
	var kept []string
	for i, item := range items {
		switch {
		case p.Was != "" && sameSite(item, p.Was):
			p.gone = append(p.gone, listed(item))
			if p.Host != "" && len(swap) == 0 {
				swap[i] = p.Host
				kept = append(kept, p.Host)
			} else {
				drop[i] = true
			}
		case p.Host != "" && sameSite(item, p.Host):
			return nil, fmt.Errorf("%s уже есть в списке", p.Host)
		default:
			kept = append(kept, item)
		}
	}
	var add []string
	switch {
	case p.Was == "":
		add = []string{p.Host}
	case len(p.gone) == 0:
		return nil, fmt.Errorf("%s в списке уже нет", p.Was)
	case len(p.gone) == 1 && len(swap) == 1 && slices.Contains(items, p.Host):
		return nil, errSameList
	}
	if !list.Set {
		return list.Write(nil, nil, append(kept, add...))
	}
	return list.Write(drop, swap, add)
}

// ApplyList записывает показанную правку. Ответы убранного сайта, которые еще в пути, после этого не записываются.
func ApplyList(host, was, code string) (safefile.Done, error) {
	var p ListPlan
	done, err := config.Place().Apply(code, func() (safefile.Change, error) {
		var err error
		p, err = PlanList(host, was)
		return safefile.Change{Old: p.old, Next: p.next, Code: p.Code}, err
	})
	if err != nil {
		return done, err
	}
	for _, h := range p.gone {
		if h != p.Host {
			err = errors.Join(err, Forget(h))
		}
	}
	if err != nil {
		return done, fmt.Errorf("список записан, но ответ, который уже в пути, может попасть в историю: %w", err)
	}
	return done, nil
}

// Odd: запись списка, которую tim не проверяет. Host - имя без остального, Why - что с ней не так.
type Odd struct {
	Item string `json:"item"`
	Host string `json:"host"`
	Why  string `json:"why"`
}

// readList: сайты списка в одном виде и без повторов. Адрес с портом или путем не обрезается до имени: проверялось бы не
// то, что записано.
func readList(cfg *config.Config) (hosts []string, odd []Odd) {
	for _, item := range cfg.SiteList() {
		host, err := CleanSite(item)
		name, _ := netinfo.HostPort(item, "")
		switch {
		case err == nil && !slices.Contains(hosts, host):
			hosts = append(hosts, host)
		case err != nil && item != "" && !localHost(name):
			odd = append(odd, Odd{item, ui.Plain(name), err.Error()})
		}
	}
	return hosts, odd
}

// OddOnes: записи списка, которые не проверяются.
func OddOnes(cfg *config.Config) []Odd {
	_, odd := readList(cfg)
	return odd
}

func tellOdd(cfg *config.Config) {
	for _, o := range OddOnes(cfg) {
		ui.Aside(ui.Warn, "в списке sites не проверяется "+o.Host+": "+o.Why+". Поправь запись в "+config.Place().Name)
	}
}

// listed: под каким именем строку списка видно в разделе Веб.
func listed(item string) string {
	if h, err := CleanSite(item); err == nil {
		return h
	}
	return item
}

func sameSite(item, host string) bool { return item == host || listed(item) == listed(host) }

// lineDiff: какие строки ушли и какие появились.
func lineDiff(a, b string) ([]ListDiff, error) {
	x, y := lines(a), lines(b)
	from := 0
	for from < min(len(x), len(y)) && x[from] == y[from] {
		from++
	}
	n, m := len(x), len(y)
	for n > from && m > from && x[n-1] == y[m-1] {
		n, m = n-1, m-1
	}
	x, y = x[from:n], y[from:m]
	if len(x) > maxDiff || len(y) > maxDiff {
		return nil, errors.New("правка задевает слишком много строк, поправь список sites руками")
	}
	common := make([][]int, len(x)+1)
	for i := range common {
		common[i] = make([]int, len(y)+1)
	}
	for i := len(x) - 1; i >= 0; i-- {
		for j := len(y) - 1; j >= 0; j-- {
			if x[i] == y[j] {
				common[i][j] = common[i+1][j+1] + 1
			} else {
				common[i][j] = max(common[i+1][j], common[i][j+1])
			}
		}
	}
	var out []ListDiff
	for i, j := 0, 0; i < len(x) || j < len(y); {
		switch {
		case i < len(x) && j < len(y) && x[i] == y[j]:
			i, j = i+1, j+1
		case j == len(y) || i < len(x) && common[i+1][j] >= common[i][j+1]:
			out = append(out, ListDiff{from + i + 1, "-", ui.Plain(x[i])})
			i++
		default:
			out = append(out, ListDiff{from + j + 1, "+", ui.Plain(y[j])})
			j++
		}
	}
	return out, nil
}

func lines(s string) []string {
	s = strings.TrimSuffix(strings.ReplaceAll(s, "\r\n", "\n"), "\n")
	if s == "" {
		return nil
	}
	return strings.Split(s, "\n")
}
