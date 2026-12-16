package httpreq

import (
	"net/url"
	"slices"
	"strings"
)

// Dropped: что из шаблона не попадет на диск, словами.
type Dropped []string

// Keep: шаблон, каким его можно хранить. Секретные значения убраны, ссылки {{имя}} на них остаются.
func Keep(t Template) (Template, Dropped) {
	var out Dropped
	safe := func(s, what string) string {
		if s == "" || kept(s) {
			return s
		}
		out = append(out, what)
		return ""
	}
	rows := func(list []Pair, header bool) []Pair {
		list = slices.Clone(list)
		list = slices.DeleteFunc(list, func(p Pair) bool { return p.Name == "" && p.Value == "" })
		for i, p := range list {
			switch {
			case header && (p.Secret || SecretName(p.Name)):
				list[i].Value, list[i].Secret = safe(p.Value, "значение заголовка "+p.Name), true
			case p.Secret:
				list[i].Value = safe(p.Value, "значение параметра "+p.Name)
			}
		}
		return list
	}
	t.URL = strings.TrimSpace(t.URL)
	t.Query, t.Headers = rows(t.Query, false), rows(t.Headers, true)
	switch t.Auth.Kind {
	case "":
		t.Auth = Auth{}
	case AuthBasic:
		t.Auth = Auth{Kind: AuthBasic, User: safe(t.Auth.User, "имя для Basic"), Value: safe(t.Auth.Value, "пароль")}
	case AuthKey:
		t.Auth = Auth{Kind: AuthKey, Header: orUsual(t.Auth.Header), Value: safe(t.Auth.Value, "ключ")}
	default:
		t.Auth = Auth{Kind: t.Auth.Kind, Value: safe(t.Auth.Value, "токен")}
	}
	if t.BodyKind == "" {
		t.Body = ""
	}
	return t, out
}

func kept(s string) bool {
	_, ref := Ref(s)
	return ref || schemeRe.MatchString(strings.TrimSpace(s))
}

// Doubts: литералы, похожие на секрет по имени параметра. Их сохранят, поэтому о них говорят заранее.
func Doubts(t Template) []string {
	var out []string
	look := func(name, value string) {
		if value != "" && !strings.Contains(value, "{{") && (SecretName(name) || slices.Contains([]string{"key", "auth", "pass", "sig", "pwd", "code"}, strings.ToLower(name))) && !slices.Contains(out, name) {
			out = append(out, name)
		}
	}
	for _, p := range t.Query {
		if !p.Secret {
			look(p.Name, p.Value)
		}
	}
	if _, query, ok := strings.Cut(t.URL, "?"); ok {
		for _, one := range strings.Split(query, "&") {
			name, value, _ := strings.Cut(one, "=")
			if plain, err := url.QueryUnescape(name); err == nil {
				look(plain, value)
			}
		}
	}
	return out
}

// CheckKept: можно ли записать шаблон: виды, пределы и адрес без пароля.
func CheckKept(t Template) error {
	if err := t.check(); err != nil {
		return err
	}
	if t.URL == "" {
		return fault("url", "впиши адрес")
	}
	return CheckURLText(t.URL)
}
