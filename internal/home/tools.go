package home

import (
	"context"
	"strings"

	"github.com/TimurTurdyev/tim/internal/config"
	"github.com/TimurTurdyev/tim/internal/kit"
	"github.com/TimurTurdyev/tim/internal/runner"
	"github.com/TimurTurdyev/tim/internal/tools"
	"github.com/TimurTurdyev/tim/internal/tui"
	"github.com/TimurTurdyev/tim/internal/ui"
	"github.com/TimurTurdyev/tim/report"
)

// Инструменты tim tool в разделе "Утилиты". Введенное и примеры идут в них из памяти, а не аргументами:
// в недавнем остается только имя команды.

const toolPrefix = "tool "

// toolOf: строка из одного имени инструмента - "tool json".
func toolOf(args []string) (kit.Entry, bool) {
	if len(args) != 2 || args[0] != "tool" {
		return kit.Entry{}, false
	}
	return kit.Find(args[1])
}

func rowTool(row *tui.BoardRow) *kit.Entry {
	if row == nil {
		return nil
	}
	e, ok := toolOf(strings.Fields(row.ID))
	if !ok {
		return nil
	}
	return &e
}

func hasSample(row *tui.BoardRow) bool {
	e := rowTool(row)
	if e == nil || e.None {
		return false
	}
	return e.Sample.Text != "" || e.ID == "jwt" || e.ID == "cert"
}

// takesLine: у инструмента для файлов бывает и одна строка - токен, кусок JSON.
func takesLine(row *tui.BoardRow) bool {
	e := rowTool(row)
	return e != nil && !e.Line && !e.More && (e.ID == "jwt" || e.Sample.Text != "" && e.Sample.More == "")
}

func toolRows(nameW int) []tui.BoardRow {
	var out []tui.BoardRow
	for _, e := range kit.Catalog {
		what := e.Title + ": " + e.Hint
		use, examples := tools.ToolUse(e)
		card := &tui.Card{Title: e.Title, Sub: e.Hint, Facts: []tui.Fact{{Label: "вызов", Value: strings.TrimPrefix(use, "tim ")}},
			Extra: []string{ui.Dim("в терминале:")}}
		card.Extra = append(card.Extra, examples...)
		switch {
		case e.None:
			card.Enter = "выполнить сразу"
		case e.Line:
			card.Enter = "ввести значение - строкой внизу"
		case takesExpr(e):
			card.Enter = "выражение и путь к файлу"
		case e.More:
			card.Enter = "пути к двум файлам"
		default:
			card.Enter = "путь к файлу и флаги"
		}
		out = append(out, tui.BoardRow{ID: toolPrefix + e.ID, Group: kit.Groups[e.Group], Find: what + " " + e.Words,
			Cells: ui.Pad(toolPrefix+e.ID, nameW+3) + ui.Dim(what), Card: card})
	}
	return out
}

func takesExpr(e kit.Entry) bool { return e.ID == "jsonpath" || e.ID == "regex" }

// openTool: что делает enter - сразу, со значением или с файлом.
func (h *Home) openTool(e kit.Entry) tui.Action {
	switch {
	case e.None:
		return h.result([]string{"tool", e.ID})
	case e.Line:
		return lineTool(e)
	}
	use, examples := tools.ToolUse(e)
	place := "файл"
	for _, ex := range examples {
		if rest, ok := strings.CutPrefix(ex, "tim tool "+e.ID+" "); ok && !strings.ContainsAny(rest, "|<>") {
			place = rest
			break
		}
	}
	return tui.Action{Ask: &tui.Ask{Placeholder: place, Hint: strings.TrimPrefix(use, "tim "), Done: func(text string) tui.Action {
		return h.fileTool(append([]string{e.ID}, splitArgs(text)...))
	}}}
}

// fileTool: инструмент с путями и флагами; в заголовке только имя.
func (h *Home) fileTool(args []string) tui.Action {
	line := []string{"tool"}
	for _, a := range args {
		line = append(line, config.ExpandHome(a))
	}
	act := toolResult(args[0], func(ctx context.Context) (string, *report.Report, error) {
		out, rep, err := h.capture(ctx, line, true)
		if c, _, ferr := h.root.Find(line); err == nil && ferr == nil {
			remember(c, line, h.utils)
		}
		return out, rep, err
	})
	return act
}

// lineTool: значение одной строкой, прямо в память.
func lineTool(e kit.Entry) tui.Action {
	place := e.Sample.Text
	if !e.Line {
		place = "строка"
	}
	return tui.Action{Ask: &tui.Ask{Placeholder: place, Hint: e.Title + ": " + e.Hint, Done: func(text string) tui.Action {
		return runLocal(e, kit.Request{Text: text})
	}}}
}

func sampleTool(e kit.Entry) tui.Action {
	q, _ := e.Example()
	return runLocal(e, q)
}

func runLocal(e kit.Entry, q kit.Request) tui.Action {
	return toolResult(e.ID, func(context.Context) (string, *report.Report, error) {
		var err error
		out := ui.Capture(func() { err = tools.Local(context.Background(), e, q) })
		return out, nil, err
	})
}

func toolResult(id string, run func(context.Context) (string, *report.Report, error)) tui.Action {
	return tui.Action{Push: tui.NewReportResult(toolPrefix+id, run, tui.ResultOpts{Copy: runner.ToClipboard})}
}
