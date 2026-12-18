package home

import (
	"cmp"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"golang.org/x/text/unicode/norm"

	"github.com/TimurTurdyev/tim/internal/disk"
	"github.com/TimurTurdyev/tim/internal/diskuse"
	"github.com/TimurTurdyev/tim/internal/fuzzy"
	"github.com/TimurTurdyev/tim/internal/paths"
	"github.com/TimurTurdyev/tim/internal/servers"
	"github.com/TimurTurdyev/tim/internal/sites"
	"github.com/TimurTurdyev/tim/internal/sshx"
	"github.com/TimurTurdyev/tim/internal/tui"
	"github.com/TimurTurdyev/tim/internal/ui"
)

// Поиск главного: команды, серверы, сайты, проекты, разделы и папки Диска одним списком.

// Насколько название похоже на запрос. С far находка - случайное совпадение букв: она видна, только если
// ничего ближе нет.
const (
	far    = iota // по буквам, как недописанное или опечатка
	inside        // слова запроса есть в названии, пути или описании
	starts
	whole
	byKey // буква раздела
)

// layoutKeys: буквы разделов в русской раскладке.
var layoutKeys = map[string]string{"в": "d", "ь": "m", "т": "n", "ы": "s", "ц": "w", "г": "u"}

// searchIndex: то, по чему ищет главный экран; собирается раз на экран, а не на каждую букву.
type searchIndex struct {
	cmds     []tui.CommandEntry
	cmdNames []string
	lines    []string // команда, ее описание и слова
	aliases  []string
	domains  []string
	sections []tui.Section
	secLines []string     // название раздела и подсказка
	disk     diskuse.Tree // последний замер Диска из кэша: папки находятся без нового замера
}

