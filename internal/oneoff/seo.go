package oneoff

import (
	"bytes"
	"cmp"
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
	headName   = "H1"
	linkName   = "Canonical"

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
	target string // он же полным адресом, с учетом <base>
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
	case w.Guard != nil:
		p.Why = "Вместо страницы ответила защита " + w.Guard.Name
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
	if head := robots(w.Page.Robots); head != "" && w.Guard == nil {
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
	torn := tornIn(doc, in.Cut)
	put := func(to *Mark, n *html.Node, text string) {
		if to.State != Found && !torn(n) {
			if m := mark(text); m.State == Found {
				*to = m
			}
		}
	}
	var base, href string
	var walk func(n *html.Node, head bool)
	walk = func(n *html.Node, head bool) {
		if n.Type == html.ElementNode && n.Namespace == "" {
			switch n.Data {
			case "head":
				head = true
			case "template":
				return
			case "title":
				put(&p.Title, n, textOf(n))
			case "meta":
				switch strings.ToLower(strings.TrimSpace(attr(n, "name"))) {
				case "description":
					put(&p.Description, n, attr(n, "content"))
				case "robots":
					p.Robots = mark(strings.TrimPrefix(p.Robots.full+", "+strings.ToLower(attr(n, "content")), ", "))
				}
			case "base":
				base = cmp.Or(base, attr(n, "href"))
			case "link":
				// Вне head поисковики canonical не учитывают.
				if head && slices.Contains(strings.Fields(strings.ToLower(attr(n, "rel"))), "canonical") && p.Canonical.State != Found {
					put(&p.Canonical, n, attr(n, "href"))
					href = attr(n, "href")
				}
			case "h1":
				p.Heads++
				put(&p.H1, n, textOf(n))
			}
		}
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			walk(c, head)
		}
	}
	walk(doc, false)
	if href != "" {
		p.leads, p.target = leads(host, base, href)
	}
}

// tornIn: какой элемент прочитан не целиком. Обрыв посреди тега разборщик выбрасывает вместе с пометкой, и тогда
// недочитанным считается все, что могло остаться открытым.
func tornIn(doc *html.Node, cut bool) func(*html.Node) bool {
	if !cut {
		return func(*html.Node) bool { return false }
	}
	var marked func(n *html.Node) bool
	marked = func(n *html.Node) bool {
		if strings.Contains(n.Data, tornMark) || slices.ContainsFunc(n.Attr, func(a html.Attribute) bool { return strings.Contains(a.Key+a.Val, tornMark) }) {
			return true
		}
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			if marked(c) {
				return true
			}
		}
		return false
	}
	if marked(doc) {
		return marked
	}
	last := map[*html.Node]bool{}
	for n := doc; n != nil; n = n.LastChild {
		last[n] = true
	}
	return func(n *html.Node) bool { return last[n] }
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

// leads: относительная ссылка отсчитывается от <base>, если он на странице есть.
func leads(host, base, href string) (kind, target string) {
	from := &url.URL{Scheme: "https", Host: host, Path: "/"}
	if b, err := from.Parse(strings.TrimSpace(base)); err == nil {
		from = b
	}
	u, err := from.Parse(strings.TrimSpace(href))
	switch {
	case err != nil || u.Hostname() == "" || u.Scheme != "https" && u.Scheme != "http":
		return badLink, ""
	case !strings.EqualFold(u.Hostname(), host) || u.Port() != "" && u.Port() != "443":
		return otherSite, u.String()
	case (u.Path == "" || u.Path == "/") && u.RawQuery == "" && u.Scheme == "https":
		return sameHome, u.String()
	}
	return samePage, u.String()
}

// marks: признаки под именами, которыми их зовут в сравнении.
func (p *Page) marks() []named {
	robots := p.Robots
	if p.Cut && !p.Closed { // запрет мог стоять ниже прочитанного
		robots.State = Unknown
	}
	return []named{{"Заголовок страницы", p.Title}, {"Описание", p.Description}, {linkName, p.Canonical}, {robotsName, robots}, {headName, p.H1}}
}

func (m Mark) known() bool { return m.State == Found || m.State == Absent }

func (m Mark) length() string {
	return ui.Count(len([]rune(m.full)), "знак", "знака", "знаков")
}
