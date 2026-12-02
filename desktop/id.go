//go:build !mcp

package main

const appID = "dev.tim.desktop"

const hidden = false

const policyExtra = ""

func (a *desk) newTools() *desktopTools { return &desktopTools{copy: a.setClipboard, ask: a.askPlace} }
