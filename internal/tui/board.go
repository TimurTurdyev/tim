package tui

import (
	"cmp"
	"slices"
	"strings"
	"time"

	"charm.land/bubbles/v2/textinput"
	tea "charm.land/bubbletea/v2"

	"github.com/TimurTurdyev/tim/internal/fuzzy"
)

// Доска: список строк с шапкой колонок и группами, карточка выбранной строки, действия буквами. На
// ней живут экраны без своей логики: Сеть, Сайты, Серверы, Утилиты. Данные и действия приходят из
// разделов. Действия над строкой - капы в её карточке, над экраном - в нижней строке.

// BoardRow: строка доски. Cells уже с цветом, полосу выбора доска добавит сама. Card - карточка
// справа или под списком; у строки-прозы без действий вместо неё Inline - одна строка со стрелкой под ней.
type BoardRow struct {
	ID     string
	Cells  string
	Group  string // заголовок группы, к которой строка относится, со счётчиком
	Card   *Card
	Inline string
	Find   string // по чему искать, если не по ID
	// Title, Sub и Pane: карточка по-старому - заголовок и строки как есть.
	Title string
	Sub   string
	Pane  []string
	// Long: ячейки, когда карточка под списком и у строки вся ширина; пусто - те же Cells.
	Long string
}

// BoardData: всё, что показывает доска за один раз.
type BoardData struct {
	Status  string
	Tab     string   // название вкладки со счётчиком, если доска - вкладка
	Head    []string // над списком: полосы, сводка
	Lamps   []string // короткие состояния под шапкой: по два в ряд, если влезают
	Columns string   // шапка таблицы прямо над строками
	Long    string   // шапка для Long
	Pick    string   // поставить курсор на эту строку
	Busy    bool     // работа идет: у статуса бегунок
	Wide    bool     // строки шире 56 колонок: карточка всегда под списком
	Rows    []BoardRow
	Foot    []string // под списком: замечания
	Empty   string   // что сказать, если строк нет
}

// BoardAction: действие по букве. Do открывает экран или выходит; Run делает в фоне со строкой
// состояния, потом доска перечитывается. Free - действие над экраном, оно в нижней строке; остальные
// - над строкой, они в её карточке. Note - последствие у капа: "закроет tim", "sudo, закроет tim".
type BoardAction struct {
	Key, Label string
	Doing      string // что пишет строка состояния, пока идёт Run; пусто - подпись
	Note       string
	Do         func(row *BoardRow) Action
	Run        func(row *BoardRow) (string, error)
	Free       bool
	Hidden     bool // только в справке "?": нужно редко
	Loose      bool // Run не останавливает клавиши экрана
	// When: действие строки есть только у таких строк - например "отметить своим" у нового.
	When func(row *BoardRow) bool
}

// fits: действие подходит к строке.
func (a BoardAction) fits(row *BoardRow) bool {
	if row == nil {
		return a.Free
	}
	return a.When == nil || a.When(row)
}

// BoardOpts: источники доски.
type BoardOpts struct {
	Crumbs  []string
	Command func(row *BoardRow) string
	Load    func(fresh bool) BoardData // fresh - по r, иначе можно отдать из кэша
	Loading string                     // что сказать, пока первая загрузка идёт
	// Wait: заметка на время первой загрузки вместо строки Loading - например этапы сбора.
	Wait    func(width int) []string
	Actions []BoardAction
	Every   time.Duration // перечитывать само; 0 - только по r
	Stamp   func() string // с Every: перечитать, только если отметка другая
	Static  bool          // данные не меняются: без r
	Search  bool          // "/" ищет по строкам
	Tab     string        // название вкладки, пока данных нет
	Named   func() string // то же, если меняется и до первого показа
	Order   string        // как отсортировано - справа в строке управления
	Refresh bool          // первая загрузка - из кэша, сразу за ней свежая
	// Miss: что сделать с запросом, которого нет в списке - например проверить его как домен.
	Miss  func(q string) (string, Action)
	Enter func(row *BoardRow) string
	// Palette: своя группа палитры ":" - заголовок и строки; см. Paletter.
	Palette func() (string, []CommandEntry)
	Quiet   bool         // перечитывание по Every не показывать в статусе
	Renew   *BoardAction // r делает это вместо Load(true)
	Closed  func()
}

