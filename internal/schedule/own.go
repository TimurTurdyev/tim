package schedule

import (
	"bytes"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strconv"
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
	calendar  = regexp.MustCompile(`(?m)^OnCalendar=\*-\*-\* ([0-9]{2}:[0-9]{2}):00$`)
	execLine  = regexp.MustCompile(`(?m)^ExecStart="((?:[^"\\]|\\.)*)" (.*)$`)

	plistKeys = []string{"Label", "ProgramArguments", "StartCalendarInterval", "EnvironmentVariables", "StandardOutPath", "StandardErrorPath"}
	unitKeys  = []string{"Description", "Type", "Environment", "StandardOutput", "StandardError", "ExecStart", "OnCalendar", "Persistent", "WantedBy"}
)

// Own: ежедневное задание пользователя, которое tim ставит, меняет и убирает целиком или никак, а чужое под тем же именем
// не трогает. Свое узнается по содержанию: программа tim и аргументы Tail.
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

	old [][]byte // прежние файлы, nil - файла не было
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
	if s.Exists && s.Foreign == "" {
		var ok bool
		if s.Program, s.At, ok = o.mine(s.old); !ok {
			s.Foreign = paths.Show(s.Files[0]) + " поставил не tim или его правили руками"
		}
	}
	path, loaded, err := o.loaded()
	s.Loaded = loaded
	if loaded && path != "" && !slices.Contains(s.Files, path) {
		s.Foreign = "система запускает под этим именем другой файл: " + paths.Show(path)
	}
	return s, err
}

// Set ставит задание или меняет его. Не вышло - прежнее возвращается, а ошибка говорит, вернулось ли.
func (o Own) Set(job Job) error {
	release, was, err := o.begin()
	if err != nil {
		return err
	}
	defer release()
	next := o.render(job)
	if job.Log != "" && !runner.DryRun {
		if err := os.MkdirAll(filepath.Dir(job.Log), 0o700); err != nil {
			return err
		}
	}
	return o.commit(was, func() (bool, error) {
		if err := o.write(next); err != nil {
			return false, err
		}
		if was.Loaded {
			if err := o.unload(); err != nil {
				return false, err
			}
		}
		return true, o.load()
	})
}

// Drop убирает задание: сначала из системы, потом файл.
func (o Own) Drop() error {
	release, was, err := o.begin()
	if err != nil {
		return err
	}
	defer release()
	return o.commit(was, func() (bool, error) {
		if was.Loaded {
			if err := o.unload(); err != nil {
				return false, err
			}
		}
		return false, o.write(make([][]byte, len(was.Files)))
	})
}

func (o Own) begin() (func(), Status, error) {
	release, err := cache.Hold(paths.State("schedule"))
	if err != nil {
		return nil, Status{}, err
	}
	was, err := o.Status()
	if err == nil && was.Foreign != "" {
		err = errors.New(was.Foreign + ". tim такое задание не трогает")
	}
	if err != nil {
		release()
		return nil, was, err
	}
	return release, was, nil
}

