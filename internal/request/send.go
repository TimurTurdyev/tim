package request

import (
	"context"
	"encoding/base64"
	"os"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/charmbracelet/x/term"

	"github.com/TimurTurdyev/tim/internal/httpreq"
	"github.com/TimurTurdyev/tim/internal/reqbook"
	"github.com/TimurTurdyev/tim/internal/runner"
	"github.com/TimurTurdyev/tim/internal/ui"
	"github.com/TimurTurdyev/tim/internal/view"
	"github.com/TimurTurdyev/tim/report"
)

const schema = "tim.request/1"

// answer: --json. Тело текстом, если это UTF-8, иначе base64.
type answer struct {
	Request  httpreq.Look      `json:"request"`
	DryRun   bool              `json:"dry_run,omitempty"`
	Response *httpreq.Response `json:"response,omitempty"`
	Complete bool              `json:"complete"`
	Text     *string           `json:"text,omitempty"`
	Base64   *string           `json:"base64,omitempty"`
	Error    *httpreq.Failure  `json:"error,omitempty"`
}

func (in *input) sendTyped(ctx context.Context, args []string) error {
	if err := in.oneStdin(); err != nil {
		return err
	}
	t, err := in.template(ctx, args)
	if err != nil {
		return err
	}
	return in.send(ctx, t, nil)
}

// send: одна команда - не больше одного запроса.
func (in *input) send(ctx context.Context, t httpreq.Template, from *reqbook.Mark) error {
	if os.Getenv("TIM_MOD") != "" && !runner.DryRun {
		return reject("мод запускается и сам по себе, поэтому из него запросы не отправляются")
	}
	if err := in.oneStdin(); err != nil {
		return err
	}
	for flag, path := range map[string]string{"--out": in.out, "--snapshot": in.snapshot} {
		if err := free(flag, path); err != nil {
			return err
		}
	}
	list, env, err := in.environment()
	if err != nil {
		return err
	}
	secrets, err := sources(in.secrets, "--secret")
	if err != nil {
		return err
	}
	headers, err := sources(in.secretHeaders, "--secret-header")
	if err != nil {
		return err
	}
	addHeaders(&t, headers)
	var file []byte
	if in.body != "" {
		if file, err = readInput(ctx, in.body, httpreq.MaxFile); err != nil {
			return refuse("тело", err)
		}
		file = append([]byte{}, file...)
	}
	// Сначала все, что видно без секретов: незачем спрашивать пароль для запроса, который не уйдет.
	masked := slices.Clone(list)
	for _, s := range secrets {
		masked = put(masked, httpreq.Var{Name: s.name, Secret: true})
	}
	look, err := httpreq.Preview(t, masked, file)
	if err != nil {
		return reject(err.Error())
	}
	if in.timeout < httpreq.MinTime || in.timeout > httpreq.MaxTime {
		return reject("--timeout: от 1s до 10m")
	}
	if runner.DryRun {
		return showPlan(look)
	}
	// Согласие на изменяющий шаблон - до секретов: цель уже известна.
	if from != nil && look.Changes {
		if err := agree(ctx, "Отправить "+look.Method+" на "+look.Origin+look.Path+"?"); err != nil {
			return err
		}
	}
	if list, err = in.fillSecrets(ctx, &t, list, secrets, headers, look.Origin); err != nil {
		return err
	}
	ready, err := httpreq.Prepare(t, list, file, in.timeout)
	if err != nil {
		return reject(err.Error())
	}
	if ctx.Err() != nil {
		return stopped("Остановлено, запрос не уходил")
	}
	epoch := reqbook.Begin()
	for _, line := range target(ready.Look()) {
		ui.Aside(ui.Dim, line)
	}
	start := time.Now()
	res, bad := ready.Send(ctx)
	run := reqbook.Run{At: start, Method: t.Method, From: "cli", Request: from, Env: env}
	if bad != nil {
		run.Outcome, run.Took = bad.Kind, bad.Took
	} else {
		run.Outcome, run.Status, run.Took = reqbook.OutcomeAnswer, res.Status, res.Took
		if !res.Whole() {
			run.Outcome = reqbook.OutcomeBroken
		}
	}
	noted := reqbook.Record(epoch, run)
	err = in.finish(ready.Look(), res, bad)
	if noted == nil {
		return err
	}
	text := "В историю не записано: " + noted.Error()
	if bad == nil {
		text += ". Сервер запрос уже получил, повторять его из-за этого не нужно"
	}
	ui.Aside(ui.Warn, text)
	if err == nil {
		return codeOwn
	}
	return err
}

// target: куда и что уходит, без секретов.
func target(l httpreq.Look) []string {
	out := []string{l.Method + " " + httpreq.Printable(l.Origin+l.Path)}
	if l.Proxy != "" {
		out = append(out, "через прокси "+l.Proxy)
	}
	return append(out, l.Notes...)
}

