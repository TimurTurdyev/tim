package oneoff

import (
	"errors"
	"fmt"
	"maps"
	"net/http"
	"net/url"
	"slices"
	"strings"

	"github.com/TimurTurdyev/tim/internal/httpreq"
	"github.com/TimurTurdyev/tim/internal/webnet"
)

// askLimit: длиннее заголовки не примет ни один обычный сервер.
const askLimit = 32 << 10

const (
	pageTypes = "text/html,application/xhtml+xml,application/xml;q=0.9,*/*;q=0.8"
	ourTongue = "ru-RU,ru;q=0.9,en;q=0.8"
)

// Guises: кем можно представиться сайту. Первый - сам tim.
var Guises = []Guise{
	{ID: "tim", Name: "tim"},
	{ID: "safari", Name: "Safari", agent: "Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/605.1.15 (KHTML, like Gecko) Version/27.0 Safari/605.1.15"},
	{ID: "chrome", Name: "Chrome", agent: "Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/159.0.0.0 Safari/537.36"},
	{ID: "iphone", Name: "iPhone", agent: "Mozilla/5.0 (iPhone; CPU iPhone OS 18_7 like Mac OS X) AppleWebKit/605.1.15 (KHTML, like Gecko) Version/27.0 Mobile/15E148 Safari/604.1"},
}

var errNotPage = errors.New("это не открытие страницы, а отправка данных: скопируй запрос самой страницы")

// unasked: что браузер дописывает к своему запросу, а разовой проверке мешает: ответ пришел бы пустым или куском.
var unasked = []string{"If-None-Match", "If-Modified-Since", "If-Match", "If-Unmodified-Since", "If-Range", "Range", "Content-Type"}

// curlKeys: ключи curl, которые пишут браузеры, и частые свои. Пусто - ключ без значения. На незнакомом разбор кончается: молча
// пропустить его значило бы спросить сайт не о том.
var curlKeys = map[string]string{
	"-H": "header", "--header": "header", "-b": "Cookie", "--cookie": "Cookie", "-A": "User-Agent", "--user-agent": "User-Agent", "-e": "Referer", "--referer": "Referer",
	"-X": "method", "--request": "method", "--url": "url",
	"-d": "data", "--data": "data", "--data-raw": "data", "--data-binary": "data", "--data-ascii": "data", "--data-urlencode": "data", "--json": "data",
	"-F": "data", "--form": "data", "-T": "data", "--upload-file": "data",
	"--compressed": "", "-k": "", "--insecure": "", "-s": "", "--silent": "", "-S": "", "--show-error": "", "-L": "", "--location": "", "-i": "", "--include": "",
	"-v": "", "--verbose": "", "-g": "", "--globoff": "", "--http1.1": "", "--http2": "", "--http3": "",
}

// Guise: заголовки известного браузера. Скрипты страниц tim все равно не выполняет.
type Guise struct {
	ID   string `json:"id"`
	Name string `json:"name"`

	agent string
}

// Ask: как спросить сайт. Нулевое значение - как обычно. Значения своих заголовков живут только в памяти и уходят только в сам
// запрос: ни в итог, ни в отчет, ни в сообщения об ошибках они не попадают.
type Ask struct {
	guise Guise
	own   []httpreq.Field
}

// Asked: чем запрос отличался от обычного, без значений.
type Asked struct {
	As  string   `json:"as,omitempty"`
	Own []string `json:"own,omitempty"` // имена своих заголовков
}

// NewAsk: as - кто из Guises, каждая часть own - заголовки "Имя: значение" по строке или целиком команда curl из браузера.
func NewAsk(host, as string, own ...string) (Ask, error) {
	var a Ask
	i := slices.IndexFunc(Guises, func(g Guise) bool { return g.ID == as })
	switch {
	case as != "" && i < 0:
		return a, errors.New("представиться можно так: " + guiseNames())
	case i > 0:
		a.guise = Guises[i]
	}
	size := 0
	for _, part := range own {
		if size += len(part); size > askLimit {
			return a, errors.New("заголовков больше 32 КБ, сервер такие не примет")
		}
		if err := a.add(host, part); err != nil {
			return a, err
		}
	}
	return a, nil
}

