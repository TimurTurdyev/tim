package oneoff

import (
	"bytes"
	"io"
	"net/url"
	"slices"
	"strings"

	"golang.org/x/net/html"
	"golang.org/x/net/html/charset"

	"github.com/TimurTurdyev/tim/internal/reach"
	"github.com/TimurTurdyev/tim/internal/ui"
)

const (
	// pageBytes: сколько главной читается ради заголовка, описания и h1. Страницу длиннее дочитывать незачем.
	pageBytes = 1 << 20
	markRunes = 300
)

// Куда указывает canonical.
const (
	sameHome  = "home"
	samePage  = "page"
	otherSite = "site"
	badLink   = "bad"

	robotsName = "Robots"

	tornMark = "\ue000tim-cut\ue000" // дописывается к оборванной странице: где он окажется, там она и кончилась
)

// Page: что главная говорит поиску. Why - почему страницы нет; тогда об остальном ничего не известно.
type Page struct {
	Why         string `json:"why,omitempty"`
	Cut         bool   `json:"cut,omitempty"` // прочитано только начало
	Title       Mark   `json:"title"`
	Description Mark   `json:"description"`
	Canonical   Mark   `json:"canonical"`
	Robots      Mark   `json:"robots"`
	H1          Mark   `json:"h1"`
	Heads       int    `json:"h1_count"`
	Closed      bool   `json:"noindex,omitempty"` // просит не показывать себя в поиске

	leads  string // куда указывает canonical
	failed bool   // страницу не прочитали, хотя она могла быть
}

type named struct {
	name string
	mark Mark
}

// Mark: один признак страницы - есть, нет или не узнали.
type Mark struct {
	State string `json:"state"`
	Text  string `json:"text,omitempty"`

	full string // Text без сокращения: выводы и сравнение - по нему
}

// pageOf: nil, если до ответа не дошло.
func pageOf(host string, w *reach.Result) *Page {
	if w == nil || w.Status == 0 || w.Page == nil {
		return nil
	}
	p := &Page{}
	switch {
	case w.Status/100 == 3:
		p.Why = "Сервер отправил на другой адрес вместо страницы. Туда проверка не ходила"
	case w.Status/100 != 2:
		p.Why = "Сервер ответил кодом " + w.Brief + ", это не главная страница"
	case !w.Page.HTML:
		p.Why = "Сервер ответил не страницей HTML"
	case len(bytes.TrimSpace(w.Page.Data)) == 0:
		p.Why, p.failed = "Страница пришла пустой", w.Page.Cut
		if p.failed {
			p.Why = "Страница не дочиталась"
		}
	}
	for _, m := range []*Mark{&p.Title, &p.Description, &p.Canonical, &p.Robots, &p.H1} {
		m.State = Unknown
	}
	if p.Why == "" {
		p.read(host, w.Page)
	}
	if head := robots(w.Page.Robots); head != "" {
		p.Robots = mark(strings.TrimPrefix(p.Robots.full+"; в заголовке ответа: "+head, "; "))
	}
	p.Closed = closes(p.Robots.full)
	return p
}

func mark(text string) Mark {
	text = strings.Join(strings.Fields(plain(text)), " ")
	if text == "" {
		return Mark{State: Absent}
	}
	m := Mark{State: Found, Text: text, full: text}
	if r := []rune(text); len(r) > markRunes {
		m.Text = string(r[:markRunes]) + "..."
	}
	return m
}

