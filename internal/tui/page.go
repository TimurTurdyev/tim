package tui

import (
	"fmt"
	"slices"
	"strings"
	"time"

	"charm.land/bubbles/v2/textinput"
	tea "charm.land/bubbletea/v2"

	"github.com/TimurTurdyev/tim/internal/ui"
)

// holdGap: нажатия чаще - это удержание клавиши, а не набор.
const holdGap = 120 * time.Millisecond

// PageData: что на странице сейчас. Lines собирает строки под ширину.
type PageData struct {
	Status  string
	Command string // вместо общей, когда зависит от набранного
	Busy    bool   // у статуса бегунок
	Lines   func(width int) []string
	Actions []PageAction
	Done    bool // дело сделано, поле больше не нужно
}

// PageAction: действие страницы по букве; enter - главное. Hidden работает, но не показывается: клавиши приходят пачкой,
// и вторая не ждет, пока страница перечитается после первой.
type PageAction struct {
	Key, Label string
	Do         func() Action
	Hidden     bool
	Rare       bool // только в справке "?"
}

// PageOpts: источники страницы. Load в сеть не ходит: он зовется на каждую букву поля. fresh - перечитать и то, что
// от набранного не зависит.
type PageOpts struct {
	Crumbs  []string
	Command string
	Load    func(text string, fresh bool) PageData
	Every   time.Duration
	Stamp   func() string // с Every: перечитать, если отметка другая
	Field   string        // подпись поля ввода; пусто - поля нет
	Value   string
	Example string
	Opener  string        // клавиша, которой открыли: зажатая, она в поле не остается
	Reread  bool          // r перечитывает
	Left    func()        // страницу закрыли или закрыли другим экраном
	Closed  func()        // страницу закрыли совсем
	Tab     func() string // название, если страница - вкладка
}

// page: длинный текст с прокруткой, действиями и, если надо, одним полем ввода.
type page struct {
	opts    PageOpts
	data    PageData
	have    bool
	input   textinput.Model
	turn    int  // какая загрузка последняя
	ready   int  // какая пришла
	enter   bool // enter нажали, пока набранное еще проверялось
	stamp   string
	pressed time.Time // когда в поле последний раз пришла клавиша, которой открыли
	typed   bool      // набирали что-то еще
	top     int
	height  int // сколько строк видно
	total   int
}

type (
	pageDataMsg struct {
		turn int
		data PageData
	}
	pageTickMsg struct{}
)

// NewPage создает страницу.
func NewPage(o PageOpts) Screen {
	p := &page{opts: o}
	if o.Field == "" {
		return p
	}
	in := textinput.New()
	in.Prompt, in.Placeholder = "", o.Example
	in.SetWidth(48)
	st := in.Styles()
	st.Focused.Placeholder = styleHint
	st.Cursor.Color = colAccent
	in.SetStyles(st)
	in.SetValue(o.Value)
	in.CursorEnd()
	in.Focus()
	p.input = in
	return p
}

func (p *page) Init() tea.Cmd {
	return tea.Batch(p.load(true), p.tick())
}

// Returned: пока был открыт другой экран, многое могло поменяться.
func (p *page) Returned() tea.Cmd { return p.load(true) }

// Closed: страницы больше нет на экране.
func (p *page) Closed() {
	p.Covered()
	if p.opts.Closed != nil {
		p.opts.Closed()
	}
}

// Covered: ее не видно, но она еще вернется.
func (p *page) Covered() {
	if p.opts.Left != nil {
		p.opts.Left()
	}
}

func (p *page) TabName() string {
	if p.opts.Tab == nil {
		return ""
	}
	return p.opts.Tab()
}

// takes: действие страницы важнее листания вкладок той же буквой.
func (p *page) takes(k string) bool {
	return slices.ContainsFunc(p.data.Actions, func(a PageAction) bool { return a.Key == k })
}

func (p *page) load(fresh bool) tea.Cmd {
	p.turn++
	turn, text := p.turn, p.input.Value()
	if p.opts.Stamp != nil && fresh {
		p.stamp = p.opts.Stamp()
	}
	return func() tea.Msg { return pageDataMsg{turn, p.opts.Load(text, fresh)} }
}

func (p *page) tick() tea.Cmd {
	if p.opts.Every <= 0 {
		return nil
	}
	return tea.Tick(p.opts.Every, func(time.Time) tea.Msg { return pageTickMsg{} })
}

func (p *page) Crumbs() []string { return p.opts.Crumbs }
func (p *page) Typing() bool     { return p.opts.Field != "" && !p.data.Done }

func (p *page) Command() string {
	if p.data.Command != "" {
		return p.data.Command
	}
	return p.opts.Command
}

func (p *page) Status() string {
	switch {
	case !p.have:
		return spinFrames[0] + " смотрю"
	case p.data.Busy:
		return spinFrames[0] + " " + p.data.Status
	case p.data.Status == "" && p.total > p.height && p.height > 0:
		return fmt.Sprintf("строки %d-%d из %d", p.top+1, min(p.total, p.top+p.height), p.total)
	}
	return p.data.Status
}

func (p *page) Keys() []Key {
	var k []Key
	for _, a := range p.data.Actions {
		if a.Key == "enter" && !a.Hidden {
			k = append(k, Key{a.Key, a.Label})
		}
	}
	if p.opts.Reread && !p.Typing() {
		k = append(k, Key{"r", "обновить"})
	}
	return k
}

// HelpKeys: действия по буквам и так видны внизу страницы, в справке они все вместе.
func (p *page) HelpKeys() []Key {
	k := p.Keys()
	for _, a := range p.data.Actions {
		if a.Key != "enter" && !a.Hidden && !p.Typing() {
			k = append(k, Key{a.Key, a.Label})
		}
	}
	return k
}

