package main

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/TimurTurdyev/tim/cmd"
	"github.com/TimurTurdyev/tim/internal/paths"
	"github.com/TimurTurdyev/tim/internal/runner"
	"github.com/TimurTurdyev/tim/internal/ui"
)

const (
	runLimit = 15 * time.Minute
	runsKept = 12
	runWord  = "report" // tim-desktop report <команда>: выполнить и отдать итог, окна не открывать
)

// Как окно поступает с командой.
const (
	runNow      = iota // только читает
	runAsk             // может что-то изменить
	runTerminal        // без терминала не работает или идет слишком долго
	runManual          // только из своего раздела
)

// reader: команда, которая ничего не меняет, и то, с чем ее можно выполнить без вопроса.
type reader struct {
	Name  string `json:"name"`
	Hint  string `json:"hint"`
	Arg   string `json:"arg,omitempty"` // что вписать после имени; пусто - работает и так
	words *regexp.Regexp
	flags []string
}

var (
	hostRe = regexp.MustCompile(`^[\p{L}\d_-]+(\.[\p{L}\d_-]+)+(:\d+)?$`)
	nameRe = regexp.MustCompile(`^[\p{L}\d][\p{L}\d._@-]*$`)
	urlRe  = regexp.MustCompile(`^(https?://)?[\p{L}\d_-]+(\.[\p{L}\d_-]+)*(:\d+)?(/\S*)?$`)
	pageRe = regexp.MustCompile(`^[\p{L}\d][\p{L}\d._@-]*(/\S*)?$`)
	numRe  = regexp.MustCompile(`^\d+$`)
)

var readers = []reader{
	{"domain", "Домен целиком: записи, имена, адреса, сертификаты", "example.com", hostRe, []string{"--fast", "--own", "--fresh", "--no-neighbors", "--twins"}},
	{"mail", "Почта домена: MX, SPF, DKIM, DMARC", "example.com", hostRe, []string{"--all"}},
	{"audit", "Аудит сайта снаружи: файлы, заголовки, куки", "example.com", hostRe, []string{"--gentle"}},
	{"site", "Что за сайт: IP, регистрация, сертификат, CMS", "example.com", hostRe, nil},
	{"why", "Почему сайт или страница не открывается", "example.com", pageRe, []string{"--past", "--server"}},
	{"cert", "TLS-сертификат", "example.com", hostRe, nil},
	{"dns", "Записи DNS", "example.com", hostRe, nil},
	{"http", "Сколько отвечает сайт по фазам", "https://example.com", urlRe, []string{"-L", "--location", "--all-headers"}},
	{"server", "Состояние сервера по ssh", "алиас", nameRe, []string{"--attacks", "--traffic", "--deep"}},
	{"port", "Кто держит порт", "8080", numRe, nil},
	{"ip", "Внешний IP или чей это адрес", "", regexp.MustCompile(`^[\da-fA-F.:]+$`), nil},
	{"top", "Кто занял память и процессор", "", regexp.MustCompile(`^(app|project)$`), []string{"--cpu", "--by"}},
	{"vpn", "Туннели, подключения и куда идет трафик", "", nil, nil},
	{"net", "Проверка сети по шагам", "", regexp.MustCompile(`^check$`), nil},
	{"hw", "Железо и его загрузка", "", nil, nil},
	{"status", "Сводка по машине", "", nil, []string{"--all", "--full"}},
	{"stats", "История машины и когда кончится диск", "", nil, []string{"--month"}},
	{"doctor", "Проверка окружения", "", nil, nil},
}

var terminalCmds = []string{"ssh", "ui", "watch", "hook", "disk", "tunnel", "init", "expose", "notify"}

// judgeLine: команда словами и как с ней поступить. Незнакомое считается меняющим.
func judgeLine(line string) ([]string, int) {
	args := strings.Fields(line)
	for i, a := range args { // в кавычках адрес с "?" приходит из готовой команды
		if len(a) > 2 && a[0] == '\'' && strings.IndexByte(a[1:], '\'') == len(a)-2 {
			args[i] = a[1 : len(a)-1]
		}
	}
	if len(args) > 0 && args[0] == "tim" {
		args = args[1:]
	}
	if len(args) == 0 || slices.Contains(terminalCmds, args[0]) {
		return args, runTerminal
	}
	if n := slices.IndexFunc(args, func(a string) bool { return !strings.HasPrefix(a, "-") }); n >= 0 && args[n] == "request" {
		return args, runManual
	}
	i := slices.IndexFunc(readers, func(r reader) bool { return r.Name == args[0] })
	if i < 0 {
		return args, runAsk
	}
	for _, a := range args[1:] {
		known := slices.Contains(readers[i].flags, a)
		if !strings.HasPrefix(a, "-") {
			known = readers[i].words != nil && readers[i].words.MatchString(a)
		}
		if !known {
			return args, runAsk
		}
	}
	return args, runNow
}

