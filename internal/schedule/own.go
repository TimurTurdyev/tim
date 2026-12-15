package schedule

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strings"
	"time"

	"github.com/TimurTurdyev/tim/internal/cache"
	"github.com/TimurTurdyev/tim/internal/paths"
	"github.com/TimurTurdyev/tim/internal/runner"
)

// noService: код launchctl print, когда такой службы нет.
const noService = 113

var (
	// settle: сколько ждать между попытками, пока система забывает прежнее задание.
	settle = time.Second

	timeOfDay = regexp.MustCompile(`^([01][0-9]|2[0-3]):[0-5][0-9]$`)
)

// Own: ежедневное задание пользователя, которое tim ставит, меняет и убирает целиком или никак, а чужое под тем же именем
// не трогает. Свое узнается по содержанию: программа tim, аргументы Tail и за ними отпечаток самого задания.
type Own struct {
	Label, Unit string
	Tail        []string
}

// Status: что есть на самом деле. Файл и регистрация в системе - разные вещи: расходятся после сбоя или правки руками.
type Status struct {
	Files   []string `json:"files"`
	Exists  bool     `json:"exists"`
	Loaded  bool     `json:"loaded"`
	At      string   `json:"at,omitempty"`      // местное время
	Program string   `json:"program,omitempty"` // какой tim запускается
	Foreign string   `json:"foreign,omitempty"` // почему это задание не наше
	Stale   bool     `json:"stale,omitempty"`   // система держит не то, что в файле: At и Program не подтверждены

	Env map[string]string `json:"-"` // окружение задания
	old [][]byte          // прежние файлы, nil - файла не было
}

// registered: что под этим именем держит сама система.
type registered struct {
	on   bool
	path string
	args []string
}

// Hold: замок на все ежедневные задания сайтов: два tim не поставят их одновременно.
func Hold() (func(), error) {
	if runner.DryRun {
		return func() {}, nil
	}
	return cache.Hold(paths.State("schedule"))
}

// Standing: задание стоит - есть файл или система его помнит.
func Standing(label, unit string) bool {
	if Installed(label, unit, false) {
		return true
	}
	reg, err := Own{Label: label, Unit: unit}.registered()
	return err == nil && reg.on
}

// Code: отпечаток задания, чтобы под замком узнать, то ли это, что видел человек.
func (s Status) Code() string {
	sum := sha256.Sum256(fmt.Appendf(nil, "%v %v %q %q", s.Exists, s.Loaded, fmt.Sprint(s.Foreign, s.Stale), s.old))
	return hex.EncodeToString(sum[:])
}

// ParseDaily: время вида 09:30, без пропущенных нулей и хвостов.
func ParseDaily(s string) (hour, minute int, err error) {
	if !timeOfDay.MatchString(s) {
		return 0, 0, fmt.Errorf("время нужно вида 09:30, а не %q", s)
	}
	return ParseAt(s)
}

func (o Own) files() []string {
	if runtime.GOOS == "darwin" {
		return []string{PlistPath(o.Label, false)}
	}
	return []string{filepath.Join(systemdDir(false), o.Unit+".service"), filepath.Join(systemdDir(false), o.Unit+".timer")}
}

func (o Own) Status() (Status, error) {
	s := Status{Files: o.files()}
	if os.Geteuid() == 0 {
		return s, errors.New("расписание ставится для пользователя: запусти tim без sudo")
	}
	for _, f := range s.Files {
		info, err := os.Lstat(f)
		switch {
		case errors.Is(err, os.ErrNotExist):
			s.old = append(s.old, nil)
			continue
		case err != nil:
			return s, err
		case !info.Mode().IsRegular():
			s.Exists, s.Foreign = true, paths.Show(f)+" - не обычный файл"
			s.old = append(s.old, nil)
			continue
		}
		data, err := os.ReadFile(f)
		if err != nil {
			return s, err
		}
		s.Exists = true
		s.old = append(s.old, data)
	}
	var job written
	if s.Exists && s.Foreign == "" {
		var ok bool
		if job, ok = o.mine(s.old); ok {
			s.Program, s.At, s.Env = job.program, job.at, job.env
		} else {
			s.Foreign = paths.Show(s.Files[0]) + " поставил не tim или его правили руками"
		}
	}
	reg, err := o.registered()
	if s.Loaded = reg.on; reg.on && s.Foreign == "" {
		if s.Foreign = o.stranger(reg, s); s.Foreign == "" {
			s.Stale = reg.args[len(o.Tail)+1] != job.stamp
		}
	}
	return s, err
}

