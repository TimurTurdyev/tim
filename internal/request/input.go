package request

import (
	"context"
	"errors"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/TimurTurdyev/tim/internal/httpreq"
	"github.com/TimurTurdyev/tim/internal/reqbook"
	"github.com/TimurTurdyev/tim/internal/ui"
)

// input: флаги одной команды.
type input struct {
	query, headers               []string
	body, jsonBody, textBody     string
	auth, user, authFile         string
	vars, secrets, secretHeaders []string
	env, out, snapshot           string
	timeout                      time.Duration
	raw, showHeaders, fail       bool
}

// source: откуда взять секрет. Пустой путь - спросить.
type source struct{ name, path string }

func sources(list []string, what string) ([]source, error) {
	var out []source
	for _, s := range list {
		name, path, given := strings.Cut(s, "=")
		if name = strings.TrimSpace(name); name == "" || given && path == "" {
			return nil, reject(what + ": нужно имя=файл, имя=- или одно имя")
		}
		if slices.ContainsFunc(out, func(x source) bool { return strings.EqualFold(x.name, name) }) {
			return nil, reject(what + ": одно имя названо дважды")
		}
		out = append(out, source{name, path})
	}
	return out, nil
}

// oneStdin: поток один, второй раз читать нечего.
func (in *input) oneStdin() error {
	n := 0
	for _, p := range []string{in.body, in.jsonBody, in.textBody, in.authFile} {
		if p == "-" {
			n++
		}
	}
	for _, s := range slices.Concat(in.secrets, in.secretHeaders) {
		if strings.HasSuffix(s, "=-") {
			n++
		}
	}
	if n > 1 {
		return reject("stdin один, а нужен дважды: подай остальное файлами")
	}
	return nil
}

// template: шаблон из слов и флагов команды. Секретов в нем быть не может.
func (in *input) template(ctx context.Context, args []string) (httpreq.Template, error) {
	t := httpreq.Template{}
	switch len(args) {
	case 1:
		t.URL = args[0]
	case 2:
		t.Method, t.URL = strings.ToUpper(args[0]), args[1]
		if !slices.Contains(httpreq.Methods, t.Method) {
			return t, reject("первым идет метод: " + strings.Join(httpreq.Methods, ", ") + ". Действия раздела: tim request --help")
		}
	default:
		return t, reject("нужен метод и адрес. Тело и заголовки - флагами, адрес с & и {{ возьми в одинарные кавычки")
	}
	for _, q := range in.query {
		name, value, given := strings.Cut(q, "=")
		if name == "" {
			return t, reject("--query: нужно имя=значение")
		}
		t.Query = append(t.Query, httpreq.Pair{Name: name, Value: value, Bare: !given})
	}
	for _, h := range in.headers {
		name, value, ok := strings.Cut(h, ":")
		if !ok || strings.TrimSpace(name) == "" {
			return t, reject("--header: нужно \"Имя: значение\"")
		}
		t.Headers = append(t.Headers, httpreq.Pair{Name: strings.Trim(name, " \t"), Value: strings.Trim(value, " \t")})
	}
	if err := in.fillAuth(&t); err != nil {
		return t, err
	}
	if err := in.fillBody(ctx, &t); err != nil {
		return t, err
	}
	if t.Method == "" {
		t.Method = "GET"
		if t.BodyKind != "" || in.body != "" {
			t.Method = "POST"
		}
	}
	if err := httpreq.CheckURLText(t.URL); err != nil {
		return t, reject(err.Error())
	}
	if _, lost := httpreq.Keep(t); len(lost) > 0 {
		return t, reject("секрет в команде остается в истории оболочки: " + strings.Join(lost, ", ") + ". Напиши ссылку {{имя}} и дай значение через --secret, или --secret-header Имя")
	}
	if names := httpreq.Doubts(t); len(names) > 0 {
		ui.Aside(ui.Warn, "Похоже на секрет в параметрах: "+httpreq.Printable(strings.Join(names, ", "))+". Команда остается в истории оболочки, лучше {{имя}} и --secret")
	}
	return t, nil
}

func (in *input) fillAuth(t *httpreq.Template) error {
	kind, header, _ := strings.Cut(in.auth, ":")
	switch {
	case in.auth == "" && in.user != "":
		return reject("--user нужен вместе с --auth basic")
	case !slices.Contains([]string{"", httpreq.AuthBearer, httpreq.AuthBasic, httpreq.AuthKey}, kind), header != "" && kind != httpreq.AuthKey:
		return reject("--auth: bearer, basic, key или key:Имя-Заголовка. Сам секрет сюда не пишется")
	}
	t.Auth = httpreq.Auth{Kind: kind, Header: header}
	if kind == httpreq.AuthBasic {
		// Имя из флага и так в истории оболочки; в шаблон на диск оно не попадет.
		if _, ref := httpreq.Ref(in.user); ref {
			t.Auth.User = in.user
		}
	}
	return nil
}

func (in *input) fillBody(ctx context.Context, t *httpreq.Template) error {
	given := 0
	for _, p := range []string{in.body, in.jsonBody, in.textBody} {
		if p != "" {
			given++
		}
	}
	if given > 1 {
		return reject("--body, --json-body и --text-body - по одному за раз")
	}
	path, kind := in.jsonBody, httpreq.BodyJSON
	if in.textBody != "" {
		path, kind = in.textBody, httpreq.BodyText
	}
	if path == "" {
		return nil
	}
	b, err := readInput(ctx, path, httpreq.MaxText)
	if err != nil {
		return refuse("тело", err)
	}
	if !utf8.Valid(b) {
		return reject("тело не текст UTF-8: для байтов есть --body")
	}
	t.BodyKind, t.Body = kind, string(b)
	return nil
}