type board struct {
	opts    BoardOpts
	data    BoardData
	shown   []int // строки данных в списке по порядку
	list    List
	input   textinput.Model
	have    bool
	loading bool
	note    string // справа от поиска, до следующей клавиши
	sought  string // по чему искали в прошлый раз
	silent  bool   // идущая загрузка началась сама
	stamp   string
	inTabs  bool // строку поиска рисуют вкладки
	moved   bool // курсор двигали: до этого свежие данные ставят его на первую строку
	fresh   bool // свежая загрузка после кэша уже шла
}

type (
	boardDataMsg struct {
		data BoardData
	}
	boardTickMsg struct{}
)

// NewBoard создаёт доску.
func NewBoard(o BoardOpts) Screen {
	in := textinput.New()
	in.Prompt = symPointer + " "
	in.Placeholder = "найти"
	in.SetWidth(30)
	st := in.Styles()
	st.Focused.Prompt = stylePrompt
	st.Focused.Placeholder = styleHint
	st.Cursor.Color = colAccent
	in.SetStyles(st)
	in.Blur()
	return &board{opts: o, input: in}
}

func (b *board) Init() tea.Cmd { return tea.Batch(b.load(false), b.tick()) }

func (b *board) load(fresh bool) tea.Cmd {
	if b.loading {
		return nil
	}
	b.loading, b.silent = true, false
	if b.opts.Stamp != nil {
		b.stamp = b.opts.Stamp()
	}
	return func() tea.Msg { return boardDataMsg{b.opts.Load(fresh)} }
}

// reread: перечитать, если отметка другая. Стоящую загрузку не ждет: следующий тик увидит то же самое.
func (b *board) reread() tea.Cmd {
	if b.loading || b.opts.Stamp != nil && b.opts.Stamp() == b.stamp {
		return nil
	}
	cmd := b.load(false)
	b.silent = b.opts.Quiet
	return cmd
}

// Closed: экран закрыли.
func (b *board) Closed() {
	if b.opts.Closed != nil {
		b.opts.Closed()
	}
}

func (b *board) tick() tea.Cmd {
	if b.opts.Every <= 0 {
		return nil
	}
	return tea.Tick(b.opts.Every, func(time.Time) tea.Msg { return boardTickMsg{} })
}

func (b *board) Crumbs() []string { return b.opts.Crumbs }

// TabName: доска во вкладке.
func (b *board) TabName() string {
	if b.opts.Named != nil {
		return b.opts.Named()
	}
	if b.data.Tab != "" {
		return b.data.Tab
	}
	if b.opts.Tab != "" {
		return b.opts.Tab
	}
	if len(b.opts.Crumbs) > 0 {
		return b.opts.Crumbs[len(b.opts.Crumbs)-1]
	}
	return ""
}

func (b *board) Status() string {
	switch {
	case !b.have:
		return spinFrames[0] + " смотрю"
	case b.data.Busy:
		return spinFrames[0] + " " + b.data.Status
	case b.loading && !b.silent && b.data.Status != "":
		return spinFrames[0] + " " + b.data.Status + " " + symSep + " обновляю"
	case b.loading && !b.silent:
		return spinFrames[0] + " обновляю"
	}
	return b.data.Status
}

func (b *board) Palette() (string, []CommandEntry) {
	if b.opts.Palette == nil {
		return "", nil
	}
	return b.opts.Palette()
}

func (b *board) Command() string {
	if b.opts.Command == nil {
		return ""
	}
	return b.opts.Command(b.current())
}

func (b *board) Typing() bool { return b.input.Focused() }