// stranger: почему задание в системе нельзя считать своим. Одного имени мало: под ним могли загрузить что угодно.
func (o Own) stranger(reg registered, s Status) string {
	switch {
	case reg.path != "" && !slices.Contains(s.Files, reg.path):
		return "система запускает под этим именем другой файл: " + paths.Show(reg.path)
	case !s.Exists:
		return "система помнит задание " + o.Label + ", а его файла нет, и чье оно, не узнать"
	case reg.path == "", len(reg.args) != len(o.Tail)+2, !slices.Equal(reg.args[:len(o.Tail)+1], append([]string{s.Program}, o.Tail...)), !oneStamp.MatchString(reg.args[len(o.Tail)+1]):
		return "система запускает под этим именем не то, что записано в " + paths.Show(s.Files[0])
	}
	return ""
}

// Set ставит задание или меняет его. agree решает под замком по свежему состоянию. Не вышло - прежнее возвращается,
// а ошибка говорит, вернулось ли.
func (o Own) Set(job Job, agree func(Status) error) error {
	release, was, err := o.begin(agree)
	if err != nil {
		return err
	}
	defer release()
	if job.Log != "" && !runner.DryRun {
		if err := os.MkdirAll(filepath.Dir(job.Log), 0o700); err != nil {
			return err
		}
	}
	if err := o.write(o.render(job)); err != nil {
		return o.undo(was, false, err)
	}
	if was.Loaded {
		if err := o.unload(); err != nil {
			return o.undo(was, false, err)
		}
	}
	if err := o.load(); err != nil {
		return o.undo(was, true, err)
	}
	return nil
}

// Drop убирает задание: сначала из системы, потом файл.
func (o Own) Drop(agree func(Status) error) error {
	release, was, err := o.begin(agree)
	if err != nil {
		return err
	}
	defer release()
	if was.Loaded {
		if err := o.unload(); err != nil {
			return o.undo(was, false, err)
		}
	}
	if err := o.write(make([][]byte, len(was.Files))); err != nil {
		return o.undo(was, false, err)
	}
	return nil
}

func (o Own) begin(agree func(Status) error) (func(), Status, error) {
	release, err := Hold()
	if err != nil {
		return nil, Status{}, err
	}
	was, err := o.Status()
	if err == nil && was.Foreign != "" {
		err = errors.New(was.Foreign + ". tim такое задание не трогает")
	}
	if err == nil && agree != nil {
		err = agree(was)
	}
	if err != nil {
		release()
		return nil, was, err
	}
	return release, was, nil
}

// undo возвращает прежние файлы и прежнюю регистрацию. asked: систему уже просили взять новое задание, и только тогда
// его надо выгрузить: иначе там прежнее.
func (o Own) undo(was Status, asked bool, err error) error {
	if runner.DryRun {
		return err
	}
	var back error
	if asked {
		reg, e := o.registered()
		if back = e; reg.on {
			now, e := o.Status()
			if back = errors.Join(back, e); now.Foreign != "" {
				back = errors.Join(back, errors.New(now.Foreign))
			} else {
				back = errors.Join(back, o.unload())
			}
		}
	}
	back = errors.Join(back, o.restore(was.old))
	if was.Loaded && back == nil {
		if reg, e := o.registered(); e != nil {
			back = e
		} else if !reg.on {
			back = o.load()
		}
	}
	if back != nil {
		return fmt.Errorf("%w. Вернуть как было тоже не вышло: %w. Проверь %s", err, back, paths.Show(was.Files[0]))
	}
	return fmt.Errorf("%w. Все осталось как было", err)
}

// restore трогает только то, что успело поменяться: куда не вышло записать, туда не вышло бы и вернуть.
func (o Own) restore(old [][]byte) error {
	for i, f := range o.files() {
		now, err := os.ReadFile(f)
		switch {
		case old[i] == nil && errors.Is(err, os.ErrNotExist), old[i] != nil && err == nil && bytes.Equal(now, old[i]):
		case old[i] == nil:
			if err := os.Remove(f); err != nil {
				return err
			}
		default:
			if err := runner.WriteAtomic(f, old[i], 0o600); err != nil {
				return err
			}
		}
	}
	return nil
}

