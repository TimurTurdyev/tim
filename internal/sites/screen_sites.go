package sites

import (
	"cmp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/TimurTurdyev/tim/internal/app"
	"github.com/TimurTurdyev/tim/internal/config"
	"github.com/TimurTurdyev/tim/internal/health"
	"github.com/TimurTurdyev/tim/internal/history"
	"github.com/TimurTurdyev/tim/internal/level"
	"github.com/TimurTurdyev/tim/internal/reach"
	"github.com/TimurTurdyev/tim/internal/runner"
	"github.com/TimurTurdyev/tim/internal/tui"
	"github.com/TimurTurdyev/tim/internal/ui"
)

const (
	// sitesEvery: как быстро экран замечает новый ответ, правку из окна или другого терминала.
	sitesEvery = 300 * time.Millisecond
	// holdGap: та же клавиша на том же сайте чаще - это удержание.
	holdGap = time.Second

	hostW, answerW, whenW = 25, 17, 11
	starGroup, restGroup  = "ИЗБРАННОЕ", "ОСТАЛЬНЫЕ"
	oddGroup              = "НЕ ПРОВЕРЯЮТСЯ, запись надо поправить"
)

// siteDesk: общее у экранов раздела - последний прочитанный список, кого выбрать и какую клавишу держат.
type siteDesk struct {
	env  *app.Env
	solo bool // карточка открыта сама по себе, с ней уходят и ее шаги

	mu    sync.Mutex
	cfg   *config.Config
	bad   error // список сейчас не читается, cfg прежний
	pick  string
	press string
	at    time.Time
}

// ownTab: сайты из списка sites и все, что о них известно на этой машине. Сам в сеть не ходит: проверяют c, r и s.
// Имя, которого нет в списке, по enter из поиска встает в строку разовой проверки.
func (d *siteDesk) ownTab() tui.Tab {
	return tui.NewBoard(tui.BoardOpts{
		Crumbs: []string{webTitle}, Tab: "Мои сайты", Loading: "читаю список и прошлые проверки", Search: true, Order: "проблемные сверху",
		Every: sitesEvery, Stamp: webStamp, Quiet: true, Closed: func() { live.leave(d) },
		Command: func(row *tui.BoardRow) string {
			if row != nil && !d.odd(row) {
				return "tim web " + row.ID
			}
			return "tim check"
		},
		Load: func(bool) tui.BoardData { return d.board() },
		Miss: func(q string) (string, tui.Action) {
			return "проверить " + q + " разово", tui.Action{Push: d.askScreen(q, "")}
		},
		Renew: &tui.BoardAction{Label: "проверить все", Do: func(*tui.BoardRow) tui.Action { return d.check("") }},
		Actions: []tui.BoardAction{
			{Key: "enter", Label: "карточка", When: d.site, Do: func(row *tui.BoardRow) tui.Action { return tui.Action{Push: d.cardScreen(row.ID, 0)} }},
			{Key: "enter", Label: "поправить", When: d.odd, Do: func(row *tui.BoardRow) tui.Action { return tui.Action{Push: d.editScreen(row.ID)} }},
			{Key: "c", Label: "проверить", When: d.site, Do: func(row *tui.BoardRow) tui.Action { return d.check(row.ID) }},
			{Key: "s", Label: "по шагам", When: func(row *tui.BoardRow) bool { return d.site(row) && !walking(row.ID) }, Do: func(row *tui.BoardRow) tui.Action { return d.steps(row.ID) }},
			{Key: "t", Label: "остановить", When: func(row *tui.BoardRow) bool { return d.site(row) && walking(row.ID) }, Do: func(row *tui.BoardRow) tui.Action { return d.halt(row.ID) }},
			{Key: "l", Label: "следить", When: d.site, Do: func(row *tui.BoardRow) tui.Action { return tui.Action{Push: d.followScreen(row.ID)} }},
			{Key: "h", Label: "история", When: d.site, Do: func(row *tui.BoardRow) tui.Action { return tui.Action{Push: d.historyScreen(row.ID)} }},
			{Key: "f", Label: "избранное", When: d.site, Do: func(row *tui.BoardRow) tui.Action { shelf.Star(row.ID); return tui.Action{} }},
			{Key: "o", Label: "домен целиком", When: d.site, Do: func(row *tui.BoardRow) tui.Action { return tui.Action{Push: DomainScreen(d.now(), row.ID)} }},
			{Key: "w", Label: "браузер", When: d.site, Do: func(row *tui.BoardRow) tui.Action { return browse(row.ID) }},
			{Key: "i", Label: "поправить", Do: func(row *tui.BoardRow) tui.Action { return tui.Action{Push: d.editScreen(row.ID)} }},
			{Key: "x", Label: "убрать", Do: func(row *tui.BoardRow) tui.Action { return tui.Action{Push: d.dropScreen(row.ID)} }},
			d.askAction(),
			{Key: "n", Label: "добавить", Free: true, Do: func(*tui.BoardRow) tui.Action { return tui.Action{Push: d.addScreen()} }},
			{Key: "d", Label: "расписание", Free: true, Do: func(*tui.BoardRow) tui.Action { return tui.Action{Push: d.dailyScreen()} }},
		},
	}).(tui.Tab)
}

