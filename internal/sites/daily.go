package sites

import (
	"cmp"
	"crypto/sha256"
	"encoding/hex"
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
	On       bool     `json:"on"` // и файл на месте, и система его запускает
	Sites    int      `json:"sites"`
	Odd      int      `json:"odd,omitempty"`      // записи списка, которые не проверяются
	Names    []string `json:"names"`              // список нашего конфига, даже когда задание живет по другому
	Conflict string   `json:"conflict,omitempty"` // почему включить нельзя
	Other    string   `json:"other,omitempty"`    // задание стоит, но живет по другому конфигу
	Config   string   `json:"config"`             // наш конфиг
	File     string   `json:"file"`               // файл задания, как его показать
	Code     string   `json:"code"`               // что видел человек: задание, конфиг и список
	Log      string   `json:"log"`
	Error    string   `json:"error,omitempty"` // состояние узнать не удалось
}

// DailyState ничего не меняет и в сеть не ходит.
func DailyState() Daily {
	s, err := dailyJob.Status()
	return dailyOf(s, err)
}

func dailyOf(s schedule.Status, err error) Daily {
	d := Daily{Status: s, On: s.Exists && s.Loaded && s.Foreign == "" && !s.Stale, Log: dailyLog(), Conflict: s.Foreign, Config: paths.Show(config.Place().Path), File: paths.Show(s.Files[0])}
	if err != nil {
		d.Error = err.Error()
	}
	var hosts []string
	if cfg, err := config.Load(); err != nil {
		d.Error = "список сайтов не прочитан: " + err.Error()
	} else {
		hosts, d.Odd = Hosts(cfg), len(OddOnes(cfg))
	}
	env, err := dailyEnv()
	if err != nil {
		d.Error = err.Error()
	}
	d.Sites, d.Names = len(hosts), hosts
	if s.Stale {
		d.Sites = 0
	}
	if s.Exists && s.Foreign == "" && (s.Env["TIM_CONFIG"] != env["TIM_CONFIG"] || s.Env["TIM_STATE_DIR"] != env["TIM_STATE_DIR"]) {
		d.Other, d.Sites = paths.Show(s.Env["TIM_CONFIG"]), 0
		if s.Env["TIM_CONFIG"] == env["TIM_CONFIG"] || d.Other == "" {
			d.Other = "свое место для ответов, " + paths.Show(cmp.Or(s.Env["TIM_STATE_DIR"], "не указано"))
		}
	}
	round := schedule.Standing(checkLabel, checkUnit)
	if d.Conflict == "" && round {
		d.Conflict = "уже стоит обход tim check: он каждый день проверяет эти же сайты, а еще смотрит снаружи и шлет итог в чаты из [notify]. Убрать его - tim check uninstall"
	}
	sum := sha256.Sum256(fmt.Appendf(nil, "%s %q %q %q %v", s.Code(), env["TIM_CONFIG"], env["TIM_STATE_DIR"], hosts, round))
	d.Code = hex.EncodeToString(sum[:])
	return d
}

// dailyEnv: окружение задания. Пути абсолютные: у launchd и systemd своя рабочая папка.
func dailyEnv() (map[string]string, error) {
	state, err := filepath.Abs(paths.State())
	return map[string]string{"PATH": dailyPath, "TIM_NO_INPUT": "1", "TIM_CONFIG": config.Place().Path, "TIM_STATE_DIR": state}, err
}

func dailyLog() string { return paths.State("sites-daily.log") }

// DailyOn ставит проверку на местное время at или меняет время. program - установленный tim, code - отпечаток
// состояния, которое видел человек.
func DailyOn(program, at, code string) error {
	h, m, err := schedule.ParseDaily(at)
	if err != nil {
		return err
	}
	if !filepath.IsAbs(program) || filepath.Base(program) != "tim" {
		return fmt.Errorf("не похоже на установленный tim: %s", program)
	}
	env, err := dailyEnv()
	if err != nil {
		return err
	}
	job := schedule.Job{Label: dailyJob.Label, Args: append([]string{program}, dailyJob.Tail...), Hour: h, Minute: m, Env: env,
		Log: filepath.Join(env["TIM_STATE_DIR"], filepath.Base(dailyLog()))}
	return dailyJob.Set(job, func(s schedule.Status) error {
		d := dailyOf(s, nil)
		if d.Error != "" || d.Conflict != "" {
			return errors.New(cmp.Or(d.Error, d.Conflict))
		}
		return d.seen(code)
	})
}

// DailyOff убирает только свое задание. Обход tim check рядом с ним этому не мешает.
func DailyOff(code string) error {
	return dailyJob.Drop(func(s schedule.Status) error { return dailyOf(s, nil).seen(code) })
}

func (d Daily) seen(code string) error {
	if d.Code != code {
		return errors.New("расписание или список сайтов изменились, пока ты смотрел. Проверь и повтори")
	}
	return nil
}

// withoutDaily: пока стоит ежедневная проверка сайтов, обход не ставится - сайты проверялись бы дважды. do идет под
// общим замком. У root свои задания, проверка сайтов бывает только у пользователя.
func withoutDaily(do func() error) error {
	release, err := schedule.Hold()
	if err != nil {
		return err
	}
	defer release()
	if os.Geteuid() != 0 && schedule.Standing(dailyJob.Label, dailyJob.Unit) {
		return ui.Errorf("уже стоит ежедневная проверка сайтов, обход проверял бы их второй раз. Убрать ее - tim site daily off")
	}
	return do()
}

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
	if runner.DryRun {
		runner.Note("проверить сайты из " + config.Place().Name + ", записать ответы и показать уведомление, если стало хуже")
		return nil
	}
	since := time.Now()
	ui.Println(since.Format("2006-01-02 15:04"))
	cfg, err := config.Load()
	if err != nil {
		schedule.Notify("Сайты не проверены", "Список сайтов не прочитан, проверь "+config.Place().Name)
		return ui.Errorf("список сайтов не прочитан: %v", err)
	}
	tellOdd(cfg)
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
	case d.On && d.Other != "":
		ui.Println(ui.Warn("каждый день в " + d.At + ", но не по этому конфигу: " + d.Other))
	case d.On:
		ui.Println(ui.OK("каждый день в "+d.At) + ", " + ui.Count(d.Sites, "сайт", "сайта", "сайтов"))
		ui.Println(ui.Dim("запускает " + paths.Show(d.Program) + ", журнал " + paths.Show(d.Log)))
		if _, err := os.Stat(d.Program); err != nil {
			ui.Println(ui.Warn("этой программы на месте нет: tim site daily on --at " + d.At))
		}
	case d.Stale:
		ui.Println(ui.Warn("система держит не то задание, что в файле: время и список не подтвердить") + ui.Dim("  tim site daily on --at 09:30 или off"))
	case d.Exists && d.Foreign == "":
		ui.Println(ui.Warn("файл задания есть, но система его не запускает") + ui.Dim("  tim site daily on --at "+d.At+" или off"))
	case d.Foreign != "":
	default:
		ui.Println("ежедневная проверка выключена" + ui.Dim("  включить: tim site daily on --at 09:30"))
	}
	if d.Conflict != "" {
		ui.Println(ui.Warn(d.Conflict))
	}
}
