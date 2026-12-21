package home

import (
	"cmp"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/TimurTurdyev/tim/internal/app"
	"github.com/TimurTurdyev/tim/internal/bypass"
	"github.com/TimurTurdyev/tim/internal/disk"
	"github.com/TimurTurdyev/tim/internal/health"
	"github.com/TimurTurdyev/tim/internal/machine"
	"github.com/TimurTurdyev/tim/internal/motd"
	"github.com/TimurTurdyev/tim/internal/servers"
	"github.com/TimurTurdyev/tim/internal/sites"
	"github.com/TimurTurdyev/tim/internal/srvinfo"
	"github.com/TimurTurdyev/tim/internal/tui"
	"github.com/TimurTurdyev/tim/internal/ui"
	"github.com/TimurTurdyev/tim/internal/visits"
)

// recentRows: сколько недавнего держать в списке; сколько показать, решает экран по своей высоте.
const recentRows = 15

// exitCmds: команды, которым нужен терминал целиком - выполняются после закрытия экрана.
var exitCmds = map[string]bool{"ssh": true, "tunnel": true, "direct": true, "watch": true, "hook": true,
	"route": true, "cert": true, "link": true, "host": true, "init": true, "self-update": true}

// changingWords: слова, после которых команда меняет систему.
var changingWords = map[string]bool{"kill": true, "rm": true, "stop": true, "fix": true, "add": true,
	"--clean": true, "clean": true, "-y": true, "--yes": true, "up": true, "down": true, "on": true, "off": true,
	"install": true, "uninstall": true, "new": true, "resolver": true, "all": true, "system": true, "expose": true,
	"--ban": true, "--accept": true, "--kill": true}

// changingCmds: команды, которые меняют систему с любым первым словом, кроме перечисленных только читающих.
var changingCmds = map[string][]string{"direct": {"", "list", "check", "watch"}, "link": nil, "unlink": nil,
	"init": nil, "self-update": {"--check"}}

func (h *Home) screen() tui.Screen {
	index := sync.OnceValue(h.newIndex)
	var projects atomic.Pointer[[]project]
	var hosts atomic.Pointer[[]string]
	return tui.NewHome(tui.HomeOpts{Load: h.load, Machine: h.machine, Reread: h.reread,
		Prepare: func() {
			list := findProjects(h.env.Cfg.Dev)
			projects.Store(&list)
			names := sites.Hosts(h.fresh().Cfg)
			hosts.Store(&names)
		},
		Search: func(q string) []tui.Hit {
			var list []project
			if p := projects.Load(); p != nil {
				list = *p
			}
			ix := *index()
			if p := hosts.Load(); p != nil {
				ix.domains = *p
			}
			return h.search(&ix, list, q)
		}})
}

// runLine: набранная в ":" команда. Экраны открываются экранами, остальное - результатом или после выхода.
func (h *Home) runLine(line string) tui.Action {
	args := strings.Fields(strings.TrimPrefix(strings.TrimSpace(line), "tim "))
	if len(args) == 0 || args[0] == "ui" {
		return tui.Action{}
	}
	if args[0] == "tool" {
		if e, ok := toolOf(args); ok {
			return h.openTool(e)
		}
		if args = splitArgs(strings.Join(args, " ")); len(args) > 1 {
			return h.fileTool(args[1:])
		}
	}
	if s := h.screenFor(args); s != nil {
		return tui.Action{Push: s}
	}
	// Уборка зависимостей спрашивает про каждую папку - ей нужен терминал целиком.
	if exitCmds[args[0]] || args[0] == "disk" && slices.Contains(args, "--clean") || h.external(args) {
		return tui.Action{Exit: func() { h.after(args) }}
	}
	return h.result(args)
}

