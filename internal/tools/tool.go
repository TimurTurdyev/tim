package tools

import (
	"bytes"
	"context"
	"encoding/csv"
	"encoding/json"
	"errors"
	"maps"
	"os"
	"os/signal"
	"strconv"
	"strings"
	"syscall"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/TimurTurdyev/tim/internal/app"
	"github.com/TimurTurdyev/tim/internal/kit"
	"github.com/TimurTurdyev/tim/internal/ui"
	"github.com/TimurTurdyev/tim/internal/view"
)

const (
	maxKeyW     = 40
	toolTime    = 30 * time.Second
	interrupted = app.ExitCode(130)
	bom         = "\ufeff"
)

var (
	errStopped = errors.New("остановлено")
	errBinary  = errors.New("в результате байты или управляющие символы, в терминал они не выводятся: добавь --out новый-файл или > файл")
)

// job: одна команда tim tool со всеми ее входами. Данные живут только в памяти.
type job struct {
	entry kit.Entry
	spec  toolSpec
	opt   map[string]string

	first, second     string // пути; "-" - stdin
	expr, exprFile    string
	keyFile, out      string
	outDir            string // только image: папка для многих картинок
	askKey, exitCode  bool
	input, other, key []byte
	exactIn, exactOut bool // цепочка: крайние инструменты берегут каждый байт
	given             bool // данные уже в памяти: пример или строка из экрана
}

// answer: --json. Картинок и байтов здесь не бывает.
type answer struct {
	Tool  string     `json:"tool"`
	Text  *string    `json:"text,omitempty"`
	Facts []kit.Fact `json:"facts,omitempty"`
	Table *kit.Table `json:"table,omitempty"`
	Diff  []kit.Row  `json:"diff,omitempty"`
	Notes []kit.Note `json:"notes,omitempty"`
}

// takeArgs раскладывает пути. Сами аргументы в ошибках не повторяются: вместо пути туда могли попасть данные.
func (j *job) takeArgs(args []string) error {
	j.first, j.expr = "", ""
	if j.entry.ID != "xsd" {
		j.second = ""
	}
	if j.spec.expr && j.exprFile == "" {
		if len(args) == 0 {
			return errors.New("нужно выражение: первым аргументом или файлом --expr-file")
		}
		j.expr, args = args[0], args[1:]
	}
	most := 1
	if j.entry.None {
		most = 0
	}
	if j.entry.More && j.entry.ID != "xsd" {
		most = 2
		if len(args) == 0 {
			return errors.New("нужны два входа: два файла или один файл и stdin")
		}
	}
	if len(args) > most {
		return errors.New("лишний аргумент. Сами данные в команде не пишутся: подай их через stdin или файлом")
	}
	if len(args) > 0 {
		j.first = args[0]
	}
	if most == 2 {
		j.second = "-"
		if len(args) == 2 {
			j.second = args[1]
		}
	}
	if j.entry.ID == "xsd" && j.second == "" {
		return errors.New("нужна схема: --schema файл.xsd")
	}
	if j.first == "" && !j.entry.None {
		j.first = "-"
	}
	streams := 0
	for _, p := range []string{j.first, j.second, j.keyFile, j.exprFile} {
		if p == "-" {
			streams++
		}
	}
	if streams > 1 {
		return errors.New("stdin один, а нужен дважды: подай второй вход файлом или потоком /dev/fd/3")
	}
	return nil
}

// runInTerminal останавливается по Ctrl+C: код 130, начатый файл убран.
func (j *job) runInTerminal(parent context.Context) error {
	if parent == nil {
		parent = context.Background()
	}
	ctx, stop := signal.NotifyContext(parent, os.Interrupt, syscall.SIGTERM)
	defer stop()
	err := j.run(ctx)
	if errors.Is(err, errStopped) {
		ui.Aside(ui.Warn, "Остановлено")
		return interrupted
	}
	return err
}

func (j *job) run(ctx context.Context) error {
	if err := freeName(j.out); err != nil {
		return err
	}
	if err := j.read(ctx); err != nil {
		return err
	}
	r := kit.Run(ctx, j.request())
	if ctx.Err() != nil {
		return errStopped
	}
	if r.Fault != nil {
		if err := fault(r.Fault); j.entry.ID != "vision" || !r.Fault.Large {
			return err
		}
		if j.opt["to"] == "png" {
			return ui.Verdictf("%s: добавь --side 1920 или --to jpeg", r.Fault.Quiet())
		}
		return ui.Verdictf("%s: добавь --side 1920", r.Fault.Quiet())
	}
	bad, silent := j.verdict(r)
	if !silent {
		if err := j.emit(ctx, r); err != nil {
			return err
		}
	}
	j.explain(r, bad)
	switch {
	case bad != "":
		return ui.Verdictf("%s", bad)
	case j.exitCode && r.Text != "":
		return app.ExitCode(1)
	}
	return nil
}