// siteStamp: сохраненное, идущие проверки и минута - давность на экране тоже стареет.
func siteStamp() string { return Stamp() + " " + live.mark() + time.Now().Format(" 15:04") }

func walking(host string) bool {
	r := live.of(host)
	return r != nil && r.kind == history.Steps && !r.saved
}

func browse(host string) tui.Action {
	return tui.Action{Work: &tui.Work{Doing: "открываю сайт", Do: func() (string, error) {
		return host + ": открыт в браузере", runner.OpenBrowser("https://" + host)
	}}}
}

// read: список заново. Не прочитался - на экране остается прежний, но сказано почему.
func (d *siteDesk) read() (*config.Config, error) {
	cfg, err := config.Load()
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.bad = err; err == nil {
		d.cfg = cfg
	}
	return d.cfg, err
}

// now: окружение с тем списком, что на экране. Общее не меняется: его в это время могут читать в фоне.
func (d *siteDesk) now() *app.Env {
	d.mu.Lock()
	defer d.mu.Unlock()
	env := *d.env
	env.Cfg = d.cfg
	return &env
}

// Запись, которую tim не проверяет, в имя сайта не превращается - по этому ее и видно.
func (d *siteDesk) odd(row *tui.BoardRow) bool { return !d.site(row) }

func (d *siteDesk) site(row *tui.BoardRow) bool {
	host, err := CleanSite(row.ID)
	return err == nil && host == row.ID
}

// held: клавишу держат. Каждое нажатие продлевает удержание.
func (d *siteDesk) held(press string) bool {
	d.mu.Lock()
	defer d.mu.Unlock()
	again := d.press == press && time.Since(d.at) < holdGap
	d.press, d.at = press, time.Now()
	return again
}

// check: проверить сайт, а с пустым host - все.
func (d *siteDesk) check(host string) tui.Action {
	if d.held("c " + host) {
		return tui.Action{}
	}
	return tui.Action{Work: &tui.Work{Doing: "проверяю " + cmp.Or(host, "сайты"), Loose: true, Do: func() (string, error) { return live.check(host) }}}
}

// steps: проверка по шагам. Останавливает ее другая клавиша: зажатая s не должна ни прерывать, ни запускать заново.
func (d *siteDesk) steps(host string) tui.Action {
	if d.held("s " + host) {
		return tui.Action{}
	}
	return tui.Action{Work: &tui.Work{Doing: "проверяю " + host + " по шагам", Loose: true, Do: live.walk(host, d)}}
}

func (d *siteDesk) halt(host string) tui.Action {
	if !live.stopSteps(host) {
		return tui.Action{}
	}
	return tui.Action{Work: &tui.Work{Doing: "останавливаю", Loose: true, Do: func() (string, error) {
		return host + ": остановлено, ничего не записано", nil
	}}}
}

