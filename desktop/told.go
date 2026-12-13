package main

import (
	"context"
	"errors"
	"slices"
	"strings"
	"time"

	"github.com/TimurTurdyev/tim/cmd"
	"github.com/TimurTurdyev/tim/internal/servers"
	"github.com/TimurTurdyev/tim/internal/sites"
	"github.com/TimurTurdyev/tim/report"
)

// Чем закончился вопрос; о записанных ответах говорят состояния пакета sites.
const (
	toldAsking  = "asking"
	toldFailed  = "failed"
	toldStopped = "stopped"
)

// told: что разбор сказал об одном сайте или сервере. Check пуст, если речь обо всем сразу.
type told struct {
	From  string       `json:"from"`
	Ref   string       `json:"ref"`
	Check string       `json:"check,omitempty"`
	State string       `json:"state"`
	Level report.Level `json:"level"`
	Text  string       `json:"text,omitempty"`
	At    int64        `json:"at,omitempty"`
}

// fullServer: сервер, если команда снимает его обычное состояние, а не частный отчет.
func fullServer(args []string) (string, bool) {
	if len(args) != 2 || args[0] != "server" || strings.HasPrefix(args[1], "-") {
		return "", false
	}
	return args[1], true
}

// asks: о каких карточках спрашивает команда; зовется под замком.
func asks(v *view, args []string) []told {
	if alias, ok := fullServer(args); ok {
		if slices.ContainsFunc(v.Servers, func(s server) bool { return s.Name == alias }) {
			return []told{{From: fromServer, Ref: alias, State: toldAsking}}
		}
		return nil
	}
	hosts := make([]string, 0, len(v.Sites))
	for _, s := range v.Sites {
		hosts = append(hosts, s.Name)
	}
	return aboutSites(args, hosts, toldAsking, "")
}

func aboutSites(args, hosts []string, state, why string) []told {
	var out []told
	check, about := sites.Asked(args, hosts)
	for _, h := range about {
		out = append(out, told{From: fromSite, Ref: h, Check: check, State: state, Text: why})
	}
	return out
}

// keep отдает ответы разбора карточкам. Остановленный и неудачный разбор в них ничего не меняет, но о нем сказано.
func (a *desk) keep(args []string, asked time.Time, res cmd.Result, err error) []told {
	state, why := "", res.Error
	switch {
	case errors.Is(err, context.Canceled):
		state = toldStopped
	case err != nil:
		state, why = toldFailed, err.Error()
	case res.Error != "":
		state = toldFailed
	}
	if alias, ok := fullServer(args); ok {
		if res.Silent != "" {
			why = res.Silent
		}
		return a.keepServer(alias, res.Login, asked, res.Asked, state, why)
	}
	hosts := a.siteNames()
	if err != nil || len(res.Answers) == 0 {
		if state == "" {
			return nil
		}
		return aboutSites(args, hosts, state, why)
	}
	var out []told
	for _, k := range sites.Keep(hosts, res.Answers, asked) {
		t := told{From: fromSite, Ref: k.Host, Check: k.Check.Name, State: k.State, Level: k.Check.Level, Text: k.Check.Text}
		out = append(out, t)
	}
	_, _ = a.listSites()
	return out
}

// siteNames: без прочитанного списка ответы разбора отдавать некому.
func (a *desk) siteNames() []string {
	cfg, err := a.readConfig()
	if err != nil {
		return nil
	}
	return sites.Hosts(cfg)
}

// keepServer обновляет карточку сервера, до которого дошла или не дошла команда server. taken - время ее ответа: в кэше
// уже может лежать чужой, более новый.
func (a *desk) keepServer(alias, login string, asked, taken time.Time, state, why string) []told {
	targets := servers.Targets(a.env, nil)
	a.listServers() // теперь ответ ssh, чей это вход, запомнен, и строка сверяется с ним
	for _, t := range targets {
		if !servers.Same(t.Alias, alias) {
			continue
		}
		out := told{From: fromServer, Ref: t.Alias, State: state, Text: why}
		if state != toldStopped {
			at := a.putServer(t.Alias, login, asked, why, false)
			if state == "" && !taken.IsZero() && at == taken.UnixMilli() {
				out.State, out.At = sites.Taken, at
			}
		}
		if out.State == "" {
			return nil
		}
		return []told{out}
	}
	return nil
}
