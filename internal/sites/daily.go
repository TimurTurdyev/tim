package sites

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/TimurTurdyev/tim/internal/config"
	"github.com/TimurTurdyev/tim/internal/health"
	"github.com/TimurTurdyev/tim/internal/history"
	"github.com/TimurTurdyev/tim/internal/level"
	"github.com/TimurTurdyev/tim/internal/paths"
	"github.com/TimurTurdyev/tim/internal/runner"
	"github.com/TimurTurdyev/tim/internal/schedule"
	"github.com/TimurTurdyev/tim/internal/ui"
)

// dailyPath: где искать программы у задания. Свое окружение launchd и systemd не дают, а терминал человека тут ни при чем.
const dailyPath = "/usr/local/bin:/opt/homebrew/bin:/usr/bin:/bin:/usr/sbin:/sbin"

var dailyJob = schedule.Own{Label: "dev.tim.sites", Unit: "tim-sites", Tail: []string{"site", "daily", "run"}}

// Daily: ежедневная проверка своих сайтов - что стоит на самом деле и что мешает.
type Daily struct {
	schedule.Status
	On       bool   `json:"on"` // и файл на месте, и система его запускает
	Sites    int    `json:"sites"`
	Conflict string `json:"conflict,omitempty"` // почему включить нельзя
	Log      string `json:"log"`
	Error    string `json:"error,omitempty"` // состояние узнать не удалось
}

// DailyState ничего не меняет и в сеть не ходит.
func DailyState() Daily {
	s, err := dailyJob.Status()
	d := Daily{Status: s, On: s.Exists && s.Loaded && s.Foreign == "", Log: dailyLog(), Conflict: s.Foreign}
	if err != nil {
		d.Error = err.Error()
	}
	if cfg, err := config.Load(); err != nil {
		d.Error = "список сайтов не прочитан: " + err.Error()
	} else {
		d.Sites = len(Hosts(cfg))
	}
	if d.Conflict == "" && !s.Exists && schedule.Installed(checkLabel, "tim-check", false) {
		d.Conflict = "уже стоит обход tim check: он каждый день проверяет эти же сайты, а еще смотрит снаружи и шлет итог в чаты из [notify]. Убрать его - tim check uninstall"
	}
	return d
}

func dailyLog() string { return paths.State("sites-daily.log") }

// DailyOn ставит проверку на местное время at или меняет время. program - установленный tim.
func DailyOn(program, at string) error {
	h, m, err := schedule.ParseDaily(at)
	if err != nil {
		return err
	}
	d := DailyState()
	if d.Error != "" {
		return errors.New(d.Error)
	}
	if d.Conflict != "" {
		return errors.New(d.Conflict)
	}
	if !filepath.IsAbs(program) || filepath.Base(program) != "tim" {
		return fmt.Errorf("не похоже на установленный tim: %s", program)
	}
	state, err := filepath.Abs(paths.State())
	if err != nil {
		return err
	}
	env := map[string]string{"PATH": dailyPath, "TIM_NO_INPUT": "1", "TIM_CONFIG": config.Place().Path, "TIM_STATE_DIR": state}
	return dailyJob.Set(schedule.Job{Label: dailyJob.Label, Args: append([]string{program}, dailyJob.Tail...), Hour: h, Minute: m,
		Env: env, Log: filepath.Join(state, filepath.Base(dailyLog()))})
}

func DailyOff() error { return dailyJob.Drop() }

// SelfProgram: этот tim тем путем, который переживет обновление: ссылка из PATH, если она ведет сюда же.
func SelfProgram() (string, error) {
	self, err := schedule.SelfPath()
	if err != nil {
		return "", err
	}
	if found, err := lookTim(); err == nil {
		if real, err := filepath.EvalSymlinks(found); err == nil && real == self {
			return found, nil
		}
	}
	return self, nil
}

