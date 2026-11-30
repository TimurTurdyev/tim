package tui

import (
	"math/rand/v2"
	"slices"
	"time"

	"charm.land/bubbles/v2/textinput"
	tea "charm.land/bubbletea/v2"

	"github.com/TimurTurdyev/tim/internal/brand"
	"github.com/TimurTurdyev/tim/internal/level"
	"github.com/TimurTurdyev/tim/internal/ui"
)

// Главный экран: лок-ап, слева разделы, справа содержимое выбранного. Выделение одно: enter ведет
// внутрь того, что выделено, esc - обратно. Поиск по "/" закрывает разделы собой.

// KindRecent: группа недавних команд в поиске.
const KindRecent = "недавнее"

// Hit: то, что находится поиском, - команда, сервер, раздел.
type Hit struct {
	Kind  string // группа: недавнее, команды, серверы...
	Title string
	Hint  string // серым справа
	Note  string // цветное справа, например лампа и порт
	Key   string // чем отличается от тезки
	Enter string // что сделает enter
	Edit  bool   // меняющая команда: enter подставит её в ":" для правки
	Open  func() Action
}

// HomeDetail: одна беда объекта. Short - коротко, Text - что случилось, Fix - с чего начать.
type HomeDetail struct {
	Level                  level.Level
	Name, Short, Text, Fix string
}

// HomeFact: что известно об объекте помимо бед; пустой Text - данных нет.
type HomeFact struct{ Name, Text string }

// HomeRow: строка справа. Head - заголовок группы; у строки с Kids enter раскрывает список.
type HomeRow struct {
	Key     string // по нему выделение находит строку после обновления
	Head    bool
	Level   level.Level
	Name    string
	Kind    string   // что за объект: "сервер", "сайт"
	Parts   []string // что не так; не влезшее сворачивается в "и еще N"
	Value   string   // готовое цветное значение вместо Parts
	Facts   []HomeFact
	Unknown bool // состояние неизвестно или известно не все
	Details []HomeDetail
	Own     int       // сколько первых Details относятся к самой строке, остальные - другие беды объекта
	At      time.Time // когда проверяли
	Note    string    // пояснение, если бед нет; с бедами - объект, если Name его не называет
	Enter   string    // подпись enter внизу
	Goes    string    // куда ведет enter - в подробностях
	Kids    []HomeRow
	Open    func() Action
}

// Section: раздел с буквой быстрого перехода. Rows - строки, которые известны сразу.
type Section struct {
	Key, Title, Hint string
	Rows             []HomeRow
	Open             func() Action
}

// HomeData: быстрая часть главного - шапка, недавнее, разделы.
type HomeData struct {
	Header   []string
	Recent   []Hit
	Sections []Section
}

// HomeCount: сколько объектов с ошибкой и сколько только с замечаниями.
type HomeCount struct{ Bad, Warn int }

// HomeBrief: состояние машины коротко для шапки; Net - во вторую строку.
type HomeBrief struct {
	Text string
	Net  bool
}

// HomeMachine: медленная часть. Ключ карт - буква раздела, пустой - "Сейчас".
type HomeMachine struct {
	Mood   brand.Mood
	Brief  []HomeBrief
	Counts map[string]HomeCount
	Pages  map[string][]HomeRow
	Notes  map[string]string // давность проверок
	Empty  map[string]string // что сказать, когда бед нет
}

// HomeOpts: источники главного экрана.
type HomeOpts struct {
	Load    func() HomeData
	Machine func() HomeMachine
	// Reread: то же с прежним состоянием машины, если сохраненные проверки изменились.
	Reread func() (HomeMachine, bool)
	Search func(q string) []Hit
	// Prepare: собрать то, что для поиска читается с диска; зовется в фоне, когда его открыли.
	Prepare func()
}

type home struct {
	opts      HomeOpts
	data      HomeData
	mach      HomeMachine
	machOK    bool
	loading   bool
	again     bool // вернулись до конца сбора: он мог прочитать проверки раньше, чем их обновили
	started   time.Time
	sec       string // буква раздела, пусто - "Сейчас"
	inside    bool   // выделение справа
	expanded  map[string]bool
	rows      []homeLine
	list      List
	input     textinput.Model
	searching bool
	moved     bool // находку выбирали стрелками
	preparing bool // часть находок еще собирается
	hits      []Hit
	found     List
	blink     bool
	shutAt    int // кадр общего тикера, на котором глаза закроются
	perkTill  int // до этого кадра уши подняты
	inputRow  int
}

// homeLine: видимая строка справа; kid - внутри раскрытой группы.
type homeLine struct {
	HomeRow
	kid bool
}

type (
	homeDataMsg    HomeData
	homeMachineMsg HomeMachine
	homeRereadMsg  HomeMachine
	homeReadyMsg   struct{}
)

