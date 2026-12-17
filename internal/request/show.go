package request

import (
	"context"
	"strconv"
	"strings"

	"github.com/TimurTurdyev/tim/internal/httpreq"
	"github.com/TimurTurdyev/tim/internal/reqbook"
	"github.com/TimurTurdyev/tim/internal/ui"
	"github.com/TimurTurdyev/tim/internal/view"
	"github.com/TimurTurdyev/tim/report"
)

const maxSnapshot = 40 << 20

// outcomes: чем кончился запуск, словами.
var outcomes = map[string]string{reqbook.OutcomeAnswer: "ответ", reqbook.OutcomeBroken: "ответ не целиком", "stopped": "остановлен",
	"timeout": "время вышло", "dns": "имя не нашлось", "refused": "отказ в соединении", "network": "нет связи", "tls": "сертификат или TLS",
	"proxy": "прокси не ответил", "closed": "соединение закрыто", "protocol": "не HTTP"}

// saved: строка списка запросов.
type saved struct {
	Name     string           `json:"name"`
	ID       string           `json:"id"`
	Template httpreq.Template `json:"template"`
}

// shown: сравнение для --json.
type shown struct {
	httpreq.Difference
	Patch string `json:"patch,omitempty"`
}

func showList(word string) error {
	b, err := loadBook()
	if err != nil {
		return err
	}
	list, rows := []saved{}, [][]any{}
	for _, r := range b.Requests {
		name := b.CollectionName(r.Collection) + "/" + r.Name
		if word != "" && !strings.Contains(strings.ToLower(name+" "+r.Template.URL), strings.ToLower(word)) {
			continue
		}
		list = append(list, saved{name, r.ID, r.Template})
		rows = append(rows, []any{name, r.Template.Method, httpreq.Printable(r.Template.URL)})
	}
	return table("tim.requests-list/1", struct {
		Requests []saved `json:"requests"`
	}{list}, rows, "Сохраненных запросов нет. Первый: tim request save shop/order http://localhost:8080/orders", "ЗАПРОС", "МЕТОД", "АДРЕС")
}

func table(name string, data any, rows [][]any, none string, titles ...string) error {
	if len(rows) == 0 && !view.AsJSON {
		ui.Aside(ui.Dim, none)
		return nil
	}
	cols := make([]report.Column, len(titles))
	for i, t := range titles {
		cols[i] = report.Column{Title: t}
	}
	cols[0].Style = report.Key
	return view.Show(report.Report{Schema: name, Data: data, Blocks: []report.Block{report.Table{Columns: cols, Rows: rows}}}, view.AsJSON)
}

func showRequest(args []string) error {
	r, b, err := pickRequest(args)
	if err != nil {
		return err
	}
	name := b.CollectionName(r.Collection) + "/" + r.Name
	if view.AsJSON {
		return view.JSON(report.Report{Schema: "tim.request-template/1", Data: saved{name, r.ID, r.Template}})
	}
	ui.Println(ui.Strong(name))
	for _, line := range describe(r.Template) {
		ui.Println("  " + line)
	}
	if names := r.Template.Names(); len(names) > 0 {
		ui.Println(ui.Dim("  переменные: " + strings.Join(names, ", ")))
	}
	return nil
}

func showCollections() error {
	b, err := loadBook()
	if err != nil {
		return err
	}
	type line struct {
		Name     string `json:"name"`
		ID       string `json:"id"`
		Requests int    `json:"requests"`
	}
	list, rows := []line{}, [][]any{}
	for _, c := range b.Collections {
		n := len(b.In(c.ID))
		list = append(list, line{c.Name, c.ID, n})
		rows = append(rows, []any{c.Name, strconv.Itoa(n)})
	}
	return table("tim.request-collections/1", struct {
		Collections []line `json:"collections"`
	}{list}, rows, "Коллекций нет. Первая: tim request collection add shop", "КОЛЛЕКЦИЯ", "ЗАПРОСОВ")
}

func showEnvs() error {
	b, err := loadBook()
	if err != nil {
		return err
	}
	type line struct {
		Name string `json:"name"`
		ID   string `json:"id"`
		Vars int    `json:"variables"`
	}
	list, rows := []line{}, [][]any{}
	for _, e := range b.Envs {
		list = append(list, line{e.Name, e.ID, len(e.Vars)})
		rows = append(rows, []any{e.Name, strconv.Itoa(len(e.Vars))})
	}
	return table("tim.request-environments/1", struct {
		Envs []line `json:"environments"`
	}{list}, rows, "Окружений нет. Первое: tim request env add dev", "ОКРУЖЕНИЕ", "ПЕРЕМЕННЫХ")
}

