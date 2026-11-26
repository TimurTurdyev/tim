package main

import (
	"encoding/json"
	"net/http"
	"runtime"
	"strconv"
	"sync"
	"sync/atomic"
	"time"

	"github.com/wailsapp/wails/v3/pkg/application"

	"github.com/TimurTurdyev/tim/internal/app"
)

const (
	portsShown  = 10 * time.Second
	portsHidden = time.Minute
	modsTick    = 2 * time.Second
	menuWidth   = 320
)

// extra: команды только проверочной сборки.
var extra func(a *desk, what, arg string)

// view: все, что знает страница. Времена - миллисекунды эпохи, 0 - еще не было.
type view struct {
	Mac          bool     `json:"mac"`
	Ports        []port   `json:"ports"`
	PortsAt      int64    `json:"portsAt"`
	PortsError   string   `json:"portsError"`
	Servers      []server `json:"servers"`
	ServersKnown bool     `json:"serversKnown"` // список из ~/.ssh/config прочитан
	Mods         []*mod   `json:"mods"`
}

// desk: окно, меню у значка и данные для них.
type desk struct {
	env *app.Env

	mu   sync.Mutex
	view view

	portsBusy, serversBusy atomic.Bool

	app       *application.App
	win, menu *application.WebviewWindow
	tray      *application.SystemTray
}

func now() int64 { return time.Now().UnixMilli() }

// change правит данные под замком, просит страницы перечитать их и обновляет число у значка.
func (a *desk) change(fn func(v *view)) {
	a.mu.Lock()
	fn(&a.view)
	n := 0
	for _, p := range a.view.Ports {
		if p.Group == portForgotten {
			n++
		}
	}
	for _, s := range a.view.Servers {
		if s.Group == serverBad {
			n++
		}
	}
	a.mu.Unlock()
	a.win.ExecJS("window.tim?.pull()")
	a.menu.ExecJS("window.tim?.pull()")
	if a.tray != nil {
		label := ""
		if n > 0 {
			label = strconv.Itoa(n)
		}
		a.tray.SetLabel(label)
	}
}

func (a *desk) call(fn string, args ...string) {
	b, _ := json.Marshal(args)
	a.win.ExecJS("window.tim?." + fn + "(..." + string(b) + ")")
}

func (a *desk) say(text string)           { a.call("toast", text) }
func (a *desk) result(title, text string) { a.call("result", title, text) }

func (a *desk) start() {
	go a.listServers()
	go func() {
		for {
			a.loadPorts()
			// Показ окна обновляет порты сам, поэтому долгая пауза ему не мешает.
			if a.win.IsVisible() {
				time.Sleep(portsShown)
			} else {
				time.Sleep(portsHidden)
			}
		}
	}()
	go func() {
		for {
			a.tickMods(a.win.IsVisible())
			time.Sleep(modsTick)
		}
	}()
}

func (a *desk) show(fn string, args ...string) {
	a.menu.Hide()
	a.win.Show()
	a.win.Focus()
	if fn != "" {
		a.call(fn, args...)
	}
	go a.loadPorts()
}

// api: внутренний адрес страницы. Сетевого порта за ним нет, снаружи он не виден.
func (a *desk) api(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/view", func(w http.ResponseWriter, _ *http.Request) {
		a.mu.Lock()
		b, err := json.Marshal(a.view)
		a.mu.Unlock()
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Cache-Control", "no-store")
		_, _ = w.Write(b)
	})
	mux.HandleFunc("POST /api/do", func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		go a.do(q.Get("what"), q["arg"])
		w.WriteHeader(http.StatusNoContent)
	})
}

func (a *desk) do(what string, args []string) {
	args = append(args, "", "", "", "")
	arg := args[0]
	num := func(i int) int {
		n, err := strconv.Atoi(args[i])
		if err != nil {
			return -1
		}
		return n
	}
	switch what {
	case "ports":
		a.loadPorts()
	case "servers":
		a.loadServers()
	case "mod":
		if m := a.mod(arg); m != nil {
			a.loadMod(m)
		}
	case "step":
		a.runStep(arg, num(1), num(2), args[3])
	case "stop":
		a.stopPort(arg)
	case "copy":
		a.app.Clipboard.SetText(arg)
		a.say("Скопировано")
	case "browse":
		if n := num(0); n > 0 {
			a.failed(a.app.Browser.OpenURL("http://localhost:" + strconv.Itoa(n)))
		}
	case "folder":
		if p, ok := a.port(arg); ok && p.Dir != "" {
			a.failed(a.app.Env.OpenFileManager(p.Dir, false))
		}
	case "source":
		if m := a.mod(arg); m != nil {
			a.failed(a.app.Env.OpenFileManager(m.Path, true))
		}
	case "mods":
		a.failed(a.app.Env.OpenFileManager(ensureModsDir(), false))
	case "zoom":
		a.win.ToggleMaximise()
	case "fit":
		a.menu.SetSize(menuWidth, min(max(num(0), 80), 600))
	case "show":
		a.show("go", arg, args[1])
	case "open":
		a.show("")
	case "quit":
		a.app.Quit()
	default:
		if extra != nil {
			extra(a, what, arg)
		}
	}
}

func (a *desk) failed(err error) {
	if err != nil {
		a.say("Не открылось: " + err.Error())
	}
}

const isMac = runtime.GOOS == "darwin"
