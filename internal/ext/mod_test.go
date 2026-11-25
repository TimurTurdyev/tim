package ext

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func writeMod(t *testing.T, body string) Command {
	t.Helper()
	path := filepath.Join(t.TempDir(), "tim-probe")
	if err := os.WriteFile(path, []byte(body), 0o755); err != nil {
		t.Fatal(err)
	}
	return Command{Name: "probe", Path: path}
}

func TestReadMod(t *testing.T) {
	m, ok := readMod(writeMod(t, "#!/bin/sh\n# tim: title=\"Мои бэкапы\" every=10m icon=database\n"))
	if !ok || m.Title != "Мои бэкапы" || m.Every != 10*time.Minute || m.Icon != "database" || m.Problem != "" {
		t.Errorf("настройки: %+v", m)
	}
	if m, _ := readMod(writeMod(t, "// tim: every=1s\n")); m.Every != modFast || m.Title != "probe" {
		t.Errorf("слишком часто: %+v", m)
	}
	if m, _ := readMod(writeMod(t, "# tim: every=часто\n")); m.Problem == "" || m.Every != modEvery {
		t.Errorf("непонятный период: %+v", m)
	}
	if _, ok := readMod(writeMod(t, "#!/bin/sh\necho привет\n")); ok {
		t.Error("обычная команда принята за мод")
	}
}

func TestLoadMod(t *testing.T) {
	for body, want := range map[string]string{
		`echo '{"title":"a","blocks":[{"note":"b"}]}'`: "",
		`echo сломалось >&2; exit 3`:                   "сломалось",
		`echo привет`:                                  "не JSON",
		`echo '{"blocks":[{"table":{"columns":[{"title":"x"}],"rows":[["1"],["1","2"]]}}]}'`: "в строке 2 ячеек 2",
	} {
		_, _, err := Mod{Command: writeMod(t, "#!/bin/sh\n"+body+"\n")}.Load()
		if want == "" && err != nil || want != "" && (err == nil || !strings.Contains(err.Error(), want)) {
			t.Errorf("%s: %v, ждали %q", body, err, want)
		}
	}
}
