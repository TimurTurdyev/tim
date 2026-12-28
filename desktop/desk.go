package main

import (
	"encoding/json"
	"io"
	"net/http"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/wailsapp/wails/v3/pkg/application"

	"github.com/TimurTurdyev/tim/internal/app"
	"github.com/TimurTurdyev/tim/internal/cache"
	"github.com/TimurTurdyev/tim/internal/domaudit"
	"github.com/TimurTurdyev/tim/internal/oneoff"
	"github.com/TimurTurdyev/tim/internal/sites"
	"github.com/TimurTurdyev/tim/report"
)

const (
	portsShown  = 10 * time.Second
	portsHidden = time.Minute
	macShown    = 30 * time.Second
	macHidden   = 3 * time.Minute
	savedTick   = time.Minute
	modsTick    = 2 * time.Second
	menuWidth   = 360
)

// extra: команды только проверочной сборки.
var extra func(a *desk, what, arg string)

// view: все, что знает страница. Времена - миллисекунды эпохи, 0 - еще не было.
type view struct {
	Mac          bool           `json:"mac"`
	Ports        []port         `json:"ports"`
	PortsAt      int64          `json:"portsAt"`
	PortsError   string         `json:"portsError"`
	Servers      []server       `json:"servers"`
	ServersKnown bool           `json:"serversKnown"` // список из ~/.ssh/config прочитан
	Pulse        *pulseView     `json:"pulse,omitempty"`
	PulseGate    pulseGate      `json:"pulseGate"`
	Once         *onceView      `json:"once,omitempty"`
	OnceGate     pulseGate      `json:"onceGate"`
	Recent       []oneoff.Brief `json:"recent"` // разовые проверки этого окна, последние сверху
	Stars        []string       `json:"stars"`  // избранные из своих сайтов
	Logins       []login        `json:"logins"`
	LoginsKnown  bool           `json:"loginsKnown"`
	LoginsError  string         `json:"loginsError"`
	Mods         []*mod         `json:"mods"`
	Sites        []site         `json:"sites"`
	SitesKnown   bool           `json:"sitesKnown"` // список из конфига прочитан
	SitesError   string         `json:"sitesError"`
	SitesOdd     []sites.Odd    `json:"sitesOdd,omitempty"` // записи списка, которые не проверяются
	SitesLog     int64          `json:"sitesLog"`           // когда менялся журнал проверок
	Daily        *sites.Daily   `json:"daily,omitempty"`
	Machine      mac            `json:"machine"`
	Troubles     []trouble      `json:"troubles"`
	Summary      summary        `json:"summary"`
	Runs         []*run         `json:"runs"`
	Disk         diskView       `json:"disk"`
	Commands     []reader       `json:"commands"`
	Update       updateView     `json:"update"`
	Theme        string         `json:"theme,omitempty"`

	domainNews []report.Finding
	started    int64
}

// desk: окно, меню у значка и данные для них.
type desk struct {
	env *app.Env

	mu   sync.Mutex
	view view

	probes map[string]*probe // проверки по шагам, под mu
	turns  int

	follows    map[string]*follow // наблюдения, под mu
	watched    map[string]*opened // последний ответ остановленного наблюдения, под mu
	sitesStamp string             // с какими файлами прочитаны сайты; только в цикле start

	muted      map[string]string // скрытые беды: что именно было не так
	mutedDirty bool

	sitesMu sync.Mutex // сайты читаются из кэша и показываются по очереди: старое чтение не ляжет поверх нового

	serversMu   sync.Mutex // то же для серверов и входов: отключенный вход не вернется из старого чтения
	loginsMu    sync.Mutex
	loginsStamp string // с какими файлами прочитаны входы

	pulse  *livePulse  // наблюдение за сервером
	once   *liveOnce   // разовая проверка сайта
	visits *liveVisits // сайт глазами посетителя

	dailyMu sync.Mutex // расписание сайтов меняется и читается по очереди

	diskMu    sync.Mutex
	diskSaved time.Time // когда записан показанный замер

	portsBusy, serversBusy, macBusy atomic.Bool

	app       *application.App
	win, menu *application.WebviewWindow
	tray      *application.SystemTray
	tools     *desktopTools
	requests  *desktopRequests
	album     *album
	quick     *application.WebviewWindow // только на Mac
	key       *quickKey
	updates   *updates
	active    atomic.Bool // tim - активная программа
	leaving   atomic.Bool // человек подтвердил выход с незаконченным
}

func now() int64 { return time.Now().UnixMilli() }