func (p *Page) read(host string, in *reach.Page) {
	p.Cut = in.Cut
	var r io.Reader = bytes.NewReader(in.Data)
	if c, err := charset.NewReader(r, in.Type); err == nil {
		r = c
	}
	if in.Cut {
		r = io.MultiReader(r, strings.NewReader(tornMark))
	}
	doc, err := html.Parse(r)
	if err != nil {
		p.Why, p.failed = "Разметку страницы разобрать не удалось", true
		return
	}
	p.Title, p.Description, p.Canonical, p.Robots, p.H1 = Mark{State: Absent}, Mark{State: Absent}, Mark{State: Absent}, Mark{State: Absent}, Mark{State: Absent}
	if in.Cut {
		p.Title.State, p.Description.State, p.Canonical.State, p.Robots.State, p.H1.State = Unknown, Unknown, Unknown, Unknown, Unknown
	}
	put := func(to *Mark, text string) {
		// Элемент, на котором страница оборвалась, прочитан не целиком.
		if to.State != Found && !strings.Contains(text, tornMark) {
			if m := mark(text); m.State == Found {
				*to = m
			}
		}
	}
	var walk func(n *html.Node, head bool)
	walk = func(n *html.Node, head bool) {
		if n.Type == html.ElementNode && n.Namespace == "" {
			switch n.Data {
			case "head":
				head = true
			case "template":
				return
			case "title":
				put(&p.Title, textOf(n))
			case "meta":
				switch strings.ToLower(strings.TrimSpace(attr(n, "name"))) {
				case "description":
					put(&p.Description, attr(n, "content"))
				case "robots":
					p.Robots = mark(strings.TrimPrefix(p.Robots.full+", "+strings.ToLower(attr(n, "content")), ", "))
				}
			case "link":
				// Вне head поисковики canonical не учитывают.
				if head && slices.Contains(strings.Fields(strings.ToLower(attr(n, "rel"))), "canonical") && p.Canonical.State != Found {
					put(&p.Canonical, attr(n, "href"))
					p.leads = leads(host, attr(n, "href"))
				}
			case "h1":
				p.Heads++
				put(&p.H1, textOf(n))
			}
		}
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			walk(c, head)
		}
	}
	walk(doc, false)
}

func attr(n *html.Node, name string) string {
	for _, a := range n.Attr {
		if a.Key == name {
			return a.Val
		}
	}
	return ""
}

func textOf(n *html.Node) string {
	if n.Type == html.TextNode {
		return n.Data
	}
	if n.Data == "img" {
		return " " + attr(n, "alt") + " "
	}
	var b strings.Builder
	for c := n.FirstChild; c != nil; c = c.NextSibling {
		b.WriteString(textOf(c))
	}
	return b.String()
}

// robots: X-Robots-Tag без строк, обращенных к одному роботу: "googlebot: noindex" о прочих не говорит.
func robots(list []string) string {
	var out []string
	for _, line := range list {
		who, _, named := strings.Cut(line, ":")
		if who = strings.ToLower(strings.TrimSpace(who)); named && !strings.Contains(who, ",") && !strings.HasPrefix(who, "max-") && who != "unavailable_after" {
			continue
		}
		out = append(out, strings.ToLower(strings.TrimSpace(line)))
	}
	return strings.Join(out, ", ")
}

func closes(text string) bool {
	return slices.ContainsFunc(strings.FieldsFunc(strings.ToLower(text), func(r rune) bool { return r == ',' || r == ' ' || r == ';' }), func(w string) bool {
		return w == "noindex" || w == "none"
	})
}

func leads(host, href string) string {
	base := &url.URL{Scheme: "https", Host: host, Path: "/"}
	u, err := base.Parse(strings.TrimSpace(href))
	switch {
	case err != nil || u.Hostname() == "" || u.Scheme != "https" && u.Scheme != "http":
		return badLink
	case !strings.EqualFold(u.Hostname(), host) || u.Port() != "" && u.Port() != "443":
		return otherSite
	case (u.Path == "" || u.Path == "/") && u.RawQuery == "" && u.Scheme == "https":
		return sameHome
	}
	return samePage
}

// marks: признаки под именами, которыми их зовут в сравнении.
func (p *Page) marks() []named {
	robots := p.Robots
	if p.Cut && !p.Closed { // запрет мог стоять ниже прочитанного
		robots.State = Unknown
	}
	return []named{{"Заголовок страницы", p.Title}, {"Описание", p.Description}, {"Canonical", p.Canonical}, {robotsName, robots}, {"H1", p.H1}}
}

func (m Mark) known() bool { return m.State == Found || m.State == Absent }

func (m Mark) length() string {
	return ui.Count(len([]rune(m.full)), "знак", "знака", "знаков")
}