func (h *Home) newIndex() *searchIndex {
	ix := &searchIndex{cmds: withRecent(h.recentEntries(), h.entries()), aliases: sshx.Aliases(), domains: sites.Hosts(h.env.Cfg)}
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

// withRecent: каталог, а перед ним недавнее, которого в нем нет. Недавнее из каталога остается одной строкой -
// с описанием и пометкой примера.
func withRecent(recent, catalog []tui.CommandEntry) []tui.CommandEntry {
	var out []tui.CommandEntry
	for _, r := range recent {
		if !slices.ContainsFunc(catalog, func(c tui.CommandEntry) bool { return c.Line == r.Line }) {
			r.Desc = "недавняя"
			out = append(out, r)
		}
	}
	return append(out, catalog...)
}

// sectionKey: запрос из одной буквы как клавиша раздела, с русской раскладкой.
func sectionKey(q string) string {
	q = strings.ToLower(strings.TrimSpace(q))
	if k, ok := layoutKeys[q]; ok {
		return k
	}
	return q
}

// fold: одно написание для сравнения. Имя папки с "й" на диске бывает из двух знаков.
func fold(s string) string {
	return strings.ReplaceAll(strings.ToLower(norm.NFC.String(strings.Join(strings.Fields(s), " "))), "\u0451", "е")
}

// closeness: насколько title похож на запрос; more - где еще искать его слова.
func closeness(q, title, more string) int {
	q, title, more = fold(q), fold(title), fold(more)
	switch {
	case title == q:
		return whole
	case strings.HasPrefix(title, q):
		return starts
	}
	for _, w := range strings.Fields(q) {
		if !strings.Contains(title, w) && !strings.Contains(more, w) {
			return far
		}
	}
	return inside
}

type ranked struct{ index, near int }

// rankNames: n самых похожих имен; more - путь имени, nil - кроме имени искать негде.
func rankNames(q string, names, more []string, n int) []ranked {
	var out []ranked
	for i, name := range names {
		about := ""
		if more != nil {
			about = more[i]
		}
		if near := closeness(q, name, about); near != far {
			out = append(out, ranked{i, near})
		}
	}
	slices.SortStableFunc(out, func(a, b ranked) int { return cmp.Compare(b.near, a.near) })
	if len(out) == 0 {
		for _, m := range fuzzy.Filter(q, names) {
			if m.Score >= fuzzy.MinScore(q) {
				out = append(out, ranked{m.Index, far})
			}
		}
	}
	return out[:min(n, len(out))]
}

// rankLines: то же для команд. Их находят и по словам описания - это тоже близко.
func rankLines(q string, names, lines []string, n int) []ranked {
	words := rankByWords(q, names, lines, n)
	var out []ranked
	for _, i := range rankCommands(q, names, lines, n) {
		near := closeness(q, names[i], "")
		if near == far && slices.Contains(words, i) {
			near = inside
		}
		if near == far && len(fuzzy.Filter(q, names[i:i+1])) == 0 {
			continue
		}
		out = append(out, ranked{i, near})
	}
	slices.SortStableFunc(out, func(a, b ranked) int { return cmp.Compare(max(b.near, inside), max(a.near, inside)) })
	return out
}

// hitGroup: находки одного вида; группа с более точным совпадением идет выше.
type hitGroup struct {
	hits []tui.Hit
	near []int
}

func (g *hitGroup) add(near int, hits ...tui.Hit) {
	for _, hit := range hits {
		g.hits, g.near = append(g.hits, hit), append(g.near, near)
	}
}

func (g *hitGroup) best() int {
	if len(g.near) == 0 {
		return far
	}
	return slices.Max(g.near)
}

// merge: сначала точные находки всех групп, за ними остальные - группы от близких к далеким. При близких
// находках случайные не показываются.
func merge(groups []hitGroup) []tui.Hit {
	exact, rest := make([]hitGroup, len(groups)), make([]hitGroup, len(groups))
	for n, g := range groups {
		for i, hit := range g.hits {
			if g.near[i] >= whole {
				exact[n].add(g.near[i], hit)
			} else {
				rest[n].add(g.near[i], hit)
			}
		}
	}
	near := far
	for _, g := range groups {
		near = max(near, g.best())
	}
	var out []tui.Hit
	for _, part := range [][]hitGroup{exact, rest} {
		slices.SortStableFunc(part, func(a, b hitGroup) int { return cmp.Compare(b.best(), a.best()) })
		for _, g := range part {
			for i, hit := range g.hits {
				if g.near[i] != far || near == far {
					out = append(out, hit)
				}
			}
		}
	}
	return out
}

func (h *Home) search(ix *searchIndex, projects []project, q string) []tui.Hit {
	srv, web, prj := h.serverHits(ix, q), h.siteHits(ix, q), h.projectHits(projects, q)
	named := max(srv.best(), web.best(), prj.best()) == whole
	var cmds hitGroup
	for _, m := range rankLines(q, ix.cmdNames, ix.lines, 4) {
		c := ix.cmds[m.index]
		// Запрос - имя объекта целиком: команды, где совпали только слова описания, ни при чем.
		if named && closeness(q, c.Line, "") == far {
			continue
		}
		hit := h.commandHit(c.Line, c.Template)
		hit.Kind, hit.Hint = "команды", c.Desc
		if c.Template {
			hit.Edit, hit.Note = false, ui.Dim("пример")
		}
		cmds.add(m.near, hit)
	}
	return merge([]hitGroup{cmds, srv, web, prj, h.sectionHits(ix, q), h.diskHits(ix, q)})
}

// serverHits: enter открывает карточку, как из списка; вход по ssh - отдельной строкой под самым похожим
// сервером или по запросу "ssh имя".
func (h *Home) serverHits(ix *searchIndex, q string) (g hitGroup) {
	enter := func(a string) tui.Hit {
		return tui.Hit{Kind: "серверы", Title: "ssh " + a, Hint: "зайти на сервер, tim закроется", Enter: "зайти по ssh",
			Open: func() tui.Action { return tui.Action{Exit: func() { h.after([]string{"ssh", a}) }} }}
	}
	if name, ok := strings.CutPrefix(fold(q), "ssh "); ok {
		for _, m := range rankNames(name, ix.aliases, nil, 3) {
			g.add(m.near, enter(ix.aliases[m.index]))
		}
		return g
	}
	for i, m := range rankNames(q, ix.aliases, nil, 3) {
		a := ix.aliases[m.index]
		if servers.GitHost(a) {
			g.add(m.near, enter(a))
			continue
		}
		g.add(m.near, tui.Hit{Kind: "серверы", Title: a, Hint: "карточка: состояние, кто ломится, пользователи", Enter: "открыть и обновить по ssh",
			Open: func() tui.Action { return tui.Action{Push: servers.Screen(h.env, a)} }})
		if i == 0 && m.near >= starts {
			g.add(m.near, enter(a))
		}
	}
	return g
}

func (h *Home) siteHits(ix *searchIndex, q string) (g hitGroup) {
	for _, m := range rankNames(q, ix.domains, nil, 3) {
		d := ix.domains[m.index]
		g.add(m.near, tui.Hit{Kind: "сайты", Title: d, Hint: "карточка: имена, адреса, сертификат, почта", Enter: "открыть и проверить домен",
			Open: func() tui.Action { return tui.Action{Push: sites.SiteScreen(h.fresh(), d)} }})
	}
	return g
}

// projectHits: одноименные проекты различает путь к коду.
func (h *Home) projectHits(projects []project, q string) (g hitGroup) {
	enter := "перейти в папку, tim закроется"
	if os.Getenv("TIM_CD_FILE") == "" {
		enter = "закрыть tim и показать команду cd"
	}
	names, rels := make([]string, len(projects)), make([]string, len(projects))
	for i, p := range projects {
		names[i], rels[i] = p.Name, p.rel
	}
	for _, m := range rankNames(q, names, rels, 5) {
		p := projects[m.index]
		g.add(m.near, tui.Hit{Kind: "проекты", Key: p.Dir, Title: p.Name, Hint: paths.Show(p.Dir), Enter: enter,
			Open: func() tui.Action { return tui.Action{Dir: p.Dir} }})
	}
	return g
}

func (h *Home) sectionHits(ix *searchIndex, q string) (g hitGroup) {
	add := func(near int, sec tui.Section) {
		g.add(near, tui.Hit{Kind: "разделы", Title: sec.Title, Hint: sec.Hint, Note: ui.Dim(sec.Key), Enter: "открыть раздел", Open: sec.Open})
	}
	key := ""
	for _, sec := range ix.sections {
		if sectionKey(q) == sec.Key {
			key = sec.Key
			add(byKey, sec)
		}
	}
	var titles []string
	for _, sec := range ix.sections {
		titles = append(titles, sec.Title)
	}
	for _, m := range rankNames(q, titles, ix.secLines, 3) {
		if sec := ix.sections[m.index]; sec.Key != key {
			add(m.near, sec)
		}
	}
	return g
}

// diskHits: крупные папки из последнего замера Диска, чье имя совпало с запросом от трех букв, - enter
// открывает Диск с этим поиском, где их отмечают и убирают.
func (h *Home) diskHits(ix *searchIndex, q string) (g hitGroup) {
	if len([]rune(strings.TrimSpace(q))) < 3 || ix.disk == nil {
		return g
	}
	home := paths.Home()
	for _, s := range diskuse.Search(ix.disk, home, q, 3) {
		name := filepath.Base(s.Path)
		if m, ok := diskuse.ModelName(s.Path); ok {
			name = m
		}
		g.add(inside, tui.Hit{Kind: "диск", Title: name, Note: ui.Dim(ui.Bytes(s.Size)), Hint: paths.Show(filepath.Dir(s.Path)), Key: s.Path,
			Enter: "найти на Диске",
			Open: func() tui.Action {
				scr, err := disk.FindScreen(h.env, nil, false, q)
				if err != nil {
					return tui.Action{}
				}
				return tui.Action{Push: scr}
			}})
	}
	return g
}
