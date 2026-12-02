//go:build mcp

package main

import (
	"encoding/json"
	"os"
	"strings"

	"github.com/TimurTurdyev/tim/cmd"
	"github.com/TimurTurdyev/tim/internal/paths"
)

// Проверочная сборка: окно скрыто, рядом с настоящей программой не мешает.
const appID = "dev.tim.desktop.check"

const hidden = true

// policyExtra: проверочная сборка отдает ответы сценарию на свой порт.
const policyExtra = " http://127.0.0.1:*"

// newTools: системный буфер и окно выбора подменены файлами домашней папки проверки.
func (a *desk) newTools() *desktopTools {
	return &desktopTools{
		copy: func(text string) { _ = os.WriteFile(paths.Home()+"/clipboard", []byte(text), 0o600) },
		ask: func(name string) (string, error) {
			dir, err := os.ReadFile(paths.Home() + "/save-to")
			if err != nil {
				return "", nil
			}
			return strings.TrimSpace(string(dir)) + "/" + name, nil
		},
	}
}

func init() {
	ready = func(args []string) (cmd.Result, bool) {
		var res cmd.Result
		data, err := os.ReadFile(paths.Home() + "/answers/" + strings.Join(args, " ") + ".json")
		ok := err == nil && json.Unmarshal(data, &res) == nil
		return res, ok
	}
}