// commit делает правку, а не вышло - возвращает прежние файлы и прежнюю регистрацию. do сообщает, просила ли она систему
// взять новое задание.
func (o Own) commit(was Status, do func() (asked bool, err error)) error {
	asked, err := do()
	if err == nil || runner.DryRun {
		return err
	}
	_, on, back := o.loaded()
	if on {
		// Прежнее задание, которое система и так не отпустила, выгружать незачем.
		if e := o.unload(); e != nil && (asked || !was.Loaded) {
			back = errors.Join(back, e)
		}
	}
	back = errors.Join(back, o.write(was.old))
	if was.Loaded {
		if _, on, e := o.loaded(); e != nil || !on {
			back = errors.Join(back, o.load())
		}
	}
	if back != nil {
		return fmt.Errorf("%w. Вернуть как было тоже не вышло: %w. Проверь %s", err, back, paths.Show(was.Files[0]))
	}
	return fmt.Errorf("%w. Все осталось как было", err)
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

func (o Own) render(job Job) [][]byte {
	if runtime.GOOS == "darwin" {
		return [][]byte{[]byte(job.Plist())}
	}
	service, timer := job.Systemd()
	return [][]byte{[]byte(service), []byte(timer)}
}

// loaded: знает ли задание система и из какого файла.
func (o Own) loaded() (path string, on bool, err error) {
	if runtime.GOOS == "darwin" {
		out, err := runner.Output("launchctl", "print", launchdDomain(false)+"/"+o.Label)
		if err == nil {
			for l := range strings.Lines(out) {
				if p, ok := strings.CutPrefix(strings.TrimSpace(l), "path = "); ok {
					return p, true, nil
				}
			}
			return "", true, nil
		}
		var code interface{ ExitCode() int }
		if errors.As(err, &code) && code.ExitCode() == noService || strings.Contains(err.Error(), "Could not find service") {
			return "", false, nil
		}
		return "", false, fmt.Errorf("launchd не сказал, стоит ли задание: %w", err)
	}
	out, err := runner.Output("systemctl", "--user", "show", o.Unit+".timer", "-p", "ActiveState", "-p", "FragmentPath")
	if err != nil {
		return "", false, fmt.Errorf("systemd не сказал, стоит ли задание: %w", err)
	}
	for l := range strings.Lines(out) {
		switch k, v, _ := strings.Cut(strings.TrimSpace(l), "="); k {
		case "ActiveState":
			on = v == "active"
		case "FragmentPath":
			path = v
		}
	}
	return path, on, nil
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
	if _, on, err := o.loaded(); err != nil || !on {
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
		if _, on, err := o.loaded(); err != nil || !on {
			return err
		}
		time.Sleep(settle / 4)
	}
	return errors.New("launchd не выгрузил прежнее задание")
}

// mine: наше ли это задание, что оно запускает и во сколько. Лишний ключ значит, что его правили руками.
func (o Own) mine(files [][]byte) (program, at string, ok bool) {
	if slices.ContainsFunc(files, func(b []byte) bool { return b == nil }) {
		return "", "", false
	}
	if runtime.GOOS == "darwin" {
		return o.minePlist(files[0])
	}
	return o.mineUnits(string(files[0]), string(files[1]))
}

func (o Own) minePlist(data []byte) (program, at string, ok bool) {
	p, err := readPlist(data)
	if err != nil {
		return "", "", false
	}
	for k := range p {
		if !slices.Contains(plistKeys, k) {
			return "", "", false
		}
	}
	args, _ := p["ProgramArguments"].([]any)
	when, _ := p["StartCalendarInterval"].(map[string]any)
	hour, ok1 := when["Hour"].(int)
	minute, ok2 := when["Minute"].(int)
	if p["Label"] != o.Label || !ok1 || !ok2 || len(when) != 2 || len(args) != len(o.Tail)+1 {
		return "", "", false
	}
	for i, a := range o.Tail {
		if args[i+1] != a {
			return "", "", false
		}
	}
	program, _ = args[0].(string)
	return program, fmt.Sprintf("%02d:%02d", hour, minute), filepath.IsAbs(program) && filepath.Base(program) == "tim"
}

func (o Own) mineUnits(service, timer string) (program, at string, ok bool) {
	for l := range strings.Lines(service + timer) {
		if k, _, pair := strings.Cut(strings.TrimSpace(l), "="); pair && !slices.Contains(unitKeys, k) {
			return "", "", false
		}
	}
	run, when := execLine.FindAllStringSubmatch(service, -1), calendar.FindAllStringSubmatch(timer, -1)
	if len(run) != 1 || len(when) != 1 || run[0][2] != `"`+strings.Join(o.Tail, `" "`)+`"` {
		return "", "", false
	}
	program = strings.NewReplacer("$$", "$", "%%", "%", `\"`, `"`, `\\`, `\`).Replace(run[0][1])
	return program, when[0][1], filepath.IsAbs(program) && filepath.Base(program) == "tim"
}

// readPlist: словарь XML-plist; виды значений - только те, что бывают в задании.
func readPlist(data []byte) (map[string]any, error) {
	d := xml.NewDecoder(bytes.NewReader(data))
	for {
		t, err := d.Token()
		if err != nil {
			return nil, err
		}
		if s, ok := t.(xml.StartElement); ok && s.Name.Local == "dict" {
			v, err := plistValue(d, s)
			out, _ := v.(map[string]any)
			return out, err
		}
	}
}

func plistValue(d *xml.Decoder, s xml.StartElement) (any, error) {
	switch s.Name.Local {
	case "true", "false":
		return s.Name.Local == "true", d.Skip()
	case "string", "key", "integer":
		var text string
		if err := d.DecodeElement(&text, &s); err != nil || s.Name.Local != "integer" {
			return text, err
		}
		return strconv.Atoi(text)
	case "dict", "array":
		dict, list, key := map[string]any{}, []any{}, ""
		for {
			t, err := d.Token()
			if err != nil {
				return nil, errors.Join(err, io.ErrUnexpectedEOF)
			}
			switch t := t.(type) {
			case xml.EndElement:
				if s.Name.Local == "array" {
					return list, nil
				}
				return dict, nil
			case xml.StartElement:
				v, err := plistValue(d, t)
				if err != nil {
					return nil, err
				}
				if t.Name.Local == "key" {
					key = v.(string)
					continue
				}
				if _, twice := dict[key]; twice && s.Name.Local == "dict" {
					return nil, errors.New("ключ записан дважды: " + key)
				}
				dict[key], list = v, append(list, v)
			}
		}
	}
	return nil, errors.New("незнакомое значение " + s.Name.Local)
}
