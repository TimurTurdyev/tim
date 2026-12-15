package sites

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/TimurTurdyev/tim/internal/schedule"
)

const dailyLaunchd = `#!/bin/sh
cd "$(dirname "$0")" || exit 1
echo "$1 $3" >> log
name=$(basename "${3:-$2}" .plist)
case "$1" in
print) [ -f "$name" ] || exit 113; echo "	path = $(cat "$name")"; echo "	arguments = {"
	sed -n '/<array>/,/<\/array>/s/.*<string>\(.*\)<\/string>.*/		\1/p' "$(cat "$name")"; echo "	}" ;;
bootstrap) echo "$3" > "$name" ;;
bootout) rm "$name" ;;
esac
`

func dailyHome(t *testing.T) (dir string) {
	t.Helper()
	if runtime.GOOS != "darwin" {
		t.Skip("только launchd")
	}
	dir = t.TempDir()
	t.Setenv("HOME", t.TempDir())
	t.Setenv("TIM_STATE_DIR", t.TempDir())
	t.Setenv("TIM_CONFIG", filepath.Join(dir, "config.toml"))
	t.Setenv("PATH", dir+":/usr/bin:/bin")
	for name, text := range map[string]string{"launchctl": dailyLaunchd, "config.toml": `sites = ["a.invalid"]`} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(text), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

// Проверка сайтов и обход не встают рядом, в каком бы порядке их ни ставили, а свое убрать можно и при обоих.
func TestDailyAndRound(t *testing.T) {
	dir := dailyHome(t)
	if err := installCheck("09:00", false); err != nil {
		t.Fatal(err)
	}
	if err := DailyOn("/opt/tim", "09:30", DailyState().Code); err == nil {
		t.Error("проверка встала рядом с обходом")
	}
	round := schedule.PlistPath(checkLabel, false)
	text, _ := os.ReadFile(round)
	_ = os.Remove(round)
	if d := DailyState(); d.Conflict == "" {
		t.Error("обход без файла, но в системе, не замечен")
	}
	_ = os.Remove(filepath.Join(dir, checkLabel))
	if err := DailyOn("/opt/tim", "09:30", DailyState().Code); err != nil {
		t.Fatal(err)
	}
	if err := installCheck("09:00", false); err == nil {
		t.Error("обход встал рядом с проверкой")
	}
	if err := os.WriteFile(round, text, 0o600); err != nil {
		t.Fatal(err)
	}
	d := DailyState()
	if d.Conflict == "" || !d.On {
		t.Errorf("стоят оба: %+v", d)
	}
	if err := DailyOn("/opt/tim", "10:30", d.Code); err == nil {
		t.Error("время сменилось при обоих")
	}
	if err := DailyOff(d.Code); err != nil {
		t.Error(err)
	}
	if now, _ := os.ReadFile(round); string(now) != string(text) || DailyState().Exists {
		t.Error("убрано не то")
	}
}

// Отпечаток меняют и само задание, и список, и другой конфиг. Задание другого конфига не выдает свой список за его.
func TestDailySeen(t *testing.T) {
	dir := dailyHome(t)
	first := DailyState()
	if err := DailyOn("/opt/tim", "09:30", first.Code); err != nil {
		t.Fatal(err)
	}
	if err := DailyOff(first.Code); err == nil {
		t.Error("убрано по старому отпечатку")
	}
	on := DailyState()
	_ = os.WriteFile(filepath.Join(dir, "config.toml"), []byte(`sites = ["a.invalid", "b.invalid"]`), 0o600)
	if err := DailyOn("/opt/tim", "10:30", on.Code); err == nil {
		t.Error("список другой, а отпечаток принят")
	}
	other := filepath.Join(dir, "other.toml")
	_ = os.WriteFile(other, []byte(`sites = ["c.invalid"]`), 0o600)
	was := DailyState().Code
	t.Setenv("TIM_CONFIG", other)
	d := DailyState()
	if !strings.HasSuffix(d.Other, "config.toml") || d.Sites != 0 || d.Code == was {
		t.Errorf("%+v", d)
	}
	if err := DailyOff(was); err == nil {
		t.Error("чужой список убран без показа")
	}
	if err := DailyOn("/opt/tim", "09:30", d.Code); err != nil {
		t.Error(err)
	}
	if d := DailyState(); d.Other != "" || d.Sites != 1 || d.Stale {
		t.Errorf("%+v", d)
	}
}
