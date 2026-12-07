package main

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"slices"
	"strings"
	"sync"

	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/events"

	"github.com/TimurTurdyev/tim/internal/cache"
	"github.com/TimurTurdyev/tim/internal/paths"
)

const quickMark = "q" // с нее начинаются операции быстрого окна

// quickKeys: сочетания на выбор, все с Ctrl+Option. T занята окном tim.
var quickKeys = []string{"I", "J", "K", "B", "Y"}

type quickSetting struct {
	On  bool   `json:"on"`
	Key string `json:"key"`
}

// quickView: настройка для страницы. Trouble - почему включенная клавиша сейчас не работает.
type quickView struct {
	quickSetting
	Mac     bool     `json:"mac"`
	Keys    []string `json:"keys"`
	Trouble string   `json:"trouble,omitempty"`
	Error   string   `json:"error,omitempty"`
}

// quickKey: клавиша быстрого окна. Пока человек не включил, не занимает ничего.
type quickKey struct {
	busy func(letter string) error
	bind func(letter string) error
	free func(letter string) error
	save func(s quickSetting) error

	mu      sync.Mutex
	set     quickSetting
	bound   string // что занято сейчас
	trouble string
}

func quickPath() string { return cache.Path(paths.State("window"), "quick") }

func loadQuick() quickSetting {
	e, ok := cache.Load[quickSetting](quickPath())
	if !ok || !slices.Contains(quickKeys, e.Value.Key) {
		return quickSetting{Key: quickKeys[0]}
	}
	return e.Value
}

func (k *quickKey) look() quickView {
	k.mu.Lock()
	defer k.mu.Unlock()
	return quickView{quickSetting: k.set, Mac: isMac, Keys: quickKeys, Trouble: k.trouble}
}

// begin включает сохраненное при запуске. Занятая клавиша настройку не сбрасывает.
func (k *quickKey) begin() {
	k.mu.Lock()
	defer k.mu.Unlock()
	if !k.set.On {
		return
	}
	if err := k.take(k.set.Key); err != nil {
		k.trouble = err.Error()
	}
}

func (k *quickKey) take(letter string) error {
	if err := k.busy(letter); err != nil {
		return err
	}
	if err := k.bind(letter); err != nil {
		return errors.New("macOS не дала занять это сочетание")
	}
	k.bound = letter
	return nil
}

// change: новая клавиша сначала занимается и записывается, и только потом отпускается прежняя.
func (k *quickKey) change(to quickSetting) error {
	k.mu.Lock()
	defer k.mu.Unlock()
	if !slices.Contains(quickKeys, to.Key) {
		return errors.New("такого сочетания в списке нет")
	}
	was := k.bound
	if to.On && was != to.Key {
		if err := k.take(to.Key); err != nil {
			return err
		}
	}
	if err := k.save(to); err != nil {
		if k.bound != was {
			_ = k.free(k.bound)
			k.bound = was
		}
		return errors.New("настройка не записалась, осталась прежняя")
	}
	k.set, k.trouble = to, ""
	if was == "" || to.On && was == to.Key {
		return nil
	}
	if !to.On {
		k.bound = ""
	}
	if err := k.free(was); err != nil {
		return errors.New("прежнее сочетание не освободилось: оно отпустится после перезапуска tim")
	}
	return nil
}

func (k *quickKey) api(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/quick", func(w http.ResponseWriter, _ *http.Request) { answer(w, k.look()) })
	mux.HandleFunc("POST /api/quick", func(w http.ResponseWriter, r *http.Request) {
		var to quickSetting
		body, _ := io.ReadAll(http.MaxBytesReader(w, r.Body, 256))
		var err error
		if !isMac || json.Unmarshal(body, &to) != nil {
			err = errors.New("быстрое окно есть только на Mac")
		} else {
			err = k.change(to)
		}
		v := k.look()
		if err != nil {
			v.Error = sentence(err.Error())
		}
		answer(w, v)
	})
}

func accelerator(letter string) string { return "Ctrl+OptionOrAlt+" + letter }

func (a *desk) quickWindow() {
	if !isMac {
		return
	}
	// Панель не делает tim активной программой: после закрытия человек остается там, где был, с тем же выделением.
	a.quick = a.app.Window.NewWithOptions(application.WebviewWindowOptions{
		Name: "quick", Title: "tim: быстрые инструменты", URL: "/quick.html", Width: 760, Height: 520, MinWidth: 620, MinHeight: 400,
		Hidden: true, DefaultContextMenuDisabled: true, BackgroundColour: application.NewRGB(32, 34, 39), EnableFileDrop: true,
		Mac: application.MacWindow{TitleBar: application.MacTitleBarHidden, WindowClass: application.MacWindowClassPanel,
			PanelPreferences: application.MacPanelPreferences{NonActivating: true, FloatingPanel: true}},
	})
	a.quick.RegisterHook(events.Common.WindowClosing, func(e *application.WindowEvent) {
		e.Cancel()
		a.quick.ExecJS("window.tim?.close()") // ввод мог остаться: решает страница
	})
	a.quick.OnWindowEvent(events.Common.WindowFilesDropped, func(e *application.WindowEvent) {
		go a.quickDropped(e.Context().DroppedFiles())
	})
	a.app.Event.OnApplicationEvent(events.Mac.ApplicationDidBecomeActive, func(*application.ApplicationEvent) { a.active.Store(true) })
	a.app.Event.OnApplicationEvent(events.Mac.ApplicationDidResignActive, func(*application.ApplicationEvent) { a.active.Store(false) })
}

// showQuick открывает быстрое окно, а открытое и активное просит закрыться.
func (a *desk) showQuick() {
	if a.quick == nil {
		return
	}
	a.menu.Hide()
	if a.quick.IsVisible() && a.quick.IsFocused() {
		a.quick.ExecJS("window.tim?.close()")
		return
	}
	if !hidden {
		a.quick.Show()
		a.quick.Focus()
	}
	a.quick.ExecJS("window.tim?.ready()")
}

// hideQuick: страница уже стерла свое.
func (a *desk) hideQuick() {
	if a.quick == nil {
		return
	}
	a.tools.haltIf(func(id string) bool { return strings.HasPrefix(id, quickMark) })
	a.quick.Hide()
	// Из меню у значка tim все же стала активной; без своих окон уступаем место прежней программе.
	if a.active.Load() && !a.win.IsVisible() && !hidden {
		a.app.Hide()
	}
}

func (a *desk) quickDropped(paths []string) {
	if len(paths) == 0 {
		return
	}
	text, _ := json.Marshal("Несколько картинок и папки сжимаются в основном окне tim")
	if name := a.album.single(paths); name != "" {
		text, _ = json.Marshal(name)
		a.quick.ExecJS("window.tim?.dropped(" + string(text) + ")")
		return
	}
	a.quick.ExecJS("window.tim?.toast(" + string(text) + ")")
}