// environment: переменные окружения и --var. Значения из команды важнее.
func (in *input) environment() ([]httpreq.Var, *reqbook.Mark, error) {
	var list []httpreq.Var
	var mark *reqbook.Mark
	if in.env != "" {
		b, err := loadBook()
		if err != nil {
			return nil, nil, err
		}
		e, err := b.FindEnv(in.env)
		if err != nil {
			return nil, nil, reject("такого окружения нет. Все: tim request env")
		}
		list, mark = slices.Clone(e.Vars), &e.Mark
	}
	named := map[string]bool{}
	for _, s := range in.vars {
		name, value, ok := strings.Cut(s, "=")
		switch {
		case !ok || httpreq.CheckVarName(name) != nil:
			return nil, nil, reject("--var: нужно имя=значение")
		case named[name]:
			return nil, nil, reject("--var: " + name + " задана дважды")
		case httpreq.SecretName(name) || slices.ContainsFunc(list, func(v httpreq.Var) bool { return v.Name == name && v.Secret }):
			return nil, nil, reject("--var: " + name + " похожа на секрет, дай ее через --secret")
		}
		named[name] = true
		list = put(list, httpreq.Var{Name: name, Value: value})
	}
	return list, mark, nil
}

func put(list []httpreq.Var, v httpreq.Var) []httpreq.Var {
	if i := slices.IndexFunc(list, func(x httpreq.Var) bool { return x.Name == v.Name }); i >= 0 {
		list[i] = v
		return list
	}
	return append(list, v)
}

// fillSecrets читает и спрашивает недостающее. where - цель, ее видно в вопросе.
func (in *input) fillSecrets(ctx context.Context, t *httpreq.Template, list []httpreq.Var, given, headers []source, where string) ([]httpreq.Var, error) {
	take := func(s source, what string) (string, error) {
		if s.path != "" {
			b, err := readInput(ctx, s.path, httpreq.MaxSecret)
			if err != nil {
				return "", refuse(what, err)
			}
			if b = trimLine(b); len(b) == 0 || !utf8.Valid(b) {
				return "", reject(what + ": пусто или не текст")
			}
			return string(b), nil
		}
		return ask(ctx, what, where)
	}
	used := t.Names()
	for _, s := range given {
		value, err := take(s, "секрет "+s.name)
		if err != nil {
			return nil, err
		}
		list = put(list, httpreq.Var{Name: s.name, Value: value, Secret: true})
	}
	for i, v := range list {
		if !v.Secret || v.Value != "" || !slices.Contains(used, v.Name) {
			continue
		}
		value, err := take(source{name: v.Name}, "секрет "+v.Name)
		if err != nil {
			return nil, err
		}
		list[i].Value = value
	}
	for i, p := range t.Headers {
		if p.Off || p.Value != "" || !p.Secret && !httpreq.SecretName(p.Name) {
			continue
		}
		s := source{name: p.Name}
		if n := slices.IndexFunc(headers, func(x source) bool { return strings.EqualFold(x.name, p.Name) }); n >= 0 {
			s = headers[n]
		}
		value, err := take(s, "заголовок "+p.Name)
		if err != nil {
			return nil, err
		}
		t.Headers[i].Value, t.Headers[i].Secret = literal(value), true
	}
	for i, p := range t.Query {
		if p.Off || p.Value != "" || !p.Secret {
			continue
		}
		value, err := take(source{name: p.Name}, "параметр "+p.Name)
		if err != nil {
			return nil, err
		}
		t.Query[i].Value = literal(value)
	}
	return list, in.fillAuthSecret(t, take)
}

func (in *input) fillAuthSecret(t *httpreq.Template, take func(source, string) (string, error)) error {
	switch {
	case t.Auth.Kind == "" && in.authFile != "":
		return reject("--auth-file нужен вместе с --auth или с шаблоном, где есть авторизация")
	case t.Auth.Kind == "" || in.authFile == "" && t.Auth.Value != "":
		return nil
	}
	if t.Auth.Kind == httpreq.AuthBasic {
		if in.user != "" {
			t.Auth.User = in.user
		}
		if t.Auth.User == "" {
			return reject("для Basic нужно имя: --user")
		}
	}
	what := map[string]string{httpreq.AuthBearer: "токен", httpreq.AuthBasic: "пароль", httpreq.AuthKey: "ключ"}[t.Auth.Kind]
	value, err := take(source{path: in.authFile}, what)
	if err != nil {
		return err
	}
	t.Auth.Value = literal(value)
	return nil
}

// literal: готовое значение, скобки в нем не ссылка.
func literal(s string) string { return strings.ReplaceAll(s, "{{", `\{{`) }

// addHeaders ставит в шаблон имена из --secret-header: значения придут позже.
func addHeaders(t *httpreq.Template, list []source) {
	t.Headers = slices.Clone(t.Headers)
	for _, s := range list {
		if i := slices.IndexFunc(t.Headers, func(p httpreq.Pair) bool { return strings.EqualFold(p.Name, s.name) }); i >= 0 {
			t.Headers[i].Value, t.Headers[i].Secret, t.Headers[i].Off = "", true, false
			continue
		}
		t.Headers = append(t.Headers, httpreq.Pair{Name: s.name, Secret: true})
	}
}

func refuse(what string, err error) error {
	if errors.Is(err, errStopped) {
		return stopped("Остановлено, запрос не уходил")
	}
	return reject(what + ": " + err.Error())
}
