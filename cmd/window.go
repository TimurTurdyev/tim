package cmd

import (
	"encoding/json"
	"errors"
	"io"
	"strings"
	"time"

	"github.com/TimurTurdyev/tim/internal/app"
	"github.com/TimurTurdyev/tim/internal/runner"
	"github.com/TimurTurdyev/tim/internal/servers"
	"github.com/TimurTurdyev/tim/internal/sites"
	"github.com/TimurTurdyev/tim/internal/tui"
	"github.com/TimurTurdyev/tim/internal/ui"
	"github.com/TimurTurdyev/tim/internal/view"
	"github.com/TimurTurdyev/tim/report"
)

// Result: итог команды для окна. Report пуст, если команда печатает просто текст - он в Text.
type Result struct {
	Report json.RawMessage `json:"report,omitempty"`
	Text   string          `json:"text,omitempty"`
	Error  string          `json:"error,omitempty"`
	// Answers: ответы для карточек сайтов, отчет для этого не разбирают.
	Answers []sites.Answer `json:"answers,omitempty"`
	// Silent: сервер не ответил, причина как в сводке серверов.
	Silent string `json:"silent,omitempty"`
	// Login: какой вход не ответил.
	Login string `json:"login,omitempty"`
	// Asked: когда спросили сервер, если снято его обычное состояние.
	Asked time.Time `json:"asked,omitzero"`
	// Files: что к отчету можно сохранить.
	Files []sites.File `json:"files,omitempty"`
	// Overview: части отчета для страницы сайта, где собраны все проверки.
	Overview *sites.Overview `json:"overview,omitempty"`
}

// ExecuteFor выполняет команду tim без терминала и вопросов и пишет Result в out.
func ExecuteFor(args []string, out io.Writer) error {
	mount()
	assignGroups()
	root.SetFlagErrorFunc(flagSuggestion)
	runner.NoInput, tui.Disabled = true, true
	root.SetArgs(args)
	root.SetOut(ui.Writer())
	root.SetErr(ui.Writer())
	var err error
	text, rep := view.Capture(func() { err = root.Execute() })
	res := Result{Text: strings.TrimRight(ui.StripANSI(text), "\n "), Answers: sites.Answers(rep, err), Asked: servers.Printed(), Overview: sites.OverviewOf(rep)}
	if s, ok := errors.AsType[servers.Silent](err); ok {
		res.Silent, res.Login = s.Why, s.Login
	}
	if rep != nil {
		raw, encErr := report.Encode(*rep)
		if encErr != nil {
			return encErr
		}
		res.Report = raw
		if res.Files, encErr = sites.Files(rep); encErr != nil {
			return encErr
		}
	}
	switch _, verdict := errors.AsType[ui.Verdict](err); {
	case err == nil:
	case errors.Is(err, app.ErrCanceled):
		res.Error = "команда ждет ответа, выполни ее в терминале"
	case !verdict || rep == nil && res.Text == "":
		res.Error = translateError(err.Error())
	}
	return json.NewEncoder(out).Encode(res)
}