// Escape: первый esc уходит из поиска, второй его очищает.
func (b *board) Escape() bool {
	switch {
	case b.input.Focused() && len(b.shown) > 0:
		b.input.Blur()
	case b.input.Value() != "":
		b.input.Blur()
		b.input.SetValue("")
		b.refill()
	case b.input.Focused():
		b.input.Blur()
	default:
		return false
	}
	return true
}

func (b *board) setInTabs() {
	b.inTabs = true
	b.input.SetWidth(tabSearchW)
}

func (b *board) OrderText() string { return cmp.Or(b.note, b.opts.Order) }

// SearchLine: строка поиска в строке вкладок или над списком.
func (b *board) SearchLine() string {
	if !b.opts.Search {
		return ""
	}
	switch {
	case b.input.Focused():
		return b.input.View()
	case b.input.Value() != "":
		return stylePrompt.Render(symPointer) + " " + styleText.Render(b.input.Value())
	}
	return styleHint.Render(symPointer + " найти")
}

func (b *board) Keys() []Key {
	if b.input.Focused() {
		return []Key{{"enter", "готово"}, {"esc", "очистить"}}
	}
	if !b.have {
		if b.opts.Static {
			return nil
		}
		return []Key{{"r", "обновить"}}
	}
	var k []Key
	for _, a := range b.opts.Actions {
		if (a.Key == "enter" && b.current() != nil && a.fits(b.current()) || a.Free) && !a.Hidden {
			k = append(k, Key{a.Key, a.Label})
		}
	}
	if b.opts.Search && len(b.data.Rows) > 0 {
		k = append(k, Key{"/", "найти"})
	}
	switch {
	case b.opts.Renew != nil:
		k = append(k, Key{"r", b.opts.Renew.Label})
	case !b.opts.Static:
		k = append(k, Key{"r", "обновить"})
	}
	return k
}

// HelpKeys: в справке - и редкие действия экрана, и действия строки.
func (b *board) HelpKeys() []Key {
	k := b.Keys()
	for _, a := range b.opts.Actions {
		if a.Hidden || !a.Free && a.Key != "enter" {
			k = append(k, Key{a.Key, a.Label})
		}
	}
	return k
}

func (b *board) current() *BoardRow {
	if i := b.rowAt(b.list.Cursor); i >= 0 {
		return &b.data.Rows[i]
	}
	return nil
}

// rowAt: строка данных под строкой списка; заголовок группы - -1.
func (b *board) rowAt(listIdx int) int {
	if listIdx < 0 || listIdx >= len(b.list.Rows) || b.list.Rows[listIdx].Header {
		return -1
	}
	n := 0
	for i := 0; i < listIdx; i++ {
		if !b.list.Rows[i].Header {
			n++
		}
	}
	if n < len(b.shown) {
		return b.shown[n]
	}
	return -1
}

func (b *board) currentID() string {
	if c := b.current(); c != nil {
		return c.ID
	}
	return ""
}

func (b *board) refill() { b.refillAt(b.currentID()) }

// refillAt собирает видимые строки и ставит курсор на строку cur, если она осталась.
func (b *board) refillAt(cur string) {
	q := strings.TrimSpace(b.input.Value())
	typed := q != b.sought
	b.sought = q
	b.shown = b.shown[:0]
	if q != "" {
		texts := make([]string, len(b.data.Rows))
		for i, r := range b.data.Rows {
			texts[i] = r.ID + " " + r.Find
		}
		for _, m := range fuzzy.Filter(q, texts) {
			b.shown = append(b.shown, m.Index)
			if typed && strings.EqualFold(b.data.Rows[m.Index].ID, q) {
				cur = b.data.Rows[m.Index].ID // имя набрано целиком
			}
		}
	} else {
		for i := range b.data.Rows {
			b.shown = append(b.shown, i)
		}
	}
	b.list.Rows = nil
	group := ""
	for _, i := range b.shown {
		r := b.data.Rows[i]
		if r.Group != "" && r.Group != group {
			group = r.Group
			b.list.Rows = append(b.list.Rows, Row{Header: true, Text: group, Render: func(bool, int) string {
				return "   " + styleHead.Render(r.Group)
			}})
		}
		b.list.Rows = append(b.list.Rows, Row{Text: r.ID, Render: func(sel bool, w int) string {
			if r.Long != "" && b.long(w) {
				return SelRow(sel, w, r.Long)
			}
			return SelRow(sel, w, r.Cells)
		}})
	}
	// Курсор остаётся на той же строке, даже если она уехала по списку.
	b.list.Cursor = min(b.list.Cursor, max(0, len(b.list.Rows)-1))
	for li := range b.list.Rows {
		if i := b.rowAt(li); i >= 0 && b.data.Rows[i].ID == cur && cur != "" {
			b.list.Cursor = li
		}
	}
	b.list.Skip(1)
}