func (j *job) request() kit.Request {
	q := kit.Request{Tool: j.entry.ID, Opt: j.opt, Whole: true, Time: toolTime, Name: "data"}
	if j.spec.raw || j.entry.ID == "qr" && j.opt["mode"] == "off" {
		q.File = append([]byte{}, j.input...)
	} else {
		q.Text = strings.TrimPrefix(string(j.input), bom)
		if j.spec.exact || j.exactIn {
			q.Text = string(j.input)
		}
		if j.entry.Line && j.showsFacts() {
			q.Text = trimLine(q.Text)
		}
	}
	q.More = string(j.other)
	switch {
	case j.spec.expr:
		q.More = j.expr
	case j.entry.ID == "jwt":
		q.More = string(j.key)
	case j.entry.ID == "hash":
		q.Opt["key"] = string(j.key)
	}
	return q
}

// verdict: что считать провалом проверки. silent - содержимое при провале не выводится.
func (j *job) verdict(r kit.Result) (bad string, silent bool) {
	signed := false
	for _, n := range r.Notes {
		if n.Level == "bad" {
			bad = n.Quiet()
		}
		signed = signed || n.Level == "ok"
	}
	switch j.entry.ID {
	case "jwt":
		if len(j.key) == 0 {
			return "", false // подпись не просили проверить, об этом скажет пояснение
		}
		if bad == "" && j.opt["mode"] != "make" && !signed {
			bad = "подпись этим ключом не проверена"
		}
		return bad, bad != ""
	case "hash":
		return bad, j.opt["want"] != "" && !view.AsJSON
	}
	return bad, false
}

func (j *job) emit(ctx context.Context, r kit.Result) error {
	body, binary, err := j.body(r)
	if err != nil {
		return err
	}
	if view.AsJSON {
		if binary {
			return errors.New("результат - байты, в JSON их не вывести: убери --json и добавь --out")
		}
		if body, err = j.asJSON(r); err != nil {
			return err
		}
	} else if limit := j.backLimit(); limit > 0 && len(body) > limit {
		return ui.Errorf("результат больше %d МБ: обратно такой не прочитать, раздели данные", limit>>20)
	}
	if len(body) > kit.MaxOut {
		return ui.Errorf("результат больше %d МБ: раздели данные", kit.MaxOut>>20)
	}
	if j.out != "" {
		return writeNew(ctx, j.out, body)
	}
	if !ui.Captured() && !toTerminal(os.Stdout) {
		return pour(ctx, body)
	}
	if binary || odd(body) {
		return errBinary
	}
	if !view.AsJSON && j.showsFacts() {
		body = []byte(factLines(r, true))
	}
	if len(body) > 0 && body[len(body)-1] != '\n' {
		body = append(body, '\n')
	}
	return pour(ctx, body)
}

// body: результат байтами. binary - это не текст, и в терминал ему нельзя.
func (j *job) body(r kit.Result) ([]byte, bool, error) {
	if r.File != nil && r.File.Data != nil && (j.spec.data || r.Partial || r.Text == "") {
		return r.File.Data, !utf8.Valid(r.File.Data) || odd(r.File.Data), nil
	}
	switch {
	case j.oneAlgo() && len(r.Facts) > 0:
		return []byte(r.Facts[0].Value + "\n"), false, nil
	case j.opt["groups"] == "on":
		b, err := groupsCSV(r.Table)
		return b, false, err
	case j.showsFacts():
		return []byte(factLines(r, false)), false, nil
	}
	b := []byte(r.Text)
	if !j.spec.exact && !j.exactOut && len(b) > 0 && b[len(b)-1] != '\n' {
		b = append(b, '\n')
	}
	return b, false, nil
}

func (j *job) oneAlgo() bool { return j.opt["algo"] != "" && j.opt["algo"] != "all" }

// showsFacts: результат - пары ключ и значение, а не текст.
func (j *job) showsFacts() bool {
	return j.spec.facts && !j.oneAlgo() ||
		j.entry.ID == "text" && j.opt["do"] == "none" || j.entry.ID == "url" && j.opt["mode"] == ""
}

func (j *job) asJSON(r kit.Result) ([]byte, error) {
	a := answer{Tool: j.entry.ID, Facts: r.Facts, Diff: r.Diff}
	if r.Table != nil && (j.entry.ID == "regex" || j.entry.ID == "cron" || j.entry.ID == "xsd") {
		a.Table = r.Table
	}
	if !j.spec.facts {
		a.Text = &r.Text
	}
	for _, n := range r.Notes {
		a.Notes = append(a.Notes, kit.Note{Level: n.Level, Text: n.Quiet()})
	}
	var b bytes.Buffer
	e := json.NewEncoder(&b)
	e.SetEscapeHTML(false)
	e.SetIndent("", "  ")
	err := e.Encode(struct {
		Schema string `json:"schema"`
		answer
	}{"tim.tool/1", a})
	return b.Bytes(), err
}