// change правит данные под замком, просит страницы перечитать их и обновляет подпись у значка.
func (a *desk) change(fn func(v *view)) {
	a.mu.Lock()
	fn(&a.view)
	muted := a.judge()
	sum := a.view.Summary
	a.mu.Unlock()
	if muted != nil {
		a.failed(cache.Store(mutedPath(), muted, 0o600))
	}
	a.win.ExecJS("window.tim?.pull()")
	a.menu.ExecJS("window.tim?.pull()")
	a.badge(sum)
}

func (a *desk) badge(s summary) {
	if a.tray != nil {
		a.tray.SetLabel(s.label)
		a.tray.SetTooltip("tim: " + s.Text)
	}
}

func (a *desk) call(fn string, args ...string) {
	b, _ := json.Marshal(append([]string{}, args...))
	a.win.ExecJS("window.tim?." + fn + "(..." + string(b) + ")")
}

func (a *desk) askPlace(name string) (string, error) {
	return a.app.Dialog.SaveFile().SetFilename(name).CanCreateDirectories(true).AttachToWindow(a.asking()).PromptForSingleSelection()
}

// asking: окно, из которого спрашивают место.
func (a *desk) asking() application.Window {
	if a.quick != nil && a.quick.IsVisible() && a.quick.IsFocused() {
		return a.quick
	}
	return a.win
}

// askPictures: файлы или папка из системного окна; ссылки не раскрываются.
func (a *desk) askPictures(folder bool) ([]string, error) {
	d := a.app.Dialog.OpenFile().CanChooseDirectories(folder).CanChooseFiles(!folder).ResolvesAliases(false).AttachToWindow(a.win)
	if folder {
		one, err := d.SetTitle("Папка с картинками").PromptForSingleSelection()
		if one == "" {
			return nil, err
		}
		return []string{one}, err
	}
	return d.SetTitle("Картинки").AddFilter("Картинки", "*.png;*.jpg;*.jpeg;*.webp;*.gif;*.bmp;*.tif;*.tiff").PromptForMultipleSelection()
}

func (a *desk) askFolder() (string, error) {
	return a.app.Dialog.OpenFile().CanChooseDirectories(true).CanChooseFiles(false).CanCreateDirectories(true).ResolvesAliases(false).
		SetTitle("Куда сложить результат").AttachToWindow(a.win).PromptForSingleSelection()
}

// dropped: файлы бросили на открытый инструмент.
func (a *desk) dropped(tool string, paths []string) {
	if tool != "image" && len(paths) > 1 {
		paths = paths[:1]
	}
	name, trouble := a.album.drop(paths)
	switch {
	case trouble != "":
		a.say(trouble)
	case name != "":
		a.call("dropped", name)
	}
	a.call("pictures")
}

// albumEnded: очередь видна в своем разделе, в остальных о конце говорит строка внизу.
func (a *desk) albumEnded(text string) { a.call("pictures", text) }

// closeMain прячет окно и стирает все, что в нем было. Готовые картинки остаются на диске.
func (a *desk) closeMain() {
	a.pulse.cut(pulseClosed)
	a.once.clear()
	a.visits.drop("")
	a.album.clear()
	a.requests.clear()
	a.win.ExecJS("window.tim?.wipe()")
	a.tools.haltIf(func(id string) bool { return !strings.HasPrefix(id, quickMark) })
	a.win.Hide()
}

// mayQuit: с работающей очередью и несохраненным запросом программа сначала спрашивает.
func (a *desk) mayQuit() bool {
	if a.leaving.Load() || !a.album.busy() && !a.requests.busy() {
		return true
	}
	go func() {
		a.show("")
		a.call("askStop", "quit")
	}()
	return false
}

func (a *desk) say(text string)           { a.call("toast", text) }
func (a *desk) result(title, text string) { a.call("result", title, text) }

func (a *desk) start() {
	if isMac {
		go a.key.begin()
	}
	go a.follow()
	go a.loadDaily()
	go a.showPulse()
	go a.showOnce()
	go a.watchUpdates()
	go func() {
		for {
			a.loadMac()
			a.pause(macShown, macHidden)
		}
	}()
	go func() {
		for {
			a.loadPorts()
			a.pause(portsShown, portsHidden)
		}
	}()
	go func() {
		for {
			a.watchLogins()
			a.watchSites()
			a.tickMods(a.win.IsVisible())
			time.Sleep(modsTick)
		}
	}()
}

// pause: показ окна обновляет порты и Mac сам, поэтому долгая пауза скрытого ему не мешает.
func (a *desk) pause(shown, hidden time.Duration) {
	if a.win.IsVisible() {
		time.Sleep(shown)
	} else {
		time.Sleep(hidden)
	}
}