// screenFor: у команды есть свой экран - он и открывается; nil - экрана нет.
func (h *Home) screenFor(args []string) tui.Screen {
	env, one := h.env, len(args) == 1
	switch {
	case args[0] == "tool" && one:
		return h.utilsScreen()
	case args[0] == "hw":
		return machine.HWScreen(env)
	case args[0] == "vpn" && one:
		return bypass.Screen(env)
	case (args[0] == "check" || args[0] == "web") && one:
		return sites.WebScreen(env)
	case args[0] == "web" && len(args) == 2 && !strings.HasPrefix(args[1], "-"):
		return sites.AskScreen(env, args[1])
	case args[0] == "ports" && one:
		return machine.RunningScreen(env)
	case args[0] == "domain" && len(args) == 2:
		if d, err := sites.DomainOf(env, args[1]); err == nil {
			return sites.DomainScreen(env, d)
		}
	case args[0] == "server" && len(args) == 2:
		return servers.Screen(env, servers.Target(env.Cfg, args[1]))
	case args[0] == "servers" && one:
		return servers.ServersScreen(env, nil)
	case args[0] == "top" && one:
		return machine.ProcsScreen(env, "")
	case (args[0] == "ps" || args[0] == "kill") && len(args) == 2:
		return machine.ProcsScreen(env, args[1])
	case args[0] == "disk":
		return diskScreen(env, args[1:])
	}
	return nil
}

func diskScreen(env *app.Env, flags []string) tui.Screen {
	var s tui.Screen
	var err error
	switch {
	case len(flags) == 0 || len(flags) == 1 && (flags[0] == "--all" || flags[0] == "-a"):
		s, err = disk.Screen(env, nil, false)
	case len(flags) == 1 && !strings.HasPrefix(flags[0], "-"):
		s, err = disk.Screen(env, flags, false)
	case len(flags) == 1 && (flags[0] == "-b" || flags[0] == "--browse"):
		s, err = disk.BrowseScreen(env)
	case len(flags) == 1 && flags[0] == "--leftovers":
		s = disk.LeftoversScreen(env.Cfg)
	}
	if err != nil {
		return nil
	}
	return s
}

// nextAfter: что логично сделать после команды - подсказки цифрами на экране результата.
func nextAfter(args []string) []tui.CommandEntry {
	if len(args) == 1 {
		switch args[0] {
		case "status":
			return []tui.CommandEntry{{Line: "hw"}, {Line: "ports"}, {Line: "top"}}
		case "ports":
			return []tui.CommandEntry{{Line: "ports --old"}, {Line: "ports --all"}}
		case "doctor":
			return []tui.CommandEntry{{Line: "config"}}
		}
		return nil
	}
	if len(args) < 2 {
		return nil
	}
	arg := args[1]
	if i := slices.Index(args, "--run"); args[0] == "server" && i > 0 && i+1 < len(args) {
		var out []tui.CommandEntry
		if r, ok := srvinfo.FindRecipe(args[i+1], nil); ok {
			for _, id := range r.Next {
				if n, ok := srvinfo.FindRecipe(id, nil); ok && n.Param == "" {
					out = append(out, tui.CommandEntry{Line: "server " + arg + " --run " + id, Name: n.Name})
				}
			}
		}
		return append(out, tui.CommandEntry{Line: "server " + arg})
	}
	switch args[0] {
	case "cert", "site", "mail", "dns", "http":
		return []tui.CommandEntry{{Line: "domain " + arg}, {Line: "mail " + arg}, {Line: "http " + arg}}
	case "port":
		return []tui.CommandEntry{{Line: "ports"}, {Line: "ports --old"}}
	}
	return nil
}

func (h *Home) load() tui.HomeData {
	return tui.HomeData{
		Header:   motd.HomeHeader(h.env.Build()),
		Recent:   h.recent(),
		Sections: h.sections(),
	}
}

// trouble: куда ведёт беда машины - подпись, буква раздела для бейджа и переход.
func (h *Home) trouble(w health.Warning, holder string) (string, string, func() tui.Action) {
	switch w.Kind {
	case health.DiskFull:
		return "Диск", "d", func() tui.Action { return tui.Action{Push: diskScreen(h.env, nil)} }
	case health.Memory:
		return "Процессы", "m", func() tui.Action { return tui.Action{Push: machine.MemoryScreen(h.env, w.Full(), holder)} }
	}
	return "Сеть", "n", func() tui.Action { return tui.Action{Push: bypass.Screen(h.env)} }
}