func (a *Ask) add(host, text string) error {
	rows, copied, err := rowsOf(host, text)
	if err != nil {
		return err
	}
	for _, r := range rows {
		f, err := httpreq.Header(r[0], r[1])
		switch {
		case copied && (err != nil && httpreq.OwnHeader(r[0]) || slices.Contains(unasked, f.Name)):
			continue
		case err != nil:
			return err
		}
		if slices.ContainsFunc(a.own, func(o httpreq.Field) bool { return o.Name == f.Name }) {
			return fmt.Errorf("заголовок %s задан дважды", f.Name)
		}
		a.own = append(a.own, f)
	}
	return nil
}

func guiseNames() string {
	var out []string
	for _, g := range Guises {
		out = append(out, g.ID)
	}
	return strings.Join(out, ", ")
}

// rowsOf: пары из вписанного. copied - это команда curl: лишнее для нас в ней не ошибка.
func rowsOf(host, text string) (rows [][2]string, copied bool, err error) {
	if words := strings.Fields(text); len(words) > 0 && words[0] == "curl" {
		rows, err = curlRows(host, text)
		return rows, true, err
	}
	for line := range strings.Lines(text) {
		if line = strings.TrimSpace(line); line == "" {
			continue
		}
		name, value, ok := strings.Cut(line, ":")
		if !ok || name == "" {
			return nil, false, errors.New("заголовок пишется так: Имя: значение, каждый на своей строке")
		}
		rows = append(rows, [2]string{name, value})
	}
	return rows, false, nil
}

// curlRows: заголовки из "Скопировать как cURL" браузера. Чужому сайту их не отдаем.
func curlRows(host, text string) ([][2]string, error) {
	list, err := shellWords(text)
	if err != nil {
		return nil, err
	}
	var rows [][2]string
	var to []string
	for i := 1; i < len(list); i++ {
		key, value := list[i], ""
		if !strings.HasPrefix(key, "-") {
			to = append(to, key)
			continue
		}
		if len(key) > 2 && key[1] != '-' {
			key, value = key[:2], key[2:]
		}
		kind, known := curlKeys[key]
		switch {
		case !known:
			key, _, _ = strings.Cut(key, "=")
			return nil, errors.New("ключ curl " + plain(key) + " здесь не годится: оставь адрес, заголовки и cookie")
		case kind == "" && value != "": // -sSL - это -s -S -L
			list[i] = "-" + value
			i--
			continue
		case kind != "" && value == "":
			if i++; i == len(list) {
				return nil, errors.New("команда curl скопирована не до конца: после " + key + " ничего нет")
			}
			value = list[i]
		}
		switch kind {
		case "":
		case "url":
			to = append(to, value)
		case "header":
			if strings.HasPrefix(value, "@") {
				return nil, errors.New("заголовки из файла команда curl берет сама, а tim их не видит: впиши их сюда")
			}
			if name, v, ok := strings.Cut(value, ":"); ok && name != "" {
				rows = append(rows, [2]string{name, v})
			}
		case "data":
			return nil, errNotPage
		case "method":
			if !strings.EqualFold(value, "GET") {
				return nil, errNotPage
			}
		case "Cookie":
			if !strings.Contains(value, "=") {
				return nil, errors.New("в команде curl вместо cookie имя файла: впиши сами cookie")
			}
			rows = append(rows, [2]string{kind, value})
		default:
			rows = append(rows, [2]string{kind, value})
		}
	}
	return rows, sameHost(host, to)
}

// sameHost: в команде один адрес, и это проверяемый сайт. Чего не разобрали, то считаем чужим.
func sameHost(host string, to []string) error {
	var names []string
	for _, address := range to {
		name := curlHost(address)
		if name == "" {
			return errors.New("адрес в команде curl не разобрать: в браузере нужен пункт \"Скопировать как cURL\" для bash")
		}
		names = append(names, name)
	}
	switch {
	case len(names) == 0:
		return errors.New("в команде curl нет адреса: скопируй ее целиком")
	case len(names) > 1:
		return errors.New("в команде curl несколько адресов, а нужен один")
	case !strings.EqualFold(names[0], host) && !strings.EqualFold(names[0], Show(host)):
		return errors.New("эта команда curl обращается к " + plain(names[0]) + ", а проверяется " + Show(host) + ": чужие заголовки не отправляю")
	}
	return nil
}

// curlHost: имя из адреса, как его понял бы curl: без схемы - тоже адрес, а путь бывает любым.
func curlHost(address string) string {
	scheme, rest, ok := strings.Cut(address, "://")
	if !ok {
		scheme, rest = "https", address
	}
	if scheme = strings.ToLower(scheme); scheme != "http" && scheme != "https" {
		return ""
	}
	if i := strings.IndexAny(rest, "/?#"); i >= 0 {
		rest = rest[:i]
	}
	u, err := url.Parse("https://" + rest)
	if err != nil {
		return ""
	}
	return strings.TrimSuffix(u.Hostname(), ".")
}

