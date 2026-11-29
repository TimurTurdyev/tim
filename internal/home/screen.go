package home

import (
	"cmp"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/TimurTurdyev/tim/internal/app"
	"github.com/TimurTurdyev/tim/internal/bypass"
	"github.com/TimurTurdyev/tim/internal/disk"
	"github.com/TimurTurdyev/tim/internal/diskuse"
	"github.com/TimurTurdyev/tim/internal/fuzzy"
	"github.com/TimurTurdyev/tim/internal/health"
	"github.com/TimurTurdyev/tim/internal/machine"
	"github.com/TimurTurdyev/tim/internal/motd"
	"github.com/TimurTurdyev/tim/internal/paths"
	"github.com/TimurTurdyev/tim/internal/servers"
	"github.com/TimurTurdyev/tim/internal/sites"
	"github.com/TimurTurdyev/tim/internal/srvinfo"
	"github.com/TimurTurdyev/tim/internal/sshx"
	"github.com/TimurTurdyev/tim/internal/tui"
	"github.com/TimurTurdyev/tim/internal/ui"
	"github.com/TimurTurdyev/tim/internal/visits"
)

// recentRows: сколько недавнего держать в списке; сколько показать, решает экран по своей высоте.
const recentRows = 15

// layoutKeys: буквы разделов в русской раскладке.
var layoutKeys = map[string]string{"в": "d", "ь": "m", "т": "n", "ы": "s", "ц": "w", "г": "u"}

// exitCmds: команды, которым нужен терминал целиком - выполняются после закрытия экрана.
var exitCmds = map[string]bool{"ssh": true, "tunnel": true, "direct": true, "watch": true, "hook": true,
	"route": true, "cert": true, "link": true, "host": true, "init": true, "self-update": true}

// changingWords: слова, после которых команда меняет систему.
var changingWords = map[string]bool{"kill": true, "rm": true, "stop": true, "fix": true, "add": true,
	"--clean": true, "clean": true, "-y": true, "--yes": true, "up": true, "down": true, "on": true, "off": true,
	"install": true, "uninstall": true, "new": true, "resolver": true, "all": true, "system": true, "expose": true,
	"--ban": true, "--accept": true}

// changingCmds: команды, которые меняют систему с любым первым словом, кроме перечисленных только читающих.
var changingCmds = map[string][]string{"direct": {"", "list", "check", "watch"}, "link": nil, "unlink": nil,
	"init": nil, "self-update": {"--check"}}

func (h *Home) screen() tui.Screen {
	index := sync.OnceValue(h.newIndex)
	return tui.NewHome(tui.HomeOpts{Load: h.load, Machine: h.machine, Reread: h.reread,
		Search: func(q string) []tui.Hit { return h.search(index(), q) }})
}

// runLine: набранная в ":" команда. Экраны открываются экранами, остальное - результатом или после выхода.
func (h *Home) runLine(line string) tui.Action {
	args := strings.Fields(strings.TrimPrefix(strings.TrimSpace(line), "tim "))
	if len(args) == 0 || args[0] == "ui" {
		return tui.Action{}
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
	case args[0] == "hw":
		return machine.HWScreen(env)
	case args[0] == "vpn" && one:
		return bypass.Screen(env)
	case args[0] == "check" && one:
		return sites.SitesScreen(env)
	case args[0] == "ports" && one:
		return machine.RunningScreen(env)
	case args[0] == "domain" && len(args) == 2:
		if d, err := sites.DomainOf(env, args[1]); err == nil {
			return sites.DomainScreen(env, d)
		}
	case args[0] == "server" && len(args) == 2:
		return servers.Screen(env, servers.Target(env.Cfg, args[1]))
	case args[0] == "servers" && one:
		return servers.ServersScreen(env, servers.Targets(env, nil))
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
			return servers.ServersScreen(h.env, servers.Targets(h.env, nil))
		})},
		{Key: "w", Title: "Сайты", Hint: "ответ, сертификат, почта, домен", Open: push(func() tui.Screen { return sites.SitesScreen(h.env) })},
		{Key: "n", Title: "Сеть", Hint: "обход VPN, страж, туннели", Open: push(func() tui.Screen { return bypass.Screen(h.env) })},
		{Key: "m", Title: "Машина", Hint: "железо, процессы, запущенные, защита", Open: push(func() tui.Screen { return machine.HWScreen(h.env) })},
		{Key: "d", Title: "Диск", Hint: "обзор, папки, хвосты", Open: push(func() tui.Screen { return diskScreen(h.env, nil) })},
		{Key: "u", Title: "Утилиты", Hint: "jwt, uuid, base64, cron", Rows: h.utilRows(), Open: push(h.utilsScreen)},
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
		hit := tui.Hit{Title: line, Hint: age(e.Last), Open: func() tui.Action { return h.runLine(line) }}
		// Меняющая команда не выполняется с одного enter: она встаёт в ":" для правки.
		if changing(line) {
			hit.Edit = true
			hit.Open = func() tui.Action { return tui.Action{Command: line} }
		}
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

// searchIndex: то, по чему ищет главный экран; собирается раз на экран, а не на каждую букву.
type searchIndex struct {
	cmds     []tui.CommandEntry
	cmdNames []string
	lines    []string // команда, её описание и слова
	aliases  []string
	domains  []string
	sections []tui.Section
	secLines []string     // название раздела и подсказка
	disk     diskuse.Tree // последний замер Диска из кэша: папки находятся без нового замера
}