// NewHome создаёт главный экран.
func NewHome(opts HomeOpts) Screen {
	in := textinput.New()
	in.Prompt = symPointer + " "
	// Пробел первым: курсор стоит на нём, а не закрывает первую букву подсказки.
	in.Placeholder = " команда, проект, сервер, домен"
	in.SetWidth(56)
	st := in.Styles()
	st.Focused.Prompt = stylePrompt
	st.Focused.Placeholder = styleHint
	st.Cursor.Color = colAccent
	in.SetStyles(st)
	in.SetVirtualCursor(false)
	in.Blur()
	return &home{opts: opts, input: in, expanded: map[string]bool{}}
}

// Cursor: настоящий курсор в строке ввода; её строку знает View.
func (h *home) Cursor() *tea.Cursor {
	c := h.input.Cursor()
	if c == nil || !h.searching {
		return nil
	}
	c.X += 3
	c.Y += h.inputRow
	return c
}

func (h *home) Init() tea.Cmd {
	return tea.Batch(textinput.Blink, h.reload())
}

func (h *home) reload() tea.Cmd {
	h.started, h.loading = time.Now(), true
	return tea.Batch(
		func() tea.Msg { return homeDataMsg(h.opts.Load()) },
		func() tea.Msg { return homeMachineMsg(h.opts.Machine()) },
	)
}

// Returned: пока был открыт другой экран, сервер или сайт могли проверить.
func (h *home) Returned() tea.Cmd {
	if h.loading {
		h.again = true
		return nil
	}
	return func() tea.Msg {
		if m, ok := h.opts.Reread(); ok {
			return homeRereadMsg(m)
		}
		return nil
	}
}

// Animating: маскот моргает, пока главный открыт; секунды сбора идут, пока он не закончен.
func (h *home) Animating() bool { return true }

// hear: уши подняты полсекунды - Слэш заметил действие.
func (h *home) hear() { h.perkTill = animFrame + 3 }

// Tick: глаза закрыты один кадр, следующее моргание через 3-7 секунд.
func (h *home) Tick(frame int) {
	seeOutcome(frame)
	h.blink = frame == h.shutAt
	if frame > h.shutAt {
		h.shutAt = frame + 12 + rand.IntN(16)
	}
}

// Escape: esc закрывает поиск, потом возвращает к разделам; дальше - к выходу.
func (h *home) Escape() bool {
	switch {
	case h.searching:
		h.searching = false
		h.input.Blur()
		h.input.SetValue("")
	case h.inside:
		h.inside = false
	default:
		return false
	}
	return true
}

func (h *home) Crumbs() []string { return nil }
func (h *home) Status() string   { return "" }
func (h *home) Command() string  { return "" }
func (h *home) Typing() bool     { return h.searching }

func (h *home) Keys() []Key {
	switch {
	case h.searching:
		keys := []Key{{"tab", "дополнить"}, {"esc", "закрыть"}}
		if hit := h.hitAt(h.found.Cursor); hit != nil && hit.Enter != "" {
			return append([]Key{{"enter", hit.Enter}}, keys...)
		}
		return keys
	case h.inside:
		var keys []Key
		if r := h.row(); r != nil && len(r.Kids) > 0 {
			keys = append(keys, Key{"enter", map[bool]string{false: "раскрыть", true: "свернуть"}[h.expanded[r.Key]]})
		} else if r != nil && r.Open != nil {
			keys = append(keys, Key{"enter", r.Enter})
		}
		return append(keys, Key{symUpDown + symLR, "выбор"}, Key{"/", "найти"}, Key{"esc", "к разделам"})
	case h.selectable():
		return []Key{{"enter", "внутрь"}, {symUpDown + symLR, "выбор"}, {"/", "найти"}}
	}
	return []Key{{"/", "найти"}}
}

// HelpKeys: в справке - еще стрелки и буквы разделов.
func (h *home) HelpKeys() []Key {
	keys := append(h.Keys(), Key{"ctrl+r", "обновить"})
	for _, s := range h.data.Sections {
		keys = append(keys, Key{s.Key, s.Title + " целиком"})
	}
	return keys
}

func (h *home) section() *Section {
	for i := range h.data.Sections {
		if h.data.Sections[i].Key == h.sec {
			return &h.data.Sections[i]
		}
	}
	return nil
}