// shellWords делит команду на слова, как sh: кавычки, обратная черта и $'...', которым браузер пишет особые знаки.
func shellWords(text string) ([]string, error) {
	var out []string
	var word strings.Builder
	open, quote := false, byte(0) // quote: ', " или $ для $'...'
	for i := 0; i < len(text); i++ {
		c := text[i]
		switch {
		case quote == '\'' && c == '\'', quote == '$' && c == '\'', quote == '"' && c == '"':
			quote = 0
		case quote == '$' && c == '\\' && i+1 < len(text):
			i++
			i += ansi(&word, text[i:])
		case quote == '"' && c == '\\' && i+1 < len(text) && strings.IndexByte("\"\\$`\n", text[i+1]) >= 0:
			if i++; text[i] != '\n' {
				word.WriteByte(text[i])
			}
		case quote != 0:
			word.WriteByte(c)
		case c == '\\' && i+1 < len(text):
			if i++; text[i] != '\n' {
				open = true
				word.WriteByte(text[i])
			}
		case c == '\'' || c == '"':
			open, quote = true, c
		case c == '$' && i+1 < len(text) && text[i+1] == '\'':
			i++
			open, quote = true, '$'
		case c == ' ' || c == '\t' || c == '\n' || c == '\r':
			if open {
				out = append(out, word.String())
				word.Reset()
				open = false
			}
		default:
			open = true
			word.WriteByte(c)
		}
	}
	if quote != 0 {
		return nil, errors.New("команда curl скопирована не до конца: кавычка не закрыта")
	}
	if open {
		out = append(out, word.String())
	}
	return out, nil
}

// ansi пишет знак после обратной черты в $'...' и говорит, сколько лишних байт прочитал.
func ansi(word *strings.Builder, rest string) int {
	if c := rest[0]; c >= '0' && c <= '7' { // Safari так пишет восклицательный знак
		n, r := 0, rune(0)
		for ; n < 3 && n < len(rest) && rest[n] >= '0' && rest[n] <= '7'; n++ {
			r = r<<3 | rune(rest[n]-'0')
		}
		word.WriteRune(r)
		return n - 1
	}
	size := map[byte]int{'u': 4, 'x': 2}[rest[0]]
	if size == 0 {
		word.WriteString(map[byte]string{'n': "\n", 't': "\t", 'r': "\r"}[rest[0]])
		if strings.IndexByte("ntr", rest[0]) < 0 {
			word.WriteByte(rest[0])
		}
		return 0
	}
	var r rune
	n := 1
	for ; n <= size && n < len(rest); n++ {
		d := strings.IndexByte("0123456789abcdef", rest[n]|0x20)
		if d < 0 {
			break
		}
		r = r<<4 | rune(d)
	}
	word.WriteRune(r)
	return n - 1
}

func (a Ask) header() http.Header {
	h := http.Header{}
	if a.guise.agent != "" {
		webnet.Dress(h)
		h.Set("User-Agent", a.guise.agent)
		h.Set("Accept", pageTypes)
		h.Set("Accept-Language", ourTongue)
		h.Set("Sec-Fetch-Dest", "document")
		h.Set("Sec-Fetch-Mode", "navigate")
		h.Set("Sec-Fetch-Site", "none")
		h.Set("Upgrade-Insecure-Requests", "1")
	}
	for _, f := range a.own {
		h[f.Name] = []string{f.Value}
	}
	return h
}

// Asked: nil, если запрос был обычным.
func (a Ask) Asked() *Asked {
	if a.guise.agent == "" && len(a.own) == 0 {
		return nil
	}
	out := &Asked{}
	if a.guise.agent != "" {
		out.As = a.guise.Name
	}
	for _, f := range a.own {
		out.Own = append(out.Own, f.Name)
	}
	return out
}

func (a Ask) same(b Ask) bool { return maps.EqualFunc(a.header(), b.header(), slices.Equal) }

// Words: чем запрос отличался от обычного.
func (a *Asked) Words() string {
	switch {
	case a == nil:
		return "обычный запрос tim"
	case len(a.Own) == 0:
		return "представились как " + a.As
	}
	own := "свои заголовки: " + strings.Join(a.Own, ", ")
	if a.As == "" {
		return own
	}
	return "представились как " + a.As + ", " + own
}