func showPlan(l httpreq.Look) error {
	if view.AsJSON {
		return view.JSON(report.Report{Schema: schema, Data: answer{Request: l, DryRun: true}})
	}
	for _, line := range target(l) {
		ui.Println(line)
	}
	for _, h := range l.Headers {
		ui.Println("  " + ui.Dim(h.Name+": ") + httpreq.Printable(h.Value))
	}
	if l.HasBody {
		ui.Println(ui.Dim("  тело " + ui.Bytes(int64(l.Body))))
	}
	ui.Aside(ui.Dim, "dry-run: запрос не отправлен, секреты не спрашивались")
	return nil
}

func (in *input) finish(l httpreq.Look, res *httpreq.Response, bad *httpreq.Failure) error {
	if bad != nil {
		if view.AsJSON {
			if err := view.JSON(report.Report{Schema: schema, Data: answer{Request: l, Error: bad}}); err != nil {
				return say(codeOwn, "результат не вывелся до конца")
			}
		}
		text := bad.Text
		if bad.Sent && l.Changes {
			text += ". Запрос успел уйти: сервер мог его выполнить"
		}
		if bad.Kind == "stopped" {
			return stopped(text)
		}
		return say(codeNet, text)
	}
	code := error(nil)
	if err := in.write(res); err != nil {
		code = err
	}
	if err := in.print(l, res); err != nil {
		return say(codeOwn, "результат не вывелся до конца")
	}
	switch {
	case res.Broken != "":
		return say(codeNet, res.Broken)
	case res.Cut:
		return say(codePartial, "Ответ больше "+ui.Bytes(httpreq.MaxAnswer)+": показано только начало")
	case code != nil:
		return code
	case in.fail && res.Status >= 400:
		return codeStatus
	}
	return nil
}

func (in *input) write(res *httpreq.Response) error {
	if in.out != "" {
		if !res.Whole() {
			return say(codePartial, "--out: ответ пришел не целиком, файл не записан")
		}
		if err := writeNew(in.out, res.Body); err != nil {
			return say(codePartial, "--out: "+err.Error())
		}
	}
	if in.snapshot != "" {
		data, err := res.Snapshot()
		if err == nil {
			err = writeNew(in.snapshot, data)
		}
		if err != nil {
			return say(codePartial, "--snapshot: "+err.Error())
		}
	}
	return nil
}

func (in *input) print(l httpreq.Look, res *httpreq.Response) error {
	if view.AsJSON {
		a := answer{Request: l, Response: res, Complete: res.Whole()}
		if in.out == "" && res.HasBody {
			text := string(res.Body)
			if utf8.Valid(res.Body) {
				a.Text = &text
			} else {
				text = base64.StdEncoding.EncodeToString(res.Body)
				a.Base64 = &text
			}
		}
		return view.JSON(report.Report{Schema: schema, Data: a})
	}
	paint := ui.OK
	if res.Status >= 400 {
		paint = ui.Bad
	} else if res.Status >= 300 {
		paint = ui.Warn
	}
	ui.Aside(paint, strings.Join(slices.DeleteFunc([]string{statusLine(res), spent(res.Took), size(res)},
		func(s string) bool { return s == "" }), "  "))
	if to := res.Value("Location"); to != "" && res.Status >= 300 && res.Status < 400 {
		ui.Aside(ui.Dim, "Перехода не было, сервер зовет на "+httpreq.Printable(to))
	}
	if in.showHeaders {
		for _, h := range res.Headers {
			ui.Aside(ui.Dim, h.Name+": "+httpreq.Printable(h.Value))
		}
	}
	if in.out != "" || len(res.Body) == 0 {
		return nil
	}
	if !term.IsTerminal(os.Stdout.Fd()) {
		_, err := os.Stdout.Write(res.Body)
		return err
	}
	r := res.Read()
	if r.Kind == httpreq.KindBinary {
		ui.Aside(ui.Dim, "Это байты, в терминал они не выводятся: добавь --out новый-файл")
		return nil
	}
	text := r.Text
	if pretty, err := r.Pretty(); err == nil && !in.raw {
		text = pretty
	}
	ui.Println(strings.TrimSuffix(httpreq.Printable(text), "\n"))
	return nil
}

func statusLine(r *httpreq.Response) string {
	return strings.TrimSpace(strconv.Itoa(r.Status) + " " + httpreq.Printable(r.Reason))
}

func size(r *httpreq.Response) string {
	switch {
	case !r.HasBody:
		return "без тела"
	case r.Wire != int64(len(r.Body)):
		return ui.Bytes(int64(len(r.Body))) + ", по сети " + ui.Bytes(r.Wire)
	}
	return ui.Bytes(int64(len(r.Body)))
}

// spent: время запроса, до десяти секунд - в миллисекундах.
func spent(ms int64) string {
	if ms < 10_000 {
		return strconv.FormatInt(ms, 10) + " мс"
	}
	return ui.Duration(time.Duration(ms) * time.Millisecond)
}