// refill собирает строки выбранного раздела; выделение остается на той же строке, а если ее
// больше нет - на том же месте.
func (h *home) refill() {
	key := ""
	if r := h.row(); r != nil {
		key = r.Key
	}
	h.rows = nil
	add := func(rows []HomeRow) {
		for _, r := range rows {
			h.rows = append(h.rows, homeLine{HomeRow: r})
			if len(r.Kids) > 0 && h.expanded[r.Key] {
				for _, k := range r.Kids {
					h.rows = append(h.rows, homeLine{k, true})
				}
			}
		}
	}
	if s := h.section(); s != nil {
		add([]HomeRow{{Key: "open", Name: "Открыть раздел целиком", Note: s.Title + ": " + s.Hint, Enter: "раздел",
			Goes: "открыть раздел целиком", Open: s.Open}})
		add(s.Rows)
	}
	page := h.mach.Pages[h.sec]
	if empty := h.mach.Empty[h.sec]; len(page) == 0 && h.sec != "" && empty != "" {
		page = []HomeRow{{Head: true, Name: empty}}
	}
	add(page)
	h.list.Rows = make([]Row, len(h.rows))
	for i, r := range h.rows {
		h.list.Rows[i] = Row{Header: r.Head}
	}
	h.list.Cursor = max(0, min(h.list.Cursor, len(h.rows)-1))
	if i := slices.IndexFunc(h.rows, func(r homeLine) bool { return !r.Head && r.Key == key }); i >= 0 {
		h.list.Cursor = i
	}
	// Пока выделение не внутри, вправо ведет сразу к первому объекту, а не к строке "раздел целиком".
	if !h.inside && (key == "" || key == "open") {
		if i := slices.IndexFunc(h.rows, func(r homeLine) bool { return !r.Head && r.Key != "open" }); i >= 0 {
			h.list.Cursor = i
		}
	}
	h.list.Skip(1)
	if !h.selectable() {
		h.inside = false
	}
}

func (h *home) selectable() bool {
	return slices.ContainsFunc(h.rows, func(r homeLine) bool { return !r.Head })
}

// row: выделенная строка справа; nil - выделять нечего.
func (h *home) row() *homeLine {
	if i := h.list.Cursor; i >= 0 && i < len(h.rows) && !h.rows[i].Head {
		return &h.rows[i]
	}
	return nil
}

func (h *home) Update(msg tea.Msg, app *App) tea.Cmd {
	switch msg := msg.(type) {
	case homeDataMsg:
		h.data = HomeData(msg)
		h.refill()
		if h.searching {
			h.searchAgain()
		}
		return nil
	case homeMachineMsg:
		h.mach, h.machOK, h.loading = HomeMachine(msg), true, false
		h.refill()
		if h.again {
			h.again = false
			return h.Returned()
		}
		return nil
	case homeReadyMsg:
		h.preparing = false
		if h.searching {
			h.searchAgain()
		}
		return nil
	case homeRereadMsg:
		if h.loading {
			h.again = true
			return nil
		}
		h.mach = HomeMachine(msg)
		h.refill()
		return nil
	case tea.KeyPressMsg:
		if msg.String() == "ctrl+r" {
			h.hear()
			return h.reload()
		}
		if h.searching {
			return h.searchKey(msg, app)
		}
		return h.key(msg, app)
	}
	var cmd tea.Cmd
	h.input, cmd = h.input.Update(msg)
	return cmd
}

func (h *home) key(msg tea.KeyPressMsg, app *App) tea.Cmd {
	k := msg.String()
	switch k {
	case "/":
		h.searching = true
		h.hear()
		h.search()
		return tea.Batch(h.input.Focus(), h.prepare())
	case "right", "l":
		h.inside = h.inside || h.selectable()
		return nil
	case "left", "h":
		h.inside = false
		return nil
	case "enter":
		if !h.inside {
			h.inside = h.selectable()
			return nil
		}
		return h.enter(app)
	}
	if h.inside && h.list.Key(k, 10) {
		return nil
	}
	if !h.inside && h.moveSection(k) {
		return nil
	}
	for _, s := range h.data.Sections {
		if s.Key == k && s.Open != nil {
			return app.Do(s.Open())
		}
	}
	return nil
}

func (h *home) enter(app *App) tea.Cmd {
	r := h.row()
	switch {
	case r == nil:
		return nil
	case len(r.Kids) > 0:
		h.expanded[r.Key] = !h.expanded[r.Key]
		h.refill()
		return nil
	case r.Open != nil:
		return app.Do(r.Open())
	}
	return nil
}

// moveSection: движение по разделам слева; у нового раздела список с начала.
func (h *home) moveSection(k string) bool {
	keys := []string{""}
	for _, s := range h.data.Sections {
		keys = append(keys, s.Key)
	}
	l := List{Rows: make([]Row, len(keys)), Cursor: max(0, slices.Index(keys, h.sec))}
	if !l.Key(k, len(keys)) {
		return false
	}
	if keys[l.Cursor] != h.sec {
		h.sec, h.list, h.rows = keys[l.Cursor], List{}, nil
		h.refill()
	}
	return true
}

// look: настроение машины, поверх него - исход последнего действия сессии; уши и моргание.
func (h *home) look() brand.Look {
	l := brand.Look{Mood: sessionMood(h.mach.Mood), Light: ui.Light()}
	switch {
	case animFrame < h.perkTill || outcomePerk(animFrame):
		l.Mood |= brand.Perk
	case h.blink:
		l.Mood |= brand.Blink
	}
	return l
}