// backLimit: предел входа обратного преобразования; 0 - обратного нет или уже идет обратное.
func (j *job) backLimit() int {
	if j.opt["mode"] == "off" {
		return 0
	}
	switch j.entry.ID {
	case "base64", "b64image", "gzip":
		return kit.MaxFile
	case "escape", "html":
		return kit.MaxText
	case "url":
		if j.opt["mode"] == "on" {
			return kit.MaxText
		}
	}
	return 0
}

// explain: пояснения в stderr. В трубе остаются только предупреждения.
func (j *job) explain(r kit.Result, bad string) {
	chatty := ui.Captured() || toTerminal(os.Stderr)
	if chatty && !j.spec.facts && !j.showsFacts() && !view.AsJSON {
		for _, f := range r.Facts {
			ui.Aside(ui.Dim, ui.Plain(f.Key)+": "+ui.Plain(f.Value))
		}
	}
	if len(r.Shots) == 2 && chatty {
		a, b := r.Shots[0], r.Shots[1]
		ui.Aside(ui.Dim, sizeOf(a)+" -> "+sizeOf(b))
	}
	for _, n := range r.Notes {
		text := n.Quiet()
		switch {
		case text == bad, text == kit.NoteCut, j.entry.ID == "gzip" && n.Level == "info", r.Partial && n.Level == "warn" && j.entry.ID != "steps":
		case n.Level == "warn" || n.Level == "bad":
			ui.Aside(ui.Warn, text)
		case chatty:
			ui.Aside(ui.Dim, text)
		}
	}
}

func sizeOf(p kit.Picture) string {
	return ui.Count(p.Width, "точка", "точки", "точек") + " x " + ui.Count(p.Height, "точка", "точки", "точек") + ", " + ui.Count(p.Size, "байт", "байта", "байт")
}

// fault: ошибка данных с местом, но без самих данных.
func fault(f *kit.Fault) error {
	text := f.Quiet()
	if f.More {
		text = "второй вход: " + text
	}
	if f.Line > 0 {
		text += " (строка " + strconv.Itoa(f.Line) + ", символ " + strconv.Itoa(f.Col) + ")"
	}
	return ui.Verdictf("%s", text)
}

func factLines(r kit.Result, color bool) string {
	label, dim := ui.Label, ui.Dim
	if !color {
		label = func(s string) string { return s }
		dim = label
	}
	width := 0
	for _, f := range r.Facts {
		width = max(width, ui.Width(ui.Plain(f.Key)))
	}
	width = min(width, maxKeyW) // одно длинное имя не раздвигает все строки
	var b strings.Builder
	group := ""
	for _, f := range r.Facts {
		if f.Group != group {
			group = f.Group
			b.WriteString("\n" + label(ui.Plain(group)) + "\n")
		}
		b.WriteString(dim(ui.Pad(ui.Plain(f.Key), width+2)) + ui.Plain(f.Value) + "\n")
	}
	if r.Table != nil {
		b.WriteString("\n")
		for _, row := range r.Table.Rows {
			b.WriteString(ui.Plain(strings.Join(row, "  ")) + "\n")
		}
	}
	return strings.TrimPrefix(b.String(), "\n")
}

func groupsCSV(t *kit.Table) ([]byte, error) {
	var b bytes.Buffer
	if t == nil {
		return nil, nil
	}
	w := csv.NewWriter(&b)
	_ = w.Write(t.Head)
	err := w.WriteAll(t.Rows)
	return b.Bytes(), err
}

// odd: управляющие символы, от которых терминал меняет вид или принимает команды.
func odd(b []byte) bool {
	b = bytes.ReplaceAll(b, []byte("\r\n"), []byte("\n"))
	return !utf8.Valid(b) || bytes.ContainsFunc(b, func(r rune) bool {
		return r != '\n' && r != '\t' && (unicode.IsControl(r) || unicode.Is(unicode.Bidi_Control, r))
	})
}

// Local выполняет инструмент над данными из памяти, с настройками по умолчанию: пример или строка из экрана.
func Local(ctx context.Context, e kit.Entry, q kit.Request) error {
	j := &job{entry: e, spec: toolSpecs[e.ID], opt: map[string]string{}, given: true, input: []byte(q.Text)}
	maps.Copy(j.opt, q.Opt)
	for k, v := range j.spec.fixed {
		j.opt[k] = v
	}
	for _, f := range j.spec.flags {
		f.preset(j.opt)
	}
	switch {
	case j.spec.expr:
		j.expr = q.More
	case j.spec.key:
		j.key = []byte(q.More)
	default:
		j.other = []byte(q.More)
	}
	return j.run(ctx)
}
