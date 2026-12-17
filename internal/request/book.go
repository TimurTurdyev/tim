package request

import (
	"context"
	"errors"
	"slices"
	"strconv"
	"strings"

	"github.com/TimurTurdyev/tim/internal/httpreq"
	"github.com/TimurTurdyev/tim/internal/reqbook"
	"github.com/TimurTurdyev/tim/internal/runner"
	"github.com/TimurTurdyev/tim/internal/ui"
)

func loadBook() (reqbook.Book, error) {
	b, err := reqbook.Load()
	if err != nil {
		return b, say(codeOwn, err.Error())
	}
	return b, nil
}

func requestNames() []string {
	b, _ := reqbook.Load()
	out := []string{}
	for _, r := range b.Requests {
		out = append(out, b.CollectionName(r.Collection)+"/"+r.Name)
	}
	return out
}

func envNames() []string {
	b, _ := reqbook.Load()
	out := []string{}
	for _, e := range b.Envs {
		out = append(out, e.Name)
	}
	return out
}

func pickRequest(args []string) (reqbook.Request, reqbook.Book, error) {
	if len(args) != 1 {
		return reqbook.Request{}, reqbook.Book{}, reject("нужно имя запроса: коллекция/имя. Все: tim request list")
	}
	b, err := loadBook()
	if err != nil {
		return reqbook.Request{}, b, err
	}
	r, err := b.FindRequest(args[0])
	if errors.Is(err, reqbook.ErrNone) {
		return r, b, reject("такого запроса нет. Все: tim request list")
	}
	if err != nil {
		return r, b, reject(err.Error())
	}
	return r, b, nil
}

// save показывает, что окажется на диске, и записывает после согласия.
func (in *input) save(ctx context.Context, args []string, replace bool) error {
	if len(args) < 2 {
		return reject("нужны имя и адрес: tim request save shop/order '{{base}}/orders'")
	}
	where, name, ok := strings.Cut(args[0], "/")
	if !ok || reqbook.CheckName(where) != nil || reqbook.CheckName(name) != nil {
		return reject("имя пишется как коллекция/запрос, каждое до 60 знаков")
	}
	t, err := in.template(ctx, args[1:])
	if err != nil {
		return err
	}
	if in.user != "" && t.Auth.User == "" {
		return reject("--user в шаблоне - только ссылкой {{имя}}, само имя назовешь при запуске")
	}
	t, _ = httpreq.Keep(t)
	if err := httpreq.CheckKept(t); err != nil {
		return reject(err.Error())
	}
	b, err := loadBook()
	if err != nil {
		return err
	}
	r := reqbook.Request{Name: name, Template: t}
	c, err := b.FindCollection(where)
	fresh := err != nil
	if !fresh {
		r.Collection = c.ID
		if i := slices.IndexFunc(b.Requests, func(x reqbook.Request) bool { return x.Collection == c.ID && strings.EqualFold(x.Name, name) }); i >= 0 {
			if !replace {
				return reject("такой запрос уже есть. Заменить: добавь --replace")
			}
			r.Mark = b.Requests[i].Mark
		}
	}
	ui.Aside(ui.Strong, "На диске останется:")
	for _, line := range describe(t) {
		ui.Aside(ui.Dim, "  "+line)
	}
	if fresh {
		ui.Aside(ui.Dim, "Коллекции "+where+" еще нет, она появится")
	}
	ui.Aside(ui.Dim, "Адрес, параметры и тело сохраняются как написаны. Секретам там не место: для них {{имя}}")
	if err := agree(ctx, "Сохранить "+where+"/"+name+"?"); err != nil {
		return err
	}
	if runner.DryRun {
		return done(nil, "")
	}
	if fresh {
		if c, err = reqbook.SaveCollection(reqbook.Collection{Name: where}); err != nil {
			return say(codeOwn, err.Error())
		}
		r.Collection = c.ID
	}
	_, err = reqbook.SaveRequest(r)
	return done(err, "Сохранено: "+where+"/"+name)
}

// describe: шаблон строками, как он лежит на диске.
func describe(t httpreq.Template) []string {
	out := []string{t.Method + " " + httpreq.Printable(t.URL)}
	row := func(p httpreq.Pair, sep string) string {
		s := p.Name + sep + p.Value
		if p.Bare {
			s = p.Name
		}
		if p.Value == "" && p.Secret {
			s = p.Name + sep + "(спросит перед отправкой)"
		}
		if p.Off {
			s += "  (выключен)"
		}
		return httpreq.Printable(s)
	}
	for _, p := range t.Query {
		out = append(out, "параметр "+row(p, "="))
	}
	for _, p := range t.Headers {
		out = append(out, row(p, ": "))
	}
	if t.Auth.Kind != "" {
		s := map[string]string{httpreq.AuthBearer: "Bearer", httpreq.AuthBasic: "Basic", httpreq.AuthKey: "ключ в " + t.Auth.Header}[t.Auth.Kind]
		value := t.Auth.Value
		if value == "" {
			value = "спросит перед отправкой"
		}
		out = append(out, "авторизация "+httpreq.Printable(s+": "+value))
	}
	if t.BodyKind != "" {
		out = append(out, "тело "+strings.ToUpper(t.BodyKind)+", "+ui.Bytes(int64(len(t.Body)))+":")
		lines := strings.Split(strings.TrimSuffix(httpreq.Printable(t.Body), "\n"), "\n")
		for i, l := range lines {
			if i == 20 {
				out = append(out, "  ... и еще "+ui.Count(len(lines)-i, "строка", "строки", "строк"))
				break
			}
			out = append(out, "  "+ui.Clip(l, 160))
		}
	}
	return out
}