// write кладет файлы задания, nil - файла быть не должно.
func (o Own) write(data [][]byte) error {
	for i, f := range o.files() {
		switch {
		case runner.DryRun && data[i] == nil:
			runner.Note("убрать " + f)
		case runner.DryRun:
			runner.Note("записать " + f)
		case data[i] == nil:
			if err := os.Remove(f); err != nil && !errors.Is(err, os.ErrNotExist) {
				return err
			}
		default:
			if err := runner.WriteAtomic(f, data[i], 0o600); err != nil {
				return err
			}
		}
	}
	return nil
}

// render: файлы задания. Последним аргументом идет отпечаток всего остального, время и окружение в него входят.
func (o Own) render(job Job) [][]byte { return job.files(stampOf(job.files(noStamp))) }

func (j Job) files(stamp string) [][]byte {
	j.Args = append(slices.Clone(j.Args), stamp)
	if runtime.GOOS == "darwin" {
		return [][]byte{[]byte(j.Plist())}
	}
	service, timer := j.Systemd()
	return [][]byte{[]byte(service), []byte(timer)}
}

// registered: знает ли задание система, из какого файла и что запускает.
func (o Own) registered() (registered, error) {
	var reg registered
	if runtime.GOOS == "darwin" {
		out, err := runner.Output("launchctl", "print", launchdDomain(false)+"/"+o.Label)
		if err == nil {
			return readPrint(out), nil
		}
		var code interface{ ExitCode() int }
		if errors.As(err, &code) && code.ExitCode() == noService || strings.Contains(err.Error(), "Could not find service") {
			return reg, nil
		}
		return reg, fmt.Errorf("launchd не сказал, стоит ли задание: %w", err)
	}
	out, err := runner.Output("systemctl", "--user", "show", o.Unit+".timer", "-p", "ActiveState", "-p", "FragmentPath")
	if err != nil {
		return reg, fmt.Errorf("systemd не сказал, стоит ли задание: %w", err)
	}
	for l := range strings.Lines(out) {
		switch k, v, _ := strings.Cut(strings.TrimSpace(l), "="); k {
		case "ActiveState":
			reg.on = v == "active"
		case "FragmentPath":
			reg.path = v
		}
	}
	if !reg.on {
		return reg, nil
	}
	out, err = runner.Output("systemctl", "--user", "show", o.Unit+".service", "-p", "ExecStart")
	if m := unitArgs.FindStringSubmatch(out); m != nil {
		reg.args = splitArgs(m[1], len(o.Tail)+1)
	}
	return reg, err
}

// readPrint: путь и аргументы из launchctl print, аргументы - по одному в строке.
func readPrint(out string) registered {
	reg, inside := registered{on: true}, false
	for l := range strings.Lines(out) {
		l = strings.TrimSpace(l)
		p, ok := strings.CutPrefix(l, "path = ")
		switch {
		case inside && l == "}":
			inside = false
		case inside:
			reg.args = append(reg.args, l)
		case l == "arguments = {" && reg.args == nil:
			inside = true
		case ok && reg.path == "":
			reg.path = p
		}
	}
	return reg
}

func (o Own) load() error {
	if runtime.GOOS != "darwin" {
		if _, err := runner.Quiet("systemctl", "--user", "daemon-reload"); err != nil {
			return err
		}
		_, err := runner.Quiet("systemctl", "--user", "enable", "--now", o.Unit+".timer")
		return err
	}
	var err error
	for i := range 3 {
		if i > 0 {
			time.Sleep(settle)
		}
		if _, err = runner.Quiet("launchctl", "bootstrap", launchdDomain(false), o.files()[0]); err == nil {
			break
		}
	}
	if err != nil || runner.DryRun {
		return err
	}
	if reg, err := o.registered(); err != nil || !reg.on {
		return errors.Join(errors.New("launchd принял задание, но не показывает его"), err)
	}
	return nil
}

func (o Own) unload() error {
	if runtime.GOOS != "darwin" {
		_, err := runner.Quiet("systemctl", "--user", "disable", "--now", o.Unit+".timer")
		return err
	}
	_, err := runner.Quiet("launchctl", "bootout", launchdDomain(false)+"/"+o.Label)
	if err != nil || runner.DryRun {
		return err
	}
	for range 40 {
		if reg, err := o.registered(); err != nil || !reg.on {
			return err
		}
		time.Sleep(settle / 4)
	}
	return errors.New("launchd не выгрузил прежнее задание")
}
