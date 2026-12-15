package schedule

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

// launchctl на файлах: loaded - что загружено, no-<действие> - действие отказывает, slow - bootstrap принят, но не виден.
const fakeLaunchd = `#!/bin/sh
cd "$(dirname "$0")" || exit 1
echo "$1" >> log
[ -f "no-$1" ] && { echo "отказ $1" >&2; exit 5; }
case "$1" in
print) [ -f loaded ] || exit 113; echo "	path = $(cat loaded)"; echo "	arguments = {"
	sed -n '/<array>/,/<\/array>/s/.*<string>\(.*\)<\/string>.*/		\1/p' copy; echo "	}" ;;
bootstrap) [ -f no-new ] && grep -q "<integer>10</integer>" "$3" && exit 5; [ -f loaded ] && exit 5; [ -f slow ] || { echo "$3" > loaded; cp "$3" copy; } ;;
bootout) [ -f loaded ] || exit 3; rm loaded ;;
esac
`

func launchd(t *testing.T) (dir string, o Own) {
	t.Helper()
	if runtime.GOOS != "darwin" {
		t.Skip("только launchd")
	}
	dir = t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "launchctl"), []byte(fakeLaunchd), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("HOME", t.TempDir())
	t.Setenv("TIM_STATE_DIR", t.TempDir())
	t.Setenv("PATH", dir+":/usr/bin:/bin")
	was := settle
	settle = time.Millisecond
	t.Cleanup(func() { settle = was })
	return dir, Own{Label: "dev.tim.probe", Unit: "tim-probe", Tail: []string{"site", "daily", "run"}}
}

func daily(o Own, hour int) Job {
	return Job{Label: o.Label, Args: append([]string{"/opt/a b/0000000000000000/tim"}, o.Tail...), Hour: hour, Minute: 5, Env: map[string]string{"TIM_CONFIG": "/x&y"}}
}

// Сбой на любом шаге оставляет прежнее задание, а удавшаяся правка видна и в файле, и в системе.
func TestOwnAllOrNothing(t *testing.T) {
	for name, c := range map[string]struct {
		before bool // стоит в 09:05
		block  string
		drop   bool
		at     string
		fail   bool
	}{
		"первый раз":             {at: "10:05"},
		"сменить время":          {before: true, at: "10:05"},
		"убрать":                 {before: true, drop: true},
		"первый не принят":       {block: "no-bootstrap", fail: true},
		"принят, но не виден":    {block: "slow", fail: true},
		"новое время не принято": {before: true, block: "no-new", at: "09:05", fail: true},
		"прежнее не выгрузить":   {before: true, block: "no-bootout", at: "09:05", fail: true},
		"не убрать":              {before: true, block: "no-bootout", drop: true, at: "09:05", fail: true},
		"система не отвечает":    {before: true, block: "no-print", at: "09:05", fail: true},
	} {
		t.Run(name, func(t *testing.T) {
			dir, o := launchd(t)
			if c.before {
				if err := o.Set(daily(o, 9), nil); err != nil {
					t.Fatal(err)
				}
			}
			if c.block != "" {
				_ = os.WriteFile(filepath.Join(dir, c.block), nil, 0o600)
			}
			var err error
			if c.drop {
				err = o.Drop(nil)
			} else {
				err = o.Set(daily(o, 10), nil)
			}
			if (err != nil) != c.fail || err != nil && strings.Contains(err.Error(), "тоже не вышло") {
				t.Errorf("ошибка: %v", err)
			}
			if c.block != "" {
				_ = os.Remove(filepath.Join(dir, c.block))
			}
			s, err := o.Status()
			if err != nil || s.Foreign != "" || s.At != c.at || s.Exists != (c.at != "") || s.Loaded != (c.at != "") {
				t.Errorf("%+v %v", s, err)
			}
			if c.at != "" && s.Program != "/opt/a b/0000000000000000/tim" {
				t.Errorf("программа %q", s.Program)
			}
		})
	}
}

// Чужое задание под нашим именем: ни заменить, ни убрать.
func TestOwnForeign(t *testing.T) {
	dir, o := launchd(t)
	path := PlistPath(o.Label, false)
	_ = os.MkdirAll(filepath.Dir(path), 0o755)
	ours := string(o.render(daily(o, 9))[0])
	for name, text := range map[string]string{
		"другая программа": strings.Replace(ours, "0/tim", "0/other", 1),
		"другие аргументы": strings.Replace(ours, "daily", "nightly", 1),
		"лишний ключ":      strings.Replace(ours, "<key>Label</key>", "<key>RunAtLoad</key>\n<true/>\n<key>Label</key>", 1),
		"по дням недели":   strings.Replace(ours, "<key>Hour</key>", "<key>Weekday</key><integer>1</integer><key>Hour</key>", 1),
		"другое время":     strings.Replace(ours, "<integer>9</integer>", "<integer>11</integer>", 1),
		"другой конфиг":    strings.Replace(ours, "/x&amp;y", "/z", 1),
		"не plist":         "мое",
	} {
		_ = os.WriteFile(path, []byte(text), 0o600)
		if err1, err2 := o.Set(daily(o, 10), nil), o.Drop(nil); err1 == nil || err2 == nil {
			t.Errorf("%s: заменено %v, убрано %v", name, err1, err2)
		}
		if data, _ := os.ReadFile(path); string(data) != text {
			t.Errorf("%s: файл изменен", name)
		}
	}
	for name, c := range map[string]struct{ file, path, loaded string }{
		"другой файл":       {ours, "/other.plist", ours},
		"файла нет":         {"", path, ours},
		"путь не назван":    {ours, "", ours},
		"другой tim":        {ours, path, strings.Replace(ours, "/opt/a b", "/opt/other", 1)},
		"запускает другое":  {ours, path, strings.Replace(ours, "0/tim", "0/other", 1)},
		"аргументы не ясны": {ours, path, ""},
	} {
		_ = os.Remove(path)
		if c.file != "" {
			_ = os.WriteFile(path, []byte(c.file), 0o600)
		}
		_ = os.WriteFile(filepath.Join(dir, "loaded"), []byte(c.path), 0o600)
		_ = os.WriteFile(filepath.Join(dir, "copy"), []byte(c.loaded), 0o600)
		if err1, err2 := o.Set(daily(o, 10), nil), o.Drop(nil); err1 == nil || err2 == nil {
			t.Errorf("%s: заменено %v, убрано %v", name, err1, err2)
		}
	}
	if log, _ := os.ReadFile(filepath.Join(dir, "log")); strings.Contains(string(log), "boot") {
		t.Errorf("чужое трогали:\n%s", log)
	}
}