func (a *desk) show(fn string, args ...string) {
	a.menu.Hide()
	if !hidden { // проверочное окно не показывается и фокус не забирает
		a.win.Show()
		a.win.Focus()
	}
	if fn != "" {
		a.call(fn, args...)
	}
	go a.loadPorts()
	go a.loadMac()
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
	mux.HandleFunc("GET /scheme.js", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/javascript; charset=utf-8")
		_, _ = io.WriteString(w, domaudit.SchemeJS)
	})
	mux.HandleFunc("GET /api/run", a.runResult)
	mux.HandleFunc("POST /api/run/file", a.runFile)
	mux.HandleFunc("POST /api/login", a.loginEdit)
	mux.HandleFunc("POST /api/do", func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		go a.do(q.Get("what"), q["arg"])
		w.WriteHeader(http.StatusNoContent)
	})
}

func (a *desk) do(what string, args []string) {
	args = append(args, "", "", "", "", "", "")
	arg := args[0]
	num := func(i int) int {
		n, err := strconv.Atoi(args[i])
		if err != nil {
			return -1
		}
		return n
	}
	switch what {
	case "now": // только эта машина: сайты и серверы проверяются отдельной кнопкой
		go a.loadPorts()
		a.loadMac()
	case "outside":
		go a.loadSites("")
		a.loadServers()
	case "sites":
		a.loadSites(arg)
	case "steps":
		a.runSteps(arg)
	case "follow":
		a.startFollow(arg, args[1])
	case "follow-stop":
		a.stopFollow(arg)
	case "steps-stop":
		a.stopSteps(arg)
	case "run":
		a.runLine(arg, args[1] == "sure")
	case "run-here":
		a.runHere(arg)
	case "disk":
		a.measureDisk()
	case "disk-stop":
		a.stopMeasure()
	case "place":
		a.showPlace(arg)
	case "access":
		a.askAccess()
	case "halt":
		a.stopRun(arg)
	case "mute":
		a.mute(arg, true)
	case "unmute":
		a.mute(arg, false)
	case "ports":
		a.loadPorts()
	case "servers":
		a.loadServers()
	case "pulse":
		a.startPulse(gateOf(arg, args[1]), args[2], args[3], args[4], args[5])
	case "pulse-stop":
		a.pulse.stop(gateOf(arg, args[1]), "")
	case "pulse-leave":
		a.leavePulse(gateOf(arg, args[1]), args[2] == "filter")
	case "logins":
		a.listLogins()
	case "login-off":
		a.setLogin(arg, true)
	case "login-on":
		a.setLogin(arg, false)
	case "login-open":
		a.openLogin(arg)
	case "mod":
		if m := a.mod(arg); m != nil {
			a.loadMod(m)
		}
	case "step":
		a.runStep(arg, num(1), num(2), args[3])
	case "stop":
		a.stopPort(arg)
	case "copy":
		if err := a.tools.copy(arg); err != nil {
			a.say("Не скопировано: " + err.Error())
			return
		}
		a.say("Скопировано")
	case "browse":
		if n := num(0); n > 0 {
			a.failed(a.app.Browser.OpenURL("http://localhost:" + strconv.Itoa(n)))
		}
	case "site":
		if a.isSite(arg) {
			a.failed(a.app.Browser.OpenURL("https://" + arg))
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
	case "update-look":
		a.lookUpdate(true)
	case "update":
		a.runUpdate()
	case "update-page":
		a.failed(a.app.Browser.OpenURL(releasesPage))
	case "keep-one":
		a.keepOne()
	case "copy-show":
		a.showCopy(arg)
	case "update-restart":
		a.updates.reopenAt.Store(now())
		if a.mayQuit() {
			a.app.Quit()
		}
	case "theme":
		a.setTheme(arg)
	case "zoom":
		a.win.ToggleMaximise()
	case "fit":
		a.menu.SetSize(menuWidth, min(max(num(0), 80), 600))
	case "show":
		a.show("go", arg, args[1])
	case "open":
		a.show("")
	case "quick":
		a.showQuick()
	case "quick-close":
		a.hideQuick()
	case "close-sure":
		a.closeMain()
	case "quit-sure":
		a.leaving.Store(true)
		a.album.clear()
		a.app.Quit()
	case "quit":
		if a.mayQuit() {
			a.app.Quit()
		}
	default:
		if extra != nil {
			extra(a, what, arg)
		}
	}
}

func (a *desk) failed(err error) {
	if err != nil {
		a.say("Не вышло: " + err.Error())
	}
}

const isMac = runtime.GOOS == "darwin"
