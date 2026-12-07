//go:build !mcp

package main

const appID = "dev.tim.desktop"

const hidden = false

const policyExtra = ""

func (a *desk) newAlbum() *album {
	return &album{pick: a.askPictures, place: a.askFolder, ended: a.albumEnded,
		reveal: func(path string) error { return a.app.Env.OpenFileManager(path, false) }}
}

func (a *desk) newTools() *desktopTools { return &desktopTools{copy: a.setClipboard, ask: a.askPlace} }
