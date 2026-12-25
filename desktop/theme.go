package main

import (
	"github.com/TimurTurdyev/tim/internal/cache"
	"github.com/TimurTurdyev/tim/internal/paths"
)

// Тема окна; пусто - как в системе.
const (
	themeLight = "light"
	themeDark  = "dark"
)

func themePath() string { return cache.Path(paths.State("window"), "theme") }

func knownTheme(name string) string {
	if name == themeLight || name == themeDark {
		return name
	}
	return ""
}

func loadTheme() string {
	e, _ := cache.Load[string](themePath())
	return knownTheme(e.Value)
}

// setTheme перекрашивает все окна сразу, и открытые тоже.
func (a *desk) setTheme(to string) {
	to = knownTheme(to)
	paintApp(to)
	a.change(func(v *view) { v.Theme = to })
	if err := cache.Store(themePath(), to, 0o600); err != nil {
		a.say("Тема сменилась только до выхода, не записалась: " + err.Error())
	}
}
