package main

import (
	"encoding/json"
	"errors"
	"net/http"
	"os"
	"strings"

	"github.com/TimurTurdyev/tim/internal/runner"
	"github.com/TimurTurdyev/tim/internal/servers"
	"github.com/TimurTurdyev/tim/internal/sshconf"
)

// login: запись ~/.ssh/config для страницы.
type login = servers.Login

// loginAnswer: разница до записи или итог после нее. Changed - файл успел измениться, разницу надо показать заново.
type loginAnswer struct {
	Plan    *sshconf.Plan `json:"plan,omitempty"`
	Done    *sshconf.Done `json:"done,omitempty"`
	Note    string        `json:"note,omitempty"`
	Error   string        `json:"error,omitempty"`
	Changed bool          `json:"changed,omitempty"`
}

// watchLogins перечитывает входы, когда ~/.ssh/config или отметки tim поменяли из терминала, редактора или другого окна.
func (a *desk) watchLogins() {
	a.loginsMu.Lock()
	defer a.loginsMu.Unlock()
	if now := servers.LoginsStamp(); now != a.loginsStamp {
		a.loginsStamp = now
		a.listLogins()
		a.listServers()
	}
}

func (a *desk) listLogins() {
	a.serversMu.Lock()
	defer a.serversMu.Unlock()
	list, err := servers.Logins()
	a.change(func(v *view) {
		v.LoginsError = ""
		if err != nil {
			v.LoginsError = err.Error()
			return
		}
		v.Logins, v.LoginsKnown = list, true
	})
}

func (a *desk) setLogin(alias string, off bool) {
	if err := servers.SetOff(alias, off); err != nil {
		a.failed(err)
		return
	}
	a.listLogins()
	a.listServers()
	if off {
		a.say(alias + " больше не опрашивается. Сам ssh работает как раньше")
	} else {
		a.say(alias + " снова в опросе")
	}
}

func (a *desk) openLogin(alias string) {
	list, err := sshconf.List()
	if err != nil {
		a.failed(err)
		return
	}
	for _, e := range list {
		if e.Alias != alias {
			continue
		}
		editor := os.Getenv("VISUAL")
		if editor == "" {
			editor = os.Getenv("EDITOR")
		}
		args := servers.EditorArgs(editor, e.Line, false)
		if len(args) == 0 {
			a.say("Открыть нечем: " + sshconf.Place(e.Line))
			return
		}
		a.say("Открываю " + sshconf.Place(e.Line))
		if _, err := runner.Quiet(args[0], args[1:]...); err != nil {
			a.failed(err)
		}
		return
	}
	a.say("В ~/.ssh/config больше нет " + alias)
}

// loginEdit: сначала разница, потом запись ровно ее - по коду из ответа.
func (a *desk) loginEdit(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	alias, drop, code := q.Get("alias"), q.Get("drop") != "", q.Get("code")
	host, user, port := strings.TrimSpace(q.Get("host")), strings.TrimSpace(q.Get("user")), strings.TrimSpace(q.Get("port"))
	var out loginAnswer
	var err error
	switch {
	case code == "":
		var p sshconf.Plan
		if drop {
			p, err = sshconf.Remove(alias)
		} else {
			p, err = sshconf.Edit(alias, host, user, port)
		}
		out.Plan = &p
	default:
		var d sshconf.Done
		if drop {
			d, err = servers.RemoveLogin(alias, code)
		} else {
			d, err = servers.EditLogin(alias, host, user, port, code)
		}
		out.Done, out.Note = &d, sshconf.RestoreNote
		go a.watchLogins()
	}
	if err != nil {
		out = loginAnswer{Error: err.Error(), Changed: errors.Is(err, sshconf.ErrChanged)}
	}
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	_ = json.NewEncoder(w).Encode(out)
}