func (d *siteDesk) board() tui.BoardData {
	cfg, bad := d.read()
	hosts, odd := readList(cfg)
	list := make([]siteState, 0, len(hosts))
	for _, h := range hosts {
		list = append(list, stateOf(h))
	}
	sortSites(list)
	stars := shelf.Stars(hosts)
	b := sitesData(list)
	b.Head, b.Tab = []string{askLine()}, "Мои сайты"
	if len(list) > 0 {
		b.Tab += " " + strconv.Itoa(len(list))
	}
	if len(stars) > 0 {
		starred(b.Rows, stars)
	}
	for _, o := range odd {
		b.Rows = append(b.Rows, oddRow(o))
	}
	if bad != nil {
		b.Head = []string{askLine(), ui.Bad("\u2715 список сайтов не прочитан, на экране прежний: " + ui.ShortErr(bad))}
	}
	d.mu.Lock()
	b.Pick, d.pick = d.pick, ""
	d.mu.Unlock()
	return b
}

// starred: избранные наверх, порядок внутри групп прежний.
func starred(rows []tui.BoardRow, stars []string) {
	for i := range rows {
		rows[i].Group = restGroup
		if slices.Contains(stars, rows[i].ID) {
			rows[i].Group = starGroup
		}
	}
	slices.SortStableFunc(rows, func(a, b tui.BoardRow) int { return cmp.Compare(a.Group, b.Group) })
}

func sortSites(list []siteState) {
	slices.SortFunc(list, func(a, b siteState) int { return cmp.Or(cmp.Compare(a.group, b.group), cmp.Compare(a.host, b.host)) })
}

func sitesData(list []siteState) tui.BoardData {
	b := tui.BoardData{
		Columns: ui.Pad("САЙТ", hostW) + ui.Pad("ОТВЕТ", answerW) + "КОГДА",
		Long:    ui.Pad("САЙТ", hostW) + ui.Pad("ОТВЕТ", answerW) + ui.Pad("КОГДА", whenW) + ui.Pad("СЕРТ", 9) + ui.Pad("ПОЧТА", 9) + "ДОМЕН",
		Empty:   "Список сайтов пуст: n - добавить первый сайт, d - ежедневная проверка. Любое имя можно проверить и без списка: e",
	}
	ill, never, busy := 0, 0, 0
	var oldest time.Time
	for i := range list {
		s := &list[i]
		b.Rows = append(b.Rows, listRow(s))
		if s.group == siteBad || s.group == siteWarn {
			ill++
		}
		if s.run != nil {
			busy++
		}
		switch {
		case s.open == nil:
			never++
		case oldest.IsZero() || s.open.at.Before(oldest):
			oldest = s.open.at
		}
	}
	parts := []string{ui.Count(len(list), "сайт", "сайта", "сайтов")}
	if ill > 0 {
		parts = append(parts, strconv.Itoa(ill)+" с бедой")
	}
	switch {
	case busy > 0:
		parts, b.Busy = append(parts, "проверяю "+strconv.Itoa(busy)), true
	case never > 0:
		parts = append(parts, "не проверяли "+strconv.Itoa(never))
	case !oldest.IsZero():
		parts = append(parts, "проверено "+ui.StripANSI(since(oldest)))
	}
	b.Status = strings.Join(parts, " \u00b7 ")
	return b
}

func listRow(s *siteState) tui.BoardRow {
	answer, when := level.Lamp(level.Skip, "не проверяли"), ui.Dim("-")
	if o := s.open; o != nil {
		answer, when = level.Lamp(o.level, ui.Clip(cmp.Or(o.brief, o.text), answerW-4)), since(o.at)
	}
	if do := s.doing(); do != "" {
		when = ui.Info(ui.Clip(do, whenW-1))
	}
	row := tui.BoardRow{ID: s.host, Card: s.card()}
	row.Cells = ui.Pad(ui.Clip(s.host, hostW-1), hostW) + ui.Pad(answer, answerW) + when
	row.Long = ui.Pad(ui.Clip(s.host, hostW-1), hostW) + ui.Pad(answer, answerW) + ui.Pad(when, whenW)
	for i, name := range []string{certName, mailName, regName} {
		c, cell := s.row.Get(name), ui.Dim("-")
		if c.Level != level.Skip {
			text := strings.TrimSuffix(c.Text, " дн")
			if strings.HasPrefix(text, "не ") {
				text = "сбой"
			}
			if c.Incomplete() {
				text += "?"
			}
			cell = level.Lamp(c.Level, ui.Clip(text, 6))
		}
		if i < 2 {
			cell = ui.Pad(cell, 9)
		}
		row.Long += cell
	}
	return row
}

