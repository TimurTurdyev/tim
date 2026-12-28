// Окно tim: беды, порты, сайты, серверы и моды на экране, значок в строке меню. Данные и решения берет из пакетов tim,
// само только показывает.
package main

import (
	"embed"
	"io/fs"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"strings"

	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/events"

	"github.com/TimurTurdyev/tim/cmd"
	"github.com/TimurTurdyev/tim/internal/app"
	"github.com/TimurTurdyev/tim/internal/config"
	"github.com/TimurTurdyev/tim/internal/paths"
	"github.com/TimurTurdyev/tim/internal/runner"
)

const hotkey = "Ctrl+OptionOrAlt+T"

var (
	//go:embed ui
	pages embed.FS
	//go:embed icon/tray.png
	trayIcon []byte
	//go:embed icon/app.png
	appIcon []byte
)

func main() {
	environment()
	if len(os.Args) > 1 && os.Args[1] == runWord {
		if err := cmd.ExecuteFor(os.Args[2:], os.Stdout); err != nil {
			log.Fatal(err)
		}
		return
	}
	if len(os.Args) > 1 && os.Args[1] == measureWord {
		measure(os.Stdout)
		return
	}
	if len(os.Args) > 2 && os.Args[1] == visitWord {
		openAsVisitor(os.Args[2])
		return
	}
	runner.NoInput = true
	cfg, err := config.Load()
	if err != nil {
		log.Printf("конфиг %s: %v", config.Path(), err)
		cfg = config.Default()
	}
	a := &desk{env: &app.Env{Cfg: cfg}, muted: loadMuted(), probes: map[string]*probe{}, follows: map[string]*follow{}, watched: map[string]*opened{}, pulse: newLivePulse(), once: newLiveOnce()}
	a.visits = newLiveVisits(a.once.tell)
	a.view.Mac, a.view.started, a.view.Commands = isMac, now(), readers
	a.judge()

	files, err := fs.Sub(pages, "ui")
	if err != nil {
		log.Fatal(err)
	}
	mux := http.NewServeMux()
	mux.Handle("/", application.AssetFileServerFS(files))
	a.api(mux)
	a.siteAPI(mux)
	a.onceAPI(mux)
	a.visits.api(mux)
	a.tools = a.newTools()
	a.tools.api(mux)
	recipesAPI(mux)
	a.requests = &desktopRequests{tools: a.tools}
	a.requests.api(mux)
	a.album = a.newAlbum()
	a.album.api(mux)
	a.key = a.newQuickKey()
	a.key.api(mux)
	a.updates = a.newUpdates()
	a.view.Update = a.updates.first()
	a.view.Theme = loadTheme()

	if isMac && !hidden {
		takeOver()
	}
	a.app = application.New(application.Options{
		Name:        "tim",
		Description: "Что не так на Mac, сайтах и серверах",
		Icon:        appIcon,
		Assets:      application.AssetOptions{Handler: withPolicy(mux), DisableLogging: true},
		OnShutdown: func() {
			a.album.halt()
			a.requests.clear()
			a.haltSites()
			a.once.clear()
			a.visits.drop("")
			a.pulse.end()
			runner.StopCaptures()
			a.updates.leave()
		},
		ShouldQuit:     a.mayQuit,
		Linux:          application.LinuxOptions{DisableQuitOnLastWindowClosed: true, ProgramName: "tim-desktop"},
		SingleInstance: &application.SingleInstanceOptions{UniqueID: appID, OnSecondInstanceLaunch: func(application.SecondInstanceData) { a.show("") }},
	})
	paintApp(a.view.Theme)
	a.windows()
	a.app.Event.OnApplicationEvent(events.Common.ApplicationStarted, func(*application.ApplicationEvent) { a.start() })
	if err := a.app.Run(); err != nil {
		log.Fatal(err)
	}
}

