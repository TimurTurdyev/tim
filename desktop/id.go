//go:build !mcp

package main

import (
	"errors"

	"github.com/wailsapp/wails/v3/pkg/application"

	"github.com/TimurTurdyev/tim/cmd"
	"github.com/TimurTurdyev/tim/internal/cache"
	"github.com/TimurTurdyev/tim/internal/release"
	"github.com/TimurTurdyev/tim/internal/update"
)

const appID = "dev.tim.desktop"

const hidden = false

const policyExtra = ""

func (a *desk) newAlbum() *album {
	return &album{pick: a.askPictures, place: a.askFolder, ended: a.albumEnded,
		reveal: func(path string) error { return a.app.Env.OpenFileManager(path, false) }}
}

func (a *desk) newQuickKey() *quickKey {
	return &quickKey{set: loadQuick(), busy: func(letter string) error {
		return application.InvokeSyncWithError(func() error { return keyBusy(letter) })
	},
		bind: func(letter string) error { return a.app.GlobalShortcut.Register(accelerator(letter), a.showQuick) },
		free: func(letter string) error { return a.app.GlobalShortcut.Unregister(accelerator(letter)) },
		save: func(s quickSetting) error { return cache.Store(quickPath(), s, 0o600) }}
}

func (a *desk) newUpdates() *updates {
	bundle := ownBundle()
	return &updates{version: cmd.Version(), bundle: bundle, latest: release.Latest, install: installFor(bundle), reopen: reopen,
		copies: update.Copies, tidy: update.Tidy.Do}
}

// browse открывает сохраненную страницу в браузере.
func (a *desk) browse(path string) error { return a.app.Browser.OpenFile(path) }

func (a *desk) newTools() *desktopTools {
	return &desktopTools{copy: func(text string) error {
		if !a.app.Clipboard.SetText(text) {
			return errors.New("буфер не принял текст")
		}
		return nil
	},
		paste: func() (string, bool) { return a.app.Clipboard.Text() }, ask: a.askPlace}
}
