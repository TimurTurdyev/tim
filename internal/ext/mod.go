package ext

import (
	"bufio"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/TimurTurdyev/tim/internal/runner"
	"github.com/TimurTurdyev/tim/internal/ui"
	"github.com/TimurTurdyev/tim/internal/view"
	"github.com/TimurTurdyev/tim/report"
)

const (
	modLimit = 20 * time.Second
	modEvery = time.Minute
	modFast  = 5 * time.Second // чаще мод не запускается, что бы ни стояло в every
	modHead  = 6               // строка настроек - среди первых строк файла
)

// modExample: рабочий мод, с которого начинают свой.
const modExample = `#!/bin/sh
# tim: title="%s" every=10m icon=box
# В stdout - отчет в JSON, формат: tim render --help. Больше ничего не печатать.
used=$(df -kP "$HOME" | awk 'NR==2 {print $3*1024}')
free=$(df -kP "$HOME" | awk 'NR==2 {print $4*1024}')
cat <<JSON
{
  "title": "%s",
  "verdict": {"level": "ok", "text": "пример"},
  "blocks": [
    {"table": {
      "columns": [{"title": "место", "style": "key"}, {"title": "занято", "kind": "bytes"}, {"title": "свободно", "kind": "bytes"}],
      "rows": [["Домашняя папка", $used, $free]]
    }},
    {"next": [{"text": "Куда ушло место", "command": "tim disk"}]}
  ]
}
JSON
`

var (
	settingsRe = regexp.MustCompile(`^\s*(?:#|//|--|;)\s*tim:\s*(.*)$`)
	settingRe  = regexp.MustCompile(`([a-z]+)=(?:"([^"]*)"|(\S*))`)
)

// Mod: своя команда, чей файл начинается строкой "# tim: title=... every=... icon=...". Она печатает отчет
// в JSON, а рисуют его tim в терминале и окно tim.
type Mod struct {
	Command
	Title, Icon string
	Every       time.Duration
	Changed     time.Time
	Problem     string // что не так в строке настроек; мод при этом работает
}

// Mods: моды из папки своих команд; PATH не обходится - окно спрашивает список каждые пару секунд.
func Mods() []Mod {
	entries, _ := os.ReadDir(Dir())
	var out []Mod
	for _, e := range entries {
		name := nameRe.FindStringSubmatch(e.Name())
		if path := filepath.Join(Dir(), e.Name()); name != nil && executable(path) {
			if m, ok := readMod(Command{Name: name[1], Path: path}); ok {
				out = append(out, m)
			}
		}
	}
	return out
}

func readMod(c Command) (Mod, bool) {
	f, err := os.Open(c.Path)
	if err != nil {
		return Mod{}, false
	}
	defer func() { _ = f.Close() }()
	lines := bufio.NewScanner(f)
	for range modHead {
		if !lines.Scan() {
			break
		}
		if s := settingsRe.FindStringSubmatch(lines.Text()); s != nil {
			m := parseMod(c, s[1])
			if st, err := f.Stat(); err == nil {
				m.Changed = st.ModTime()
			}
			return m, true
		}
	}
	return Mod{}, false
}

func parseMod(c Command, settings string) Mod {
	m := Mod{Command: c, Title: c.Name, Every: modEvery}
	for _, s := range settingRe.FindAllStringSubmatch(settings, -1) {
		value := s[2] + s[3]
		switch s[1] {
		case "title":
			m.Title = value
		case "icon":
			m.Icon = value
		case "every":
			d, err := time.ParseDuration(value)
			if err != nil || d <= 0 {
				m.Problem = fmt.Sprintf("every=%s не понятно, пиши 30s, 10m или 6h", value)
				continue
			}
			m.Every = max(d, modFast)
		default:
			m.Problem = fmt.Sprintf("настройка %s неизвестна, есть title, every, icon", s[1])
		}
	}
	return m
}