func removeRequest(ctx context.Context, args []string) error {
	r, b, err := pickRequest(args)
	if err != nil {
		return err
	}
	name := b.CollectionName(r.Collection) + "/" + r.Name
	if err := agree(ctx, "Удалить запрос "+name+"?"); err != nil {
		return err
	}
	return done(reqbook.DropRequest(r.Mark), "Удален: "+name)
}

func pickCollection(args []string, n int) (reqbook.Collection, reqbook.Book, error) {
	if len(args) != n {
		return reqbook.Collection{}, reqbook.Book{}, reject("не те аргументы: tim request collection --help")
	}
	b, err := loadBook()
	if err != nil {
		return reqbook.Collection{}, b, err
	}
	c, err := b.FindCollection(args[0])
	if err != nil {
		return c, b, reject("такой коллекции нет. Все: tim request collection")
	}
	return c, b, nil
}

func addCollection(_ context.Context, args []string) error {
	if len(args) != 1 || reqbook.CheckName(args[0]) != nil {
		return reject("нужно одно имя, до 60 знаков, без косой черты")
	}
	_, err := reqbook.SaveCollection(reqbook.Collection{Name: args[0]})
	return done(err, "Коллекция создана")
}

func renameCollection(_ context.Context, args []string) error {
	c, _, err := pickCollection(args, 2)
	if err != nil {
		return err
	}
	c.Name = args[1]
	_, err = reqbook.SaveCollection(c)
	return done(err, "Переименовано")
}

func removeCollection(ctx context.Context, args []string) error {
	c, b, err := pickCollection(args, 1)
	if err != nil {
		return err
	}
	seen := []reqbook.Mark{}
	for _, r := range b.In(c.ID) {
		seen = append(seen, r.Mark)
	}
	if err := agree(ctx, "Удалить коллекцию "+c.Name+", запросов в ней: "+strconv.Itoa(len(seen))+"?"); err != nil {
		return err
	}
	return done(reqbook.DropCollection(c.Mark, seen), "Коллекция удалена")
}

func pickEnv(args []string, least, most int) (reqbook.Env, error) {
	if len(args) < least || len(args) > most {
		return reqbook.Env{}, reject("не те аргументы: tim request env --help")
	}
	b, err := loadBook()
	if err != nil {
		return reqbook.Env{}, err
	}
	e, err := b.FindEnv(args[0])
	if err != nil {
		return e, reject("такого окружения нет. Все: tim request env")
	}
	e.Vars = slices.Clone(e.Vars)
	return e, nil
}

func addEnv(_ context.Context, args []string) error {
	if len(args) != 1 || reqbook.CheckName(args[0]) != nil {
		return reject("нужно одно имя, до 60 знаков, без косой черты")
	}
	_, err := reqbook.SaveEnv(reqbook.Env{Name: args[0]})
	return done(err, "Окружение создано")
}

func setVars(_ context.Context, args []string) error {
	e, err := pickEnv(args, 2, 101)
	if err != nil {
		return err
	}
	for _, s := range args[1:] {
		name, value, ok := strings.Cut(s, "=")
		switch {
		case !ok || httpreq.CheckVarName(name) != nil:
			return reject("нужно имя=значение, в имени буквы, цифры, точка, - и _")
		case httpreq.SecretName(name) || slices.ContainsFunc(e.Vars, func(v httpreq.Var) bool { return v.Name == name && v.Secret }):
			return reject(name + " похожа на секрет, значение не хранится: tim request env secret " + e.Name + " " + name)
		}
		e.Vars = put(e.Vars, httpreq.Var{Name: name, Value: value})
	}
	_, err = reqbook.SaveEnv(e)
	return done(err, "Сохранено. Значения лежат на диске как написаны")
}

func secretVars(_ context.Context, args []string) error {
	e, err := pickEnv(args, 2, 101)
	if err != nil {
		return err
	}
	for _, name := range args[1:] {
		if httpreq.CheckVarName(name) != nil {
			return reject("здесь только имена, без значений: tim спросит значение перед отправкой")
		}
		e.Vars = put(e.Vars, httpreq.Var{Name: name, Secret: true})
	}
	_, err = reqbook.SaveEnv(e)
	return done(err, "Сохранено имя, без значения")
}

func unsetVars(_ context.Context, args []string) error {
	e, err := pickEnv(args, 2, 101)
	if err != nil {
		return err
	}
	for _, name := range args[1:] {
		i := slices.IndexFunc(e.Vars, func(v httpreq.Var) bool { return v.Name == name })
		if i < 0 {
			return reject("такой переменной нет: tim request env show " + e.Name)
		}
		e.Vars = slices.Delete(e.Vars, i, i+1)
	}
	_, err = reqbook.SaveEnv(e)
	return done(err, "Убрано")
}

func renameEnv(_ context.Context, args []string) error {
	e, err := pickEnv(args, 2, 2)
	if err != nil {
		return err
	}
	e.Name = args[1]
	_, err = reqbook.SaveEnv(e)
	return done(err, "Переименовано")
}

func removeEnv(ctx context.Context, args []string) error {
	e, err := pickEnv(args, 1, 1)
	if err != nil {
		return err
	}
	if err := agree(ctx, "Удалить окружение "+e.Name+", переменных в нем: "+strconv.Itoa(len(e.Vars))+"?"); err != nil {
		return err
	}
	return done(reqbook.DropEnv(e.Mark), "Окружение удалено")
}
