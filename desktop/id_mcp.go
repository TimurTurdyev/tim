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

func init() {
	ready = func(args []string) (cmd.Result, bool) {
		var res cmd.Result
		data, err := os.ReadFile(paths.Home() + "/answers/" + strings.Join(args, " ") + ".json")
		ok := err == nil && json.Unmarshal(data, &res) == nil
		return res, ok
	}
}