// Load запускает мод: отчет разобранный и как он есть - второй получает окно.
func (m Mod) Load(args ...string) (report.Report, json.RawMessage, error) {
	// Мод запускается и сам, по расписанию: с этой меткой tim request из него ничего не отправит.
	env := append(environ(), "TIM_MOD=1")
	if runner.DryRun {
		env = append(env, "TIM_DRY_RUN=1")
	}
	out, err := runner.Capture(modLimit, filepath.Dir(m.Path), env, m.Path, args...)
	if err != nil {
		return report.Report{}, nil, err
	}
	r, err := report.Decode(strings.NewReader(out))
	if err == nil {
		err = checkTables(r)
	}
	if err != nil {
		return report.Report{}, nil, err
	}
	return r, json.RawMessage(out), nil
}

// checkTables: строка таблицы короче или длиннее шапки - ошибка автора, на экране она молча сдвинула бы ячейки.
func checkTables(r report.Report) error {
	for i, b := range r.Blocks {
		t, ok := b.(report.Table)
		if !ok {
			continue
		}
		if n := slices.IndexFunc(t.Rows, func(row []any) bool { return len(row) != len(t.Columns) }); n >= 0 {
			return fmt.Errorf("блок %d (table): в строке %d ячеек %d, а колонок %d", i+1, n+1, len(t.Rows[n]), len(t.Columns))
		}
	}
	return nil
}

func showMod(m Mod, args []string) error {
	asJSON := slices.Contains(args, "--json")
	args = slices.DeleteFunc(slices.Clone(args), func(a string) bool { return a == "--json" || a == "--dry-run" })
	r, _, err := m.Load(args...)
	if err != nil {
		return ui.Errorf("%s: %v", m.Name, err)
	}
	return view.Show(r, asJSON)
}

func newMod(name string) error {
	if !nameRe.MatchString("tim-" + name) {
		return ui.Errorf("имя мода - строчные латинские буквы, цифры и дефис: %s", name)
	}
	path := filepath.Join(Dir(), "tim-"+name)
	if _, err := os.Lstat(path); err == nil {
		return ui.Errorf("уже есть: %s", path)
	}
	if err := runner.WriteFile(path, fmt.Appendf(nil, modExample, name, name), 0o755); err != nil {
		return err
	}
	ui.Println(ui.Label(path) + ui.Dim("  проверить: tim mod check "+name))
	return nil
}

func checkMod(name string) error {
	c, ok := Lookup(name)
	if !ok {
		return ui.Errorf("нет исполняемого файла tim-%s в %s", name, Dir())
	}
	m, ok := readMod(c)
	if !ok {
		return ui.Errorf("%s: в первых строках нет настроек вида # tim: title=\"%s\" every=10m", c.Path, name)
	}
	if m.Problem != "" {
		return ui.Errorf("%s: %s", c.Path, m.Problem)
	}
	start := time.Now()
	r, _, err := m.Load()
	if err != nil {
		return ui.Errorf("%s: %v", c.Path, err)
	}
	view.Print(r)
	ui.Println(ui.Label("мод в порядке") + ui.Dim(fmt.Sprintf("  %d мс, обновляется раз в %s", time.Since(start).Milliseconds(), ui.Short(m.Every))))
	return nil
}

func modsReport() report.Report {
	t := report.Table{Columns: []report.Column{{Title: "МОД", Style: report.Key}, {Title: "НАЗВАНИЕ"},
		{Title: "РАЗ В", Kind: report.Duration, Style: report.Muted}, {Title: "ФАЙЛ", Style: report.Muted}}}
	type row struct {
		Name  string `json:"name"`
		Title string `json:"title"`
		Every int    `json:"every_seconds"`
		Path  string `json:"path"`
	}
	data := []row{}
	for _, m := range Mods() {
		t.Rows = append(t.Rows, []any{m.Name, m.Title, m.Every, m.Path})
		data = append(data, row{m.Name, m.Title, int(m.Every.Seconds()), m.Path})
	}
	r := report.Report{Data: data, Blocks: []report.Block{t}}
	if len(data) == 0 {
		r.Blocks = []report.Block{report.Note("модов нет; первый: tim mod new <имя>")}
	}
	return r
}