func (h *Home) newIndex() *searchIndex {
	ix := &searchIndex{cmds: h.commands(""), aliases: sshx.Aliases(), domains: h.env.Cfg.SiteList()}
	for _, c := range ix.cmds {
		ix.cmdNames = append(ix.cmdNames, c.Line)
		ix.lines = append(ix.lines, searchLine(c.Line, c.Desc))
	}
	ix.sections = h.sections()
	for _, s := range ix.sections {
		ix.secLines = append(ix.secLines, s.Title+" "+s.Hint)
	}
	ix.disk, _ = diskuse.Cached()
	return ix
}

// hitGroup: находки одного вида; группа с более точным совпадением идёт выше. Очки fuzzy между
// группами не сравнить: у команд ищется по строке с описанием.
type hitGroup struct {
	hits  []tui.Hit
	exact int // 3 - имя целиком, 2 - с начала, 1 - подстрокой, 0 - по буквам
}

func (g *hitGroup) add(hit tui.Hit, q string) {
	g.hits = append(g.hits, hit)
	g.exact = max(g.exact, exactness(q, hit.Title))
}

// sectionKey: запрос из одной буквы как клавиша раздела, с русской раскладкой.
func sectionKey(q string) string {
	q = strings.ToLower(strings.TrimSpace(q))
	if k, ok := layoutKeys[q]; ok {
		return k
	}
	return q
}

func exactness(q, title string) int {
	q, title = strings.ToLower(strings.TrimSpace(q)), strings.ToLower(title)
	switch {
	case title == q:
		return 3
	case strings.HasPrefix(title, q):
		return 2
	case strings.Contains(title, q):
		return 1
	}
	return 0
}

// search: команды, серверы, домены, разделы и папки Диска по запросу; внутри группы - самые похожие первыми.
func (h *Home) search(ix *searchIndex, q string) []tui.Hit {
	groups := make([]hitGroup, 5)
	for _, i := range rankCommands(q, ix.cmdNames, ix.lines, 4) {
		c := ix.cmds[i]
		hit := tui.Hit{Kind: "команды", Title: c.Line, Hint: c.Desc, Open: func() tui.Action { return h.runLine(c.Line) }}
		if c.Template {
			// Пример с выдуманными значениями: enter подставляет его в ":" для правки.
			hit.Note = ui.Dim("пример")
			hit.Open = func() tui.Action { return tui.Action{Command: c.Line} }
		}
		groups[0].add(hit, q)
	}
	for _, m := range fuzzy.FilterTop(q, ix.aliases, 3) {
		a := ix.aliases[m.Index]
		groups[1].add(tui.Hit{Kind: "серверы", Title: a, Hint: "ssh мимо VPN", Open: func() tui.Action {
			return tui.Action{Exit: func() { h.after([]string{"ssh", a}) }}
		}}, q)
	}
	for _, m := range fuzzy.FilterTop(q, ix.domains, 3) {
		d := ix.domains[m.Index]
		groups[2].add(tui.Hit{Kind: "сайты", Title: d, Hint: "домен: имена, адреса, сертификат, почта", Open: func() tui.Action {
			return h.runLine("domain " + d)
		}}, q)
	}
	secHit := func(sec tui.Section) tui.Hit {
		return tui.Hit{Kind: "разделы", Title: sec.Title, Hint: sec.Hint, Note: ui.Dim(sec.Key), Open: sec.Open}
	}
	byKey := ""
	for _, sec := range ix.sections {
		if sectionKey(q) == sec.Key {
			byKey = sec.Key
			groups[3].hits = append(groups[3].hits, secHit(sec))
			groups[3].exact = 4 // буква раздела: раздел первым, enter его открывает
		}
	}
	for _, m := range fuzzy.FilterTop(q, ix.secLines, 3) {
		if sec := ix.sections[m.Index]; sec.Key != byKey {
			groups[3].add(secHit(sec), q)
		}
	}
	groups[4].hits = h.diskHits(ix, q)
	slices.SortStableFunc(groups, func(a, b hitGroup) int { return cmp.Compare(b.exact, a.exact) })
	var out []tui.Hit
	for _, g := range groups {
		out = append(out, g.hits...)
	}
	return out
}

// diskHits: крупные папки из последнего замера Диска, чьё имя совпало с запросом от трёх букв, - enter
// открывает Диск с этим поиском, где их отмечают и убирают.
func (h *Home) diskHits(ix *searchIndex, q string) []tui.Hit {
	if len([]rune(strings.TrimSpace(q))) < 3 || ix.disk == nil {
		return nil
	}
	home := paths.Home()
	var hits []tui.Hit
	for _, s := range diskuse.Search(ix.disk, home, q, 3) {
		name := filepath.Base(s.Path)
		if m, ok := diskuse.ModelName(s.Path); ok {
			name = m
		}
		hits = append(hits, tui.Hit{Kind: "диск", Title: name, Note: ui.Dim(ui.Bytes(s.Size)), Hint: paths.Show(filepath.Dir(s.Path)),
			Open: func() tui.Action {
				scr, err := disk.FindScreen(h.env, nil, false, q)
				if err != nil {
					return tui.Action{}
				}
				return tui.Action{Push: scr}
			}})
	}
	return hits
}

// external: своя команда tim-<имя> - ей нужен терминал, внутри экрана её вывод некуда показать.
func (h *Home) external(args []string) bool {
	c, _, err := h.root.Find(args)
	return err == nil && c.Annotations[app.External] != ""
}