// InstalledProgram: tim для задания, поставленного из окна. Справку спрашивают вместо самой команды: прежний tim принял
// бы ее слово за имя сайта.
func InstalledProgram() (string, error) {
	found, err := lookTim()
	if err != nil {
		return "", errors.New("команда tim не найдена, а проверку запускает она. Поставь tim и попробуй снова")
	}
	if out, err := runner.OutputWithin(10*time.Second, found, "site", "daily", "--help"); err != nil || !strings.Contains(out, "tim site daily") {
		return "", fmt.Errorf("%s старый и такой проверки не знает: обнови его", paths.Show(found))
	}
	return found, nil
}

func lookTim() (string, error) {
	found, err := runner.LookPath("tim")
	if err != nil {
		return "", err
	}
	return filepath.Abs(found)
}

// dailyRun: сама проверка по расписанию. Только сайты из списка и только уведомление на этой машине. Список не прочитан
// - запасного нет, об этом и уведомление.
func dailyRun() error {
	since := time.Now()
	ui.Println(since.Format("2006-01-02 15:04"))
	cfg, err := config.Load()
	if err != nil {
		schedule.Notify("Сайты не проверены", "Список сайтов не прочитан, проверь "+config.Place().Name)
		return ui.Errorf("список сайтов не прочитан: %v", err)
	}
	hosts := Hosts(cfg)
	if len(hosts) == 0 {
		ui.Println("сайтов в списке нет")
		return nil
	}
	before := map[string]health.Row{}
	for _, h := range hosts {
		before[h], _, _ = Last(h)
	}
	var mu sync.Mutex
	var fresh []string
	var lost error
	Each(hosts, since, history.Daily, func(h string, err error) {
		now, at, _ := Last(h)
		mu.Lock()
		defer mu.Unlock()
		lost = errors.Join(lost, err)
		// Ответ другой проверки, начатой позже, она и показала.
		if at.Before(since.Add(-time.Second)) || history.Removed(h, since) {
			return
		}
		fresh = append(fresh, worse(h, before[h], now)...)
	})
	slices.Sort(fresh)
	for _, l := range fresh {
		ui.Println(l)
	}
	ui.Println("проверено: " + ui.Count(len(hosts), "сайт", "сайта", "сайтов"))
	if len(fresh) > 0 {
		body := strings.Join(fresh[:min(3, len(fresh))], "\n")
		if more := len(fresh) - 3; more > 0 {
			body += fmt.Sprintf("\nи еще %d", more)
		}
		schedule.Notify("С сайтами что-то не так", body)
	}
	if lost != nil {
		return ui.Errorf("проверено, но не все записано: %v", lost)
	}
	return nil
}

// worse: что стало хуже с прошлой проверки. О прежней беде второй раз не напоминает.
func worse(host string, was, now health.Row) []string {
	var out []string
	for _, c := range now.Checks {
		if old := was.Get(c.Name); (c.Level == level.Bad || c.Level == level.Warn) && c.Level > old.Level {
			out = append(out, fmt.Sprintf("%s: %s, %s", host, c.Name, c.Text))
		}
	}
	return out
}

func printDaily(d Daily) {
	switch {
	case d.Error != "":
		ui.Println(ui.Warn(d.Error))
	case d.On:
		ui.Println(ui.OK("каждый день в "+d.At) + ", " + ui.Count(d.Sites, "сайт", "сайта", "сайтов"))
		ui.Println(ui.Dim("запускает " + paths.Show(d.Program) + ", журнал " + paths.Show(d.Log)))
		if _, err := os.Stat(d.Program); err != nil {
			ui.Println(ui.Warn("этой программы на месте нет: tim site daily on --at " + d.At))
		}
	case d.Exists && d.Foreign == "":
		ui.Println(ui.Warn("файл задания есть, но система его не запускает") + ui.Dim("  tim site daily on --at "+d.At+" или off"))
	case d.Loaded && d.Foreign == "":
		ui.Println(ui.Warn("система еще помнит задание, но его файла нет") + ui.Dim("  tim site daily off"))
	default:
		ui.Println("ежедневная проверка выключена" + ui.Dim("  включить: tim site daily on --at 09:30"))
	}
	if d.Conflict != "" {
		ui.Println(ui.Warn(d.Conflict))
	}
}