// run: разбор в окне. Итог страница берет отдельно, когда он открыт: отчет бывает большим.
type run struct {
	Line    string `json:"line"`
	Busy    bool   `json:"busy"`
	Started int64  `json:"started"`
	At      int64  `json:"at"`    // когда пришел итог, 0 - еще не было
	Ended   int64  `json:"ended"` // когда закончился, в том числе неудачей
	Error   string `json:"error,omitempty"`
	// Told: что этот запуск сказал карточкам; у идущего - о ком он спрашивает.
	Told []told `json:"told"`

	result cmd.Result
	stop   context.CancelFunc
}

// runHere выполняет читающую команду, страницу не меняет: итог покажет та, что открыта.
func (a *desk) runHere(line string) {
	if args, how := judgeLine(line); how == runNow {
		a.runArgs(args, false)
	}
}

// runLine выполняет команду и открывает ее страницу. sure - человек видел команду и согласился.
func (a *desk) runLine(line string, sure bool) {
	args, how := judgeLine(line)
	line = strings.Join(args, " ")
	switch {
	case line == "disk":
		a.call("open", "disk")
		return
	case strings.HasPrefix(line, "self-update") && strings.Contains(line, "--copies"): // закрыла бы окно, из которого запущена
		a.say("Лишние копии окна видны в разделе \"Сейчас\", кнопка там же")
		return
	case how == runTerminal:
		text := "Этой команде нужен терминал, она скопирована: tim "
		if a.tools.copy("tim "+line) != nil {
			text = "Этой команде нужен терминал: tim "
		}
		a.say(text + line)
		return
	case how == runManual:
		a.say("Запросы отсюда не отправляются: открой раздел \"Запросы\"")
		return
	case how == runAsk && !sure:
		a.call("askRun", line)
		return
	}
	a.call("open", "run:"+line)
	a.runArgs(args, how == runAsk)
}

// runArgs выполняет команду, если она еще не идет; changes - она может что-то изменить.
func (a *desk) runArgs(args []string, changes bool) {
	line := strings.Join(args, " ")
	ctx, stop := context.WithCancel(context.Background())
	defer stop()
	var r *run
	a.change(func(v *view) {
		i := slices.IndexFunc(v.Runs, func(o *run) bool { return o.Line == line })
		switch {
		case i < 0:
			r = &run{Line: line}
		case v.Runs[i].Busy:
			return
		default:
			r = v.Runs[i]
			v.Runs = slices.Delete(v.Runs, i, i+1)
		}
		r.Busy, r.Started, r.stop, r.Told = true, now(), stop, nil
		if !changes {
			r.Told = asks(v, args)
		}
		v.Runs = append([]*run{r}, v.Runs...)
		for i := len(v.Runs) - 1; i > 0 && len(v.Runs) > runsKept; i-- {
			if !v.Runs[i].Busy {
				v.Runs = slices.Delete(v.Runs, i, i+1)
			}
		}
	})
	if r == nil {
		return
	}
	asked := time.Now()
	res, err := execute(ctx, args, changes)
	var kept []told
	if !changes {
		kept = a.keep(args, asked, res, err)
	}
	a.change(func(*view) {
		r.Busy, r.Error, r.stop, r.Told, r.Ended = false, res.Error, nil, kept, now()
		switch {
		case errors.Is(err, context.Canceled):
			r.Error = "Остановлено"
		case err != nil:
			r.Error = err.Error()
		case res.Report != nil || res.Text != "" || res.Error == "":
			r.result, r.At = res, now()
		}
	})
}

// ready: готовый ответ вместо команды, только в проверочной сборке.
var ready func(ctx context.Context, args []string) (cmd.Result, bool, error)

// execute: читающую команду выполняет сама программа окна отдельным процессом, меняющую - установленный tim:
// службы запоминают путь к программе, и путь окна им не годится.
func execute(ctx context.Context, args []string, changes bool) (cmd.Result, error) {
	var res cmd.Result
	if ready != nil {
		if res, ok, err := ready(ctx, args); ok {
			return res, err
		}
	}
	if changes {
		tim, err := exec.LookPath("tim")
		if err != nil {
			return res, errors.New("tim не найден в PATH: такие команды окно выполняет через него")
		}
		out, err := runner.CaptureUntil(ctx, runLimit, paths.Home(), []string{"NO_COLOR=1"}, tim, append(args, "--yes")...)
		res.Text = strings.TrimSpace(ui.StripANSI(out))
		return res, err
	}
	self, err := os.Executable()
	if err != nil {
		return res, err
	}
	out, err := runner.CaptureUntil(ctx, runLimit, paths.Home(), nil, self, append([]string{runWord}, args...)...)
	if err != nil {
		return res, err
	}
	return res, json.Unmarshal([]byte(out), &res)
}

func (a *desk) stopRun(line string) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if i := slices.IndexFunc(a.view.Runs, func(r *run) bool { return r.Line == line }); i >= 0 && a.view.Runs[i].stop != nil {
		a.view.Runs[i].stop()
	}
}