func showEnv(_ context.Context, args []string) error {
	e, err := pickEnv(args, 1, 1)
	if err != nil {
		return err
	}
	rows := [][]any{}
	for _, v := range e.Vars {
		value := httpreq.Printable(v.Value)
		if v.Secret {
			value = "секрет, спросит перед отправкой"
		}
		rows = append(rows, []any{v.Name, value})
	}
	return table("tim.request-environment/1", e, rows, "Переменных нет: tim request env set "+e.Name+" base=http://localhost:8080", "ПЕРЕМЕННАЯ", "ЗНАЧЕНИЕ")
}

func showHistory() error {
	b, err := loadBook()
	if err != nil {
		return err
	}
	runs, err := reqbook.History()
	if err != nil {
		return say(codeOwn, err.Error())
	}
	list, rows := b.Tie(runs), [][]any{}
	for _, p := range list {
		what := outcomes[p.Outcome]
		if p.Status > 0 {
			what = strconv.Itoa(p.Status)
			if p.Outcome == reqbook.OutcomeBroken {
				what += ", не целиком"
			}
		}
		rows = append(rows, []any{p.At.Local().Format("02.01 15:04:05"), p.Method, what, spent(p.Took), link(p.Template), link(p.Environment), map[string]string{"app": "окно", "cli": "терминал"}[p.From]})
	}
	return table("tim.request-history-list/1", struct {
		Runs []reqbook.Past `json:"runs"`
	}{list}, rows, "Запусков еще не было", "КОГДА", "МЕТОД", "ИТОГ", "ВРЕМЯ", "ЗАПРОС", "ОКРУЖЕНИЕ", "ОТКУДА")
}

func link(l *reqbook.Link) string {
	switch {
	case l == nil:
		return ""
	case l.State == "gone":
		return "удален"
	case l.State == "changed":
		return l.Name + " (с тех пор изменен)"
	}
	return l.Name
}

func compare(ctx context.Context, args []string, raw, code bool) error {
	if len(args) != 2 || args[0] == "-" && args[1] == "-" {
		return reject("нужны два файла из --snapshot: tim request diff old.json new.json")
	}
	var both [2]*httpreq.Response
	for i, path := range args {
		b, err := readInput(ctx, path, maxSnapshot)
		if err != nil {
			return refuse([]string{"первый файл", "второй файл"}[i], err)
		}
		if both[i], err = httpreq.ReadSnapshot(b); err != nil {
			return reject([]string{"первый файл: ", "второй файл: "}[i] + err.Error())
		}
	}
	d := httpreq.Compare(ctx, both[0], both[1], !raw)
	if ctx.Err() != nil {
		return stopped("Остановлено")
	}
	if view.AsJSON {
		if err := view.JSON(report.Report{Schema: "tim.request-diff/1", Data: shown{d, d.Patch}}); err != nil {
			return say(codeOwn, "результат не вывелся до конца")
		}
	} else {
		printDiff(d)
	}
	if code && !d.Same {
		return codeDiffers
	}
	return nil
}

func printDiff(d httpreq.Difference) {
	if d.Same {
		ui.Println(ui.OK("Ответы одинаковые"))
	}
	if d.Was != d.Now {
		ui.Println(ui.Strong("Код ") + strconv.Itoa(d.Was) + " -> " + strconv.Itoa(d.Now))
	}
	for i, h := range d.Headers {
		if i == 0 {
			ui.Println(ui.Strong("Заголовки"))
		}
		if h.Secret {
			ui.Println("  " + h.Name + ui.Dim(": отличается, значение скрыто"))
			continue
		}
		for _, v := range h.Was {
			ui.Println(ui.Bad("- " + h.Name + ": " + httpreq.Printable(v)))
		}
		for _, v := range h.Now {
			ui.Println(ui.OK("+ " + h.Name + ": " + httpreq.Printable(v)))
		}
	}
	if d.Body == "diff" {
		ui.Println(ui.Strong("Тело"))
		for _, l := range strings.Split(strings.TrimSuffix(httpreq.Printable(d.Patch), "\n"), "\n") {
			switch {
			case strings.HasPrefix(l, "-"):
				l = ui.Bad(l)
			case strings.HasPrefix(l, "+"):
				l = ui.OK(l)
			case strings.HasPrefix(l, "@@"):
				l = ui.Dim(l)
			}
			ui.Println(l)
		}
	}
	for _, n := range d.Notes {
		ui.Println(ui.Dim(n))
	}
}