func (a *desk) windows() {
	if isMac { // на Linux меню встало бы лишней строкой в окне
		menu := a.app.NewMenu()
		menu.AddRole(application.AppMenu)
		menu.AddRole(application.EditMenu)
		menu.AddRole(application.WindowMenu)
		a.app.Menu.Set(menu)
	}

	back := application.NewRGB(32, 34, 39)
	// WebKitGTK не считает раскладку невидимого окна, поэтому на Linux проверочное окно показывается.
	a.win = a.app.Window.NewWithOptions(application.WebviewWindowOptions{
		Name: "main", Title: "tim", URL: "/", Width: 1080, Height: 680, MinWidth: 980, MinHeight: 480,
		Hidden: hidden && isMac, DefaultContextMenuDisabled: true, BackgroundColour: back, EnableFileDrop: true,
		Mac: application.MacWindow{TitleBar: application.MacTitleBarHidden},
	})
	a.menu = a.app.Window.NewWithOptions(application.WebviewWindowOptions{
		Name: "menu", Title: "tim", URL: "/?menu", Width: menuWidth, Height: 200, Hidden: true, Frameless: true, AlwaysOnTop: true,
		DisableResize: true, HideOnEscape: true, HideOnFocusLost: true, DefaultContextMenuDisabled: true, BackgroundColour: back,
	})
	// Закрытое окно прячется: значок в строке меню и общая клавиша открывают его сразу.
	for _, w := range []*application.WebviewWindow{a.win, a.menu} {
		w.RegisterHook(events.Common.WindowClosing, func(e *application.WindowEvent) {
			e.Cancel()
			switch {
			case w != a.win:
				w.Hide()
			case a.album.busy() || a.requests.busy():
				a.call("askStop", "close")
			default:
				a.closeMain()
			}
		})
	}
	// Чужое окно поверх нашего - еще не уход: страница открыта, поэтому WindowHide, который приходит и тогда, не годится.
	a.win.OnWindowEvent(events.Common.WindowMinimise, func(*application.WindowEvent) { a.pulse.cut(pulseHidden) })
	a.quickWindow()
	a.win.OnWindowEvent(events.Common.WindowFilesDropped, func(e *application.WindowEvent) {
		if at := e.Context().DropTargetDetails(); at != nil {
			go a.dropped(at.Attributes["data-file-drop-target"], e.Context().DroppedFiles())
		}
	})
	if isMac {
		a.app.Event.OnApplicationEvent(events.Mac.ApplicationDidHide, func(*application.ApplicationEvent) { a.pulse.cut(pulseHidden) })
		a.app.Event.OnApplicationEvent(events.Mac.ApplicationShouldHandleReopen, func(*application.ApplicationEvent) { a.show("") })
	}
	if hidden {
		return
	}
	a.tray = a.app.SystemTray.New()
	if isMac {
		a.tray.SetTemplateIcon(trayIcon)
	} else {
		a.tray.SetIcon(appIcon)
	}
	a.badge(a.view.Summary)
	a.tray.AttachWindow(a.menu).WindowOffset(5)
	if err := a.app.GlobalShortcut.Register(hotkey, func() { a.show("find") }); err != nil {
		log.Printf("общая клавиша %s: %v", hotkey, err)
	}
}

// environment: программа, открытая из Finder или меню, получает короткий PATH и не знает языка: без этого
// не нашлись бы docker и моды, а ps и lsof испортили бы кириллицу в путях.
func environment() {
	home := paths.Home()
	dirs := filepath.SplitList(os.Getenv("PATH"))
	for _, d := range []string{home + "/go/bin", home + "/.local/bin", "/opt/homebrew/bin", "/usr/local/bin", home + "/.orbstack/bin", "/usr/sbin", "/sbin"} {
		if st, err := os.Stat(d); err == nil && st.IsDir() && !strings.Contains(":"+os.Getenv("PATH")+":", ":"+d+":") {
			dirs = append(dirs, d)
		}
	}
	_ = os.Setenv("PATH", strings.Join(dirs, string(filepath.ListSeparator)))
	if os.Getenv("LANG") == "" && os.Getenv("LC_ALL") == "" && os.Getenv("LC_CTYPE") == "" {
		lang := "C.UTF-8"
		if isMac {
			lang = "en_US.UTF-8"
		}
		_ = os.Setenv("LANG", lang)
	}
}
