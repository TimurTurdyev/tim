//go:build mcp

package main

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/TimurTurdyev/tim/cmd"
	"github.com/TimurTurdyev/tim/internal/cache"
	"github.com/TimurTurdyev/tim/internal/paths"
	"github.com/TimurTurdyev/tim/internal/release"
	"github.com/TimurTurdyev/tim/internal/servers"
	"github.com/TimurTurdyev/tim/internal/update"
	"github.com/TimurTurdyev/tim/internal/webnet"
	"github.com/TimurTurdyev/tim/internal/webnet/fakenet"
)

// Проверочная сборка: окно скрыто, рядом с настоящей программой не мешает.
const appID = "dev.tim.desktop.check"

const hidden = true

// policyExtra: проверочная сборка отдает ответы сценарию на свой порт.
const policyExtra = " http://127.0.0.1:*"

// newTools: системный буфер и окно выбора подменены файлами домашней папки проверки.
func (a *desk) newTools() *desktopTools {
	return &desktopTools{
		copy: func(text string) error {
			if _, err := os.Stat(paths.Home() + "/clipboard-broken"); err == nil {
				return errors.New("буфер не принял текст")
			}
			return os.WriteFile(paths.Home()+"/clipboard", []byte(text), 0o600)
		},
		paste: func() (string, bool) {
			text, err := os.ReadFile(paths.Home() + "/clipboard")
			return string(text), err == nil
		},
		ask: func(name string) (string, error) {
			dir, err := os.ReadFile(paths.Home() + "/save-to")
			if err != nil {
				return "", nil
			}
			for range 100 { // окно выбора "открыто", пока лежит этот файл
				if _, err := os.Stat(paths.Home() + "/save-hold"); err != nil {
					break
				}
				time.Sleep(100 * time.Millisecond)
			}
			return strings.TrimSpace(string(dir)) + "/" + name, nil
		},
	}
}

// browse: браузер не открывается, путь остается в файле.
func (a *desk) browse(path string) error {
	return os.WriteFile(paths.Home()+"/browsed", []byte(path), 0o600)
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

// newQuickKey: настоящих клавиш проверка не занимает. Занятые буквы - в файле keys-busy, ход - в keys-log.
func (a *desk) newQuickKey() *quickKey {
	note := func(what, letter string) error {
		f, err := os.OpenFile(paths.Home()+"/keys-log", os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
		if err != nil {
			return err
		}
		_, err = f.WriteString(what + letter + "\n")
		return errors.Join(err, f.Close())
	}
	return &quickKey{set: loadQuick(), save: func(s quickSetting) error { return cache.Store(quickPath(), s, 0o600) },
		busy: func(letter string) error {
			if text, _ := os.ReadFile(paths.Home() + "/keys-busy"); strings.Contains(string(text), letter) {
				return errors.New("это сочетание уже заняла другая программа")
			}
			return nil
		},
		bind: func(letter string) error { return note("+", letter) }, free: func(letter string) error { return note("-", letter) }}
}

// newUpdates: релиз - файл release.json, без него его нет. Загрузка стоит, пока лежит release-hold, и не удается
// с текстом из release-fail; перезапуск только отмечается. Копии окна - файл copies.json, уборка оставляет в нем одну и
// уносит папки ненужных, не удается с текстом из tidy-fail.
func (a *desk) newUpdates() *updates {
	path := func(name string) string { return paths.Home() + "/" + name }
	return &updates{version: "v1.0.0", bundle: path("Applications/tim.app"),
		latest: func(context.Context) (rel release.Release, err error) {
			data, err := os.ReadFile(path("release.json"))
			if err != nil {
				return rel, errors.New("сервер ответил 404 Not Found")
			}
			return rel, json.Unmarshal(data, &rel)
		},
		install: func(_ context.Context, rel release.Release, progress func(done, total int64)) (string, error) {
			progress(45, 100)
			for {
				if _, err := os.Stat(path("release-hold")); err != nil {
					break
				}
				time.Sleep(30 * time.Millisecond)
			}
			if text, err := os.ReadFile(path("release-fail")); err == nil {
				return "", errors.New(string(text))
			}
			return "", os.WriteFile(path("installed"), []byte(rel.Tag), 0o600)
		},
		reopen: func(bundle string) error { return os.WriteFile(path("reopened"), []byte(bundle), 0o600) },
		copies: func() (list []update.Copy) {
			data, _ := os.ReadFile(path("copies.json"))
			_ = json.Unmarshal(data, &list)
			return list
		},
		tidy: func(t update.Tidy) error {
			if text, err := os.ReadFile(path("tidy-fail")); err == nil {
				return errors.New(string(text))
			}
			for _, c := range t.Drop {
				_ = os.RemoveAll(c.Path)
			}
			_ = os.Rename(t.Keep.Path, t.To)
			t.Keep.Path = t.To
			data, _ := json.Marshal([]update.Copy{t.Keep})
			return os.WriteFile(path("copies.json"), data, 0o600)
		}}
}

// Ответ команды лежит в answers/<команда>.json: сам Result и, если надо, fail - ошибка запуска. Пока рядом файл
// .hold, команда идет.
func init() {
	fake()
	visitAddress = func(string) string { // настоящей сети нет: сайт отвечает с этого же компьютера
		b, _ := os.ReadFile(paths.Home() + "/visit-url")
		return strings.TrimSpace(string(b))
	}
	servers.PulsePace = func(every time.Duration) time.Duration { // проверка не ждет настоящих 30 секунд
		b, _ := os.ReadFile(paths.Home() + "/every-ms")
		if ms, err := strconv.Atoi(strings.TrimSpace(string(b))); err == nil {
			return time.Duration(ms) * time.Millisecond
		}
		return every
	}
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

// fake: вместо сети - сайты из файла net.json домашней папки. Шаг ждет, пока лежит net-hold-<сайт>-<шаг>, а каждый
// заход дописывается в net-log: настоящей сети у проверки нет ни для одного имени.
func fake() {
	path := func(name string) string { return paths.Home() + "/" + name }
	list := func() map[string]fakenet.Site {
		out := map[string]fakenet.Site{}
		data, _ := os.ReadFile(path("net.json"))
		_ = json.Unmarshal(data, &out)
		return out
	}
	n, err := fakenet.New(list, func(ctx context.Context, host, stage string) error {
		if f, err := os.OpenFile(path("net-log"), os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600); err == nil {
			_, _ = f.WriteString(stage + " " + host + "\n")
			_ = f.Close()
		}
		for {
			if _, err := os.Stat(path("net-hold-" + host + "-" + stage)); err != nil {
				return ctx.Err()
			}
			select {
			case <-ctx.Done():
				return ctx.Err()
			case <-time.After(30 * time.Millisecond):
			}
		}
	})
	if err != nil {
		panic(err)
	}
	webnet.Use(n)
}
