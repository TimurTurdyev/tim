//go:build mcp

package main

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"strings"
	"time"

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

// newAlbum: выбор - строки файла в домашней папке проверки, открытая папка записывается туда же.
func (a *desk) newAlbum() *album {
	lines := func(name string) []string {
		text, _ := os.ReadFile(paths.Home() + "/" + name)
		return strings.Fields(string(text))
	}
	return &album{
		pick:   func(bool) ([]string, error) { return lines("pick"), nil },
		place:  func() (string, error) { return strings.Join(lines("place"), ""), nil },
		reveal: func(path string) error { return os.WriteFile(paths.Home()+"/revealed", []byte(path), 0o600) },
		ended:  a.albumEnded,
	}
}

// Ответ команды лежит в answers/<команда>.json: сам Result и, если надо, fail - ошибка запуска. Пока рядом файл
// .hold, команда идет.
func init() {
	ready = func(ctx context.Context, args []string) (cmd.Result, bool, error) {
		var res struct {
			cmd.Result
			Fail string `json:"fail"`
		}
		path := paths.Home() + "/answers/" + strings.Join(args, " ")
		if _, err := os.Stat(path + ".json"); err != nil {
			return res.Result, false, nil
		}
		for {
			if _, err := os.Stat(path + ".hold"); err != nil {
				break
			}
			select {
			case <-ctx.Done():
				return res.Result, true, ctx.Err()
			case <-time.After(50 * time.Millisecond):
			}
		}
		data, err := os.ReadFile(path + ".json")
		if err == nil {
			err = json.Unmarshal(data, &res)
		}
		if err == nil && res.Fail != "" {
			err = errors.New(res.Fail)
		}
		return res.Result, true, err
	}
}