// showPicked: строка, на которую просили встать, не прячется за поиском.
func (b *board) showPicked(id string) {
	if id == "" || b.currentID() == id || b.input.Value() == "" {
		return
	}
	b.input.SetValue("")
	b.input.Blur()
	b.refillAt(id)
	b.note = "поиск сброшен: " + id + " под него не подходит"
}

func (b *board) Update(msg tea.Msg, app *App) tea.Cmd {
	switch msg := msg.(type) {
	case boardDataMsg:
		// Выделенную строку спросить до подмены: номера shown относятся к прежним строкам.
		cur := b.currentID()
		if msg.data.Pick != "" {
			cur, b.moved = msg.data.Pick, true
		}
		b.data, b.have, b.loading = msg.data, true, false
		if b.opts.Refresh && !b.moved {
			cur, b.list = "", List{}
		}
		b.refillAt(cur)
		b.showPicked(msg.data.Pick)
		if b.opts.Refresh && !b.fresh {
			b.fresh = true
			return b.load(true)
		}
		return nil
	case boardTickMsg:
		return tea.Batch(b.reread(), b.tick())
	case JobDone:
		return b.load(false)
	case tea.KeyPressMsg:
		return b.key(msg, app)
	case tea.PasteMsg:
		if b.input.Focused() {
			return b.edit(msg)
		}
	}
	return nil
}

func (b *board) edit(msg tea.Msg) tea.Cmd {
	var cmd tea.Cmd
	before := b.input.Value()
	b.input, cmd = b.input.Update(msg)
	if b.input.Value() != before {
		b.refill()
	}
	return cmd
}

// takes: действие строки или экрана важнее листания вкладок той же буквой.
func (b *board) takes(k string) bool {
	return slices.ContainsFunc(b.opts.Actions, func(a BoardAction) bool { return a.Key == k })
}

func (b *board) key(msg tea.KeyPressMsg, app *App) tea.Cmd {
	k := msg.String()
	b.note = ""
	if b.input.Focused() {
		if k == "enter" {
			b.input.Blur()
			if q := strings.TrimSpace(b.input.Value()); len(b.shown) == 0 && b.opts.Miss != nil && q != "" {
				_, act := b.opts.Miss(q)
				return app.Do(act)
			}
			return nil
		}
		return b.edit(msg)
	}
	if b.list.Key(k, 10) {
		b.moved = true
		return nil
	}
	switch {
	case k == "/" && b.opts.Search:
		return b.input.Focus()
	case k == "r" && b.opts.Renew != nil:
		return b.run(*b.opts.Renew, nil, app)
	case k == "r" && !b.opts.Static:
		return b.load(true)
	}
	row := b.current()
	for _, a := range b.opts.Actions {
		if a.Key != k || !a.Free && !a.fits(row) {
			continue
		}
		return b.run(a, row, app)
	}
	return nil
}

func (b *board) run(a BoardAction, row *BoardRow, app *App) tea.Cmd {
	switch {
	case a.Run != nil:
		doing := a.Doing
		if doing == "" {
			doing = a.Label
		}
		return app.work(Work{Doing: doing, Do: func() (string, error) { return a.Run(row) }, Loose: a.Loose})
	case a.Do != nil:
		return app.Do(a.Do(row))
	}
	return nil
}