// lineDest: куда ведёт строка машины.
func (h *Home) lineDest(d motd.Dest) (string, func() tui.Action) {
	switch d {
	case motd.ToProcs:
		return "Процессы по памяти", func() tui.Action { return tui.Action{Push: machine.MemoryScreen(h.env, "", "")} }
	case motd.ToDisk:
		return "Диск", func() tui.Action { return tui.Action{Push: diskScreen(h.env, nil)} }
	case motd.ToNet:
		return "Сеть", func() tui.Action { return tui.Action{Push: bypass.Screen(h.env)} }
	case motd.ToRunning:
		return "Машина " + "\u203a" + " Запущенные", func() tui.Action { return tui.Action{Push: machine.RunningScreen(h.env)} }
	}
	return "", nil
}

// sections: разделы главного экрана; по ним же ищет строка поиска.
func (h *Home) sections() []tui.Section {
	push := func(screen func() tui.Screen) func() tui.Action {
		return func() tui.Action { return tui.Action{Push: screen()} }
	}
	return []tui.Section{
		{Key: "s", Title: "Серверы", Hint: "состояние, кто ломится, ssh", Open: push(func() tui.Screen {
			return servers.ServersScreen(h.env, nil)
		})},
		{Key: "w", Title: "Веб", Hint: "свои сайты, разовая проверка, отчет клиенту", Open: push(func() tui.Screen { return sites.WebScreen(h.env) })},
		{Key: "n", Title: "Сеть", Hint: "обход VPN, страж, туннели", Open: push(func() tui.Screen { return bypass.Screen(h.env) })},
		{Key: "m", Title: "Машина", Hint: "железо, процессы, запущенные, защита", Open: push(func() tui.Screen { return machine.HWScreen(h.env) })},
		{Key: "d", Title: "Диск", Hint: "обзор, папки, хвосты", Open: push(func() tui.Screen { return diskScreen(h.env, nil) })},
		{Key: "u", Title: "Утилиты", Hint: "jwt, uuid, cron; файлы: JSON, CSV, картинки", Rows: h.utilRows(), Open: push(h.utilsScreen)},
	}
}

// recent: команды, которые набирал, свежие первыми. Меняющая систему команда по enter встаёт в строку
// ":", а не выполняется.
func (h *Home) recent() []tui.Hit {
	type item struct {
		hit  tui.Hit
		last time.Time
	}
	var items []item
	for line, e := range visits.Commands() {
		hit := h.commandHit(line, false)
		hit.Hint = age(e.Last)
		items = append(items, item{hit, e.Last})
	}
	slices.SortStableFunc(items, func(a, b item) int {
		return cmp.Or(b.last.Compare(a.last), cmp.Compare(a.hit.Title, b.hit.Title))
	})
	var out []tui.Hit
	for _, it := range items[:min(recentRows, len(items))] {
		it.hit.Kind = tui.KindRecent
		out = append(out, it.hit)
	}
	return out
}

// commandHit: команда находкой. Меняющая и пример с выдуманными значениями не выполняются с одного enter:
// они встают в ":" для правки.
func (h *Home) commandHit(line string, sample bool) tui.Hit {
	if changing(line) || sample {
		return tui.Hit{Title: line, Edit: changing(line), Enter: "править в :", Open: func() tui.Action { return tui.Action{Command: line} }}
	}
	return tui.Hit{Title: line, Enter: "выполнить", Open: func() tui.Action { return h.runLine(line) }}
}

// age: давность одной единицей и без "назад" - "5 ч", "2 дн", "только что".
func age(t time.Time) string {
	if time.Since(t) < time.Minute {
		return "только что"
	}
	return ui.Short(time.Since(t))
}

// changing: команда меняет систему или забирает терминал - её не выполнять с одного enter.
func changing(line string) bool {
	f := strings.Fields(line)
	if len(f) == 0 {
		return false
	}
	if readOnly, ok := changingCmds[f[0]]; ok {
		sub := ""
		if len(f) > 1 {
			sub = f[1]
		}
		return !slices.Contains(readOnly, sub)
	}
	for _, w := range f[1:] {
		if changingWords[w] {
			return true
		}
	}
	return false
}

// external: своя команда tim-<имя> - ей нужен терминал, внутри экрана её вывод некуда показать.
func (h *Home) external(args []string) bool {
	c, _, err := h.root.Find(args)
	return err == nil && c.Annotations[app.External] != ""
}