func oddRow(o Odd) tui.BoardRow {
	cells := ui.Pad(ui.Clip(o.Host, hostW-1), hostW) + level.Lamp(level.Warn, "не проверяется")
	return tui.BoardRow{ID: o.Item, Find: o.Host, Group: oddGroup, Cells: cells, Card: &tui.Card{Title: o.Host, Sub: "не проверяется",
		About: []string{o.Why}, Enter: "поправить запись в списке"}}
}

// card: итог выбранного сайта. Самое важное первым: в низком окне остаются только первые строки.
func (s *siteState) card() *tui.Card {
	c := &tui.Card{Cut: true, Title: s.host, Sub: s.seen(), About: []string{level.Lamp(s.headline())}, Enter: "карточка: DNS, HTTP, SSL, почта, SEO, скорость, отчет"}
	add := func(label, value string) { c.Facts = append(c.Facts, tui.Fact{Label: label, Value: value}) }
	if s.open != nil && s.open.why != "" && s.open.why != s.open.text {
		add("причина", s.open.why)
	}
	if s.open != nil && s.open.fix != "" {
		add("что делать", s.open.fix)
	}
	if line := s.ladderLine(); line != "" {
		add("шаги", line)
	}
	for _, name := range []string{certName, mailName, regName} {
		if text := s.fact(name); text != "" {
			add(name, text)
		}
	}
	for _, ch := range s.causes() {
		if ch.Fix != "" && !s.advised(ch.Fix) {
			add("", ui.Dim(ch.Name+": "+ch.Fix))
		}
	}
	return c
}

// advised: ту же команду уже посоветовали под первой фразой.
func (s *siteState) advised(fix string) bool {
	_, cmd, ok := strings.Cut(fix, "tim ")
	return ok && s.open != nil && strings.HasSuffix(s.open.fix, "tim "+cmd)
}

// fact: что известно об этой проверке и когда, если не вместе с ответом сайта.
func (s *siteState) fact(name string) string {
	c := s.row.Get(name)
	if c.Level == level.Skip {
		if name == regName || s.at.IsZero() {
			return ""
		}
		return level.Lamp(level.Skip, "не проверено")
	}
	text := level.Lamp(c.Level, c.Text)
	if why := strings.TrimPrefix(c.Detail, c.Name+": "); c.Level >= level.Warn && why != "" {
		text = level.Lamp(c.Level, why)
	}
	if c.Incomplete() {
		text += ", прочитано не все"
	}
	if at := s.factAt(c); s.open == nil || s.open.at.Sub(at).Abs() > time.Minute {
		text += ui.Dim(" \u00b7 " + ui.Ago(at))
	}
	return text
}

// ladderLine: шаги одной строкой - идущие или последние.
func (s *siteState) ladderLine() string {
	var list []reach.Step
	switch {
	case s.run != nil && s.run.kind == history.Steps:
		list = s.run.steps
	case s.last != nil:
		list = s.last.Steps
	}
	var out []string
	for _, p := range list {
		out = append(out, strings.ReplaceAll(stepLamp(p, p.Name), " ", "\u00a0"))
	}
	line := strings.Join(out, "  ")
	if s.run == nil && s.last != nil && (s.open == nil || s.open.kind != history.Steps) {
		line += ui.Dim(" \u00b7 " + ui.Ago(s.last.Ended))
	}
	return line
}

func stepLamp(p reach.Step, text string) string {
	switch p.State {
	case reach.Asking:
		return ui.Info("\u25cb " + text)
	case reach.Failed, reach.Late:
		return level.Lamp(level.Bad, text)
	case reach.Done:
		return level.Lamp(max(p.Level, level.OK), text)
	}
	return level.Lamp(level.Skip, text)
}

// since: давность проверки; старше суток - янтарная.
func since(t time.Time) string {
	if t.IsZero() {
		return "-"
	}
	d := time.Since(t)
	if d < time.Minute {
		return "только что"
	}
	if d > health.StaleAfter {
		return ui.Warn(ui.Short(d))
	}
	return ui.Short(d)
}