// Не вышла даже запись: работающее задание никто не выгружает.
func TestOwnWriteFails(t *testing.T) {
	dir, o := launchd(t)
	if err := o.Set(daily(o, 9), nil); err != nil {
		t.Fatal(err)
	}
	_ = os.Remove(filepath.Join(dir, "log"))
	agents := filepath.Dir(PlistPath(o.Label, false))
	_ = os.Chmod(agents, 0o500)
	t.Cleanup(func() { _ = os.Chmod(agents, 0o700) })
	if err := o.Set(daily(o, 10), nil); err == nil || strings.Contains(err.Error(), "тоже не вышло") {
		t.Errorf("ошибка: %v", err)
	}
	if log, _ := os.ReadFile(filepath.Join(dir, "log")); strings.Contains(string(log), "boot") {
		t.Errorf("прежнее трогали:\n%s", log)
	}
	// А когда не убрался файл, выгруженное возвращается.
	if err := o.Drop(nil); err == nil || strings.Contains(err.Error(), "тоже не вышло") {
		t.Errorf("ошибка: %v", err)
	}
	if s, err := o.Status(); err != nil || s.At != "09:05" || !s.Loaded || s.Foreign != "" {
		t.Errorf("%+v %v", s, err)
	}
}

// Юниты systemd: свои узнаются, чужие и поправленные - нет.
func TestMineUnits(t *testing.T) {
	o := Own{Label: "dev.tim.probe", Unit: "tim-probe", Tail: []string{"site", "daily", "run"}}
	j := daily(o, 9)
	j.Args[0], j.Log = "/opt/a$b%c/tim", "/tmp/x.log"
	service, timer := j.Systemd()
	service = strings.Replace(service, `"run"`, `"run" "`+noStamp+`"`, 1)
	mark := stampOf([][]byte{[]byte(service), []byte(timer)})
	service = strings.Replace(service, noStamp, mark, 1)
	if w, ok := o.mineUnits(service, timer); !ok || w.program != j.Args[0] || w.at != "09:05" || w.env["TIM_CONFIG"] != "/x&y" || w.stamp != mark {
		t.Errorf("%+v %v", w, ok)
	}
	if got := splitArgs("/opt/a b/tim site daily run "+mark, 4); len(got) != 5 || got[0] != "/opt/a b/tim" || got[4] != mark {
		t.Errorf("%q", got)
	}
	for _, change := range [][2]string{{"daily", "nightly"}, {"[Service]", "[Service]\nUser=x"}, {"/tim", "/other"}, {"[Service]", "[Service]\nExecStart=\"/bin/tim\" \"site\" \"daily\" \"run\""}} {
		if _, ok := o.mineUnits(strings.Replace(service, change[0], change[1], 1), timer); ok {
			t.Errorf("чужое принято: %v", change)
		}
	}
}

func TestParseDaily(t *testing.T) {
	if _, _, err := ParseDaily(" 09:30"); err == nil {
		t.Error("пробел в начале принят")
	}
	for in, ok := range map[string]bool{"09:30": true, "23:59": true, "9:30": false, "24:00": false, "09:60": false, "09:30x": false, "": false} {
		if _, _, err := ParseDaily(in); (err == nil) != ok {
			t.Errorf("%q: %v", in, err)
		}
	}
}

// Файл уже новый, а система держит прежнее: время не подтверждено, но свое задание можно поставить заново и убрать.
func TestOwnStale(t *testing.T) {
	_, o := launchd(t)
	if err := o.Set(daily(o, 9), nil); err != nil {
		t.Fatal(err)
	}
	path := PlistPath(o.Label, false)
	_ = os.WriteFile(path, o.render(daily(o, 11))[0], 0o600)
	if s, err := o.Status(); err != nil || !s.Stale || s.Foreign != "" {
		t.Fatalf("%+v %v", s, err)
	}
	if err := o.Set(daily(o, 12), nil); err != nil {
		t.Fatal(err)
	}
	if s, err := o.Status(); err != nil || s.Stale || s.At != "12:05" {
		t.Errorf("%+v %v", s, err)
	}
	_ = os.WriteFile(path, o.render(daily(o, 11))[0], 0o600)
	if err := o.Drop(nil); err != nil {
		t.Error(err)
	}
}
