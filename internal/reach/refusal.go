package reach

import (
	"cmp"
	"io"
	"net/http"
	"regexp"
	"slices"
	"strings"
)

// refusalLimit: сколько байт страницы ошибки прочитать. Стандартные страницы короче двух килобайт.
const refusalLimit = 8 << 10

// Короткие ответы самого PHP: до кода сайта дело не дошло.
const (
	NoScript = "script" // скрипт не найден
	NoOpen   = "open"   // скрипт есть в запросе, но PHP его не открыл
	NoAccess = "access" // скрипт читать не дали
)

var (
	phpSays = map[string]string{"File not found.": NoScript, "No input file specified.": NoOpen, "Access denied.": NoAccess}
	stock   = []struct {
		re  *regexp.Regexp
		who string
	}{
		{regexp.MustCompile(`(?i)<center><h1>\d{3} [^<]*</h1></center>\s*(?:<center>[^<]*</center>\s*)?<hr><center>(?:nginx|openresty|angie|tengine)[^<]*</center>`), "nginx"},
		{regexp.MustCompile(`(?is)<!DOCTYPE HTML PUBLIC "-//IETF//DTD HTML 2\.0//EN">.*<title>\d{3} [^<]*</title>.*<h1>[^<]*</h1>`), "apache"},
		// Так начинаются и чужие страницы, поэтому новая страница Apache сверяется до первого абзаца.
		{regexp.MustCompile(`^<!DOCTYPE HTML PUBLIC "-//W3C//DTD HTML 4\.01//EN" "http://www\.w3\.org/TR/html4/strict\.dtd">\s*<html><head>\s*<title>\d{3} [^<]*</title>\s*</head><body>\s*<h1>[^<]*</h1>\s*<p>`), "apache"},
	}
)

// Refusal: что пришло вместо страницы. Stock - чья это стандартная страница ошибки: nginx, apache; пусто - своя.
// Said - короткий ответ PHP, Auth - каким входом закрыта страница: basic, bearer. Empty - ответ без тела.
// Passed - по заголовкам видно, что Caddy взял ответ у приложения, а не отвечал сам; без пометки может быть и так и так.
type Refusal struct {
	Stock, Said, Auth string
	Empty, Passed     bool
}

// Own: страницу ошибки собрал сам сайт.
func (r *Refusal) Own() bool { return r != nil && r.Stock == "" && r.Said == "" && !r.Empty }

func readRefusal(resp *http.Response) *Refusal {
	out := &Refusal{}
	auth, _, _ := strings.Cut(strings.TrimSpace(resp.Header.Get("WWW-Authenticate")), " ")
	out.Auth = strings.ToLower(auth)
	// Новый Caddy пишет себя в Via, старый оставляет рядом со своим Server и тот, что прислало приложение.
	servers := resp.Header.Values("Server")
	out.Passed = slices.ContainsFunc(resp.Header.Values("Via"), func(v string) bool { return strings.HasSuffix(v, " Caddy") }) ||
		len(servers) > 1 && slices.Contains(servers, "Caddy")
	data, err := io.ReadAll(io.LimitReader(resp.Body, refusalLimit))
	if err != nil && len(data) == 0 {
		return nil
	}
	text := strings.TrimSpace(string(data))
	out.Empty, out.Said = text == "", phpSays[text]
	for _, s := range stock {
		if s.re.MatchString(text) {
			out.Stock = cmp.Or(out.Stock, s.who)
		}
	}
	return out
}
