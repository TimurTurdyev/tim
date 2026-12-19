package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/TimurTurdyev/tim/internal/servers"
)

// pulseSSH пишет в asked, к кому зашли, и держит ответ, пока его не оборвут.
const pulseSSH = `#!/bin/sh
for a in "$@"; do case "$a" in web|mail) alias=$a;; esac; done
case "$*" in *-G*) printf 'hostname %s.invalid\nport 22\nuser u\n' "$alias"; exit;; esac
echo "$alias" >> "HOMEDIR/asked"
exec sleep 30
`

// Окно закрывают и открывают, команды опаздывают и обгоняют друг друга: опрос идет только по самой новой из живых.
func TestLatePulse(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("TIM_STATE_DIR", filepath.Join(home, "state"))
	t.Setenv("PATH", filepath.Join(home, "bin")+":/usr/bin:/bin")
	for name, text := range map[string]string{"bin/ssh": strings.ReplaceAll(pulseSSH, "HOMEDIR", home), ".ssh/config": "Host web\nHostName web.invalid\nUser u\nHost mail\nHostName mail.invalid\nUser u\n"} {
		path := filepath.Join(home, name)
		_ = os.MkdirAll(filepath.Dir(path), 0o700)
		if err := os.WriteFile(path, []byte(text), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	p := newLivePulse()
	t.Cleanup(p.end)
	start := func(era, turn int64, alias string) bool {
		return p.start(pulseGate{era, turn}, alias, time.Minute, servers.EntryOf(alias), "")
	}
	on := func() string {
		if p.now != nil && p.now.See().On {
			return p.now.Alias
		}
		return ""
	}
	asked := func() string {
		data, _ := os.ReadFile(filepath.Join(home, "asked"))
		return strings.Join(strings.Fields(string(data)), " ")
	}
	expect := func(what, want string) {
		t.Helper()
		if got := on(); got != want {
			t.Fatalf("%s: следим за %q, жду %q", what, got, want)
		}
	}

	p.stop(pulseGate{0, 2}, pulseLeft)
	start(0, 1, "web")
	expect("старт обогнали уходом", "")
	start(0, 4, "web")
	p.stop(pulseGate{0, 3}, "")
	expect("прежняя остановка опоздала", "web")
	for end := time.Now().Add(8 * time.Second); asked() != "web"; time.Sleep(5 * time.Millisecond) {
		if time.Now().After(end) {
			t.Fatalf("заходы: %q", asked())
		}
	}
	p.cut(pulseHidden)
	expect("окно спрятали", "")
	if start(0, 99, "web") {
		t.Error("старт до закрытия принят")
	}
	expect("старт до закрытия пришел после возврата", "")
	if !start(1, 1, "web") {
		t.Error("новый старт после возврата отклонен")
	}
	expect("новый старт", "web")
	start(1, 2, "mail")
	expect("сменили сервер", "mail")
	for end := time.Now().Add(8 * time.Second); !strings.HasSuffix(asked(), "mail"); time.Sleep(5 * time.Millisecond) {
		if time.Now().After(end) {
			t.Fatalf("заходы: %q", asked())
		}
	}
	p.start(pulseGate{1, 3}, "web", time.Minute, "", "")
	expect("старт без записи на экране", "mail")
	p.end()
	was := asked()
	time.Sleep(100 * time.Millisecond)
	if start(1, 9, "web"); on() != "" || asked() != was {
		t.Errorf("после выхода: %q, заходы %q", on(), asked())
	}
}