func (p *page) Update(msg tea.Msg, app *App) tea.Cmd {
	switch msg := msg.(type) {
	case pageDataMsg:
		if msg.turn < p.ready {
			return nil
		}
		p.ready, p.data, p.have = msg.turn, msg.data, true
		if p.enter && p.ready == p.turn {
			p.enter = false
			return p.act("enter", app)
		}
		return nil
	case pageTickMsg:
		if p.opts.Stamp != nil && p.opts.Stamp() == p.stamp {
			return p.tick()
		}
		return tea.Batch(p.load(true), p.tick())
	case JobDone:
		return p.load(true)
	case tea.KeyPressMsg:
		return p.key(msg, app)
	case tea.PasteMsg:
		if p.Typing() {
			p.typed = true
			return p.edit(msg)
		}
	}
	return nil
}

func (p *page) edit(msg tea.Msg) tea.Cmd {
	var cmd tea.Cmd
	before := p.input.Value()
	p.input, cmd = p.input.Update(msg)
	if p.input.Value() != before {
		p.enter, p.top = false, 0
		return tea.Batch(cmd, p.load(false))
	}
	return cmd
}

func (p *page) key(msg tea.KeyPressMsg, app *App) tea.Cmd {
	k := msg.String()
	if p.Typing() {
		switch k {
		case "enter":
			if p.ready != p.turn {
				p.enter = true
				return nil
			}
			return p.act(k, app)
		case "up", "down", "pgup", "pgdown":
			p.scroll(k)
			return nil
		}
		if p.held(msg) {
			p.input.SetValue(p.opts.Value)
			p.input.CursorEnd()
			return p.load(false)
		}
		return p.edit(msg)
	}
	if p.scroll(k) {
		return nil
	}
	if k == "r" && p.opts.Reread {
		return p.load(true)
	}
	return p.act(k, app)
}

// held: клавишу, открывшую страницу, все еще держат.
func (p *page) held(msg tea.KeyPressMsg) bool {
	k := msg.String()
	if r := []rune(k); len(r) == 1 && ruLayout[r[0]] != 0 {
		k = string(ruLayout[r[0]])
	}
	if p.typed || p.opts.Opener == "" || k != p.opts.Opener {
		p.typed = true
		return false
	}
	was := p.pressed
	p.pressed = time.Now()
	return time.Since(was) < holdGap
}

func (p *page) act(k string, app *App) tea.Cmd {
	i := slices.IndexFunc(p.data.Actions, func(a PageAction) bool { return a.Key == k })
	if i < 0 {
		return nil
	}
	cmd := app.Do(p.data.Actions[i].Do())
	// Действие могло поменять страницу само, ждать тикера незачем.
	if p.opts.Stamp != nil && p.opts.Stamp() != p.stamp {
		return tea.Batch(cmd, p.load(true))
	}
	return cmd
}

func (p *page) scroll(k string) bool {
	step := max(1, p.height-1)
	switch k {
	case "up", "k":
		p.top--
	case "down", "j":
		p.top++
	case "pgup":
		p.top -= step
	case "pgdown", "space":
		p.top += step
	case "home", "g":
		p.top = 0
	case "end", "G":
		p.top = p.total
	default:
		return false
	}
	p.clamp()
	return true
}

func (p *page) clamp() { p.top = max(0, min(p.top, p.total-p.height)) }

func (p *page) View(width, height int) string {
	out := []string{""}
	if p.Typing() {
		out = append(out, "   "+styleAccent.Render(p.opts.Field)+"  "+p.input.View(), "")
	}
	if !p.have {
		return strings.Join(append(out, "   "+styleDim.Render("смотрю")), "\n")
	}
	inner := min(width-6, 100)
	var foot []string
	if !p.Typing() {
		var caps []CardAction
		for _, a := range p.data.Actions {
			if a.Key != "enter" && !a.Hidden && !a.Rare {
				caps = append(caps, CardAction{Key: a.Key, Label: a.Label})
			}
		}
		if len(caps) > 0 {
			foot = append([]string{styleLine.Render(strings.Repeat("\u2500", inner))}, Card{Actions: caps}.actionLines(inner)...)
		}
	}
	lines := p.data.Lines(inner)
	p.total = len(lines)
	room := max(1, height-len(out)-len(foot))
	p.height = room
	if p.total > room {
		p.height = max(1, room-1)
	}
	p.clamp()
	end := min(p.total, p.top+p.height)
	for _, l := range lines[p.top:end] {
		out = append(out, "   "+l)
	}
	if p.total > room {
		var more []string
		if p.top > 0 {
			more = append(more, symUp+" еще "+itoa(p.top)+" выше")
		}
		if n := p.total - end; n > 0 {
			more = append(more, symDown+" еще "+itoa(n)+" ниже")
		}
		out = append(out, "   "+styleDim.Render(strings.Join(more, "   ")))
	}
	for len(out) < height-len(foot) {
		out = append(out, "")
	}
	for _, l := range foot {
		out = append(out, "   "+l)
	}
	return strings.Join(out, "\n")
}

// PageText: абзац страницы - переносится по ширине, продолжение с отступом indent.
func PageText(text string, width, indent int) []string {
	lines := ui.Wrap(text, max(10, width-indent))
	for i := range lines {
		lines[i] = strings.Repeat(" ", indent) + lines[i]
	}
	return lines
}

// PageHead: заголовок части страницы.
func PageHead(text string) string { return styleHead.Render(strings.ToUpper(text)) }

// PageFact: подпись и значение колонками, длинное значение переносится под себя.
func PageFact(label, value string, width int) []string {
	return Card{}.fact(Fact{Label: label, Value: value}, width)
}
