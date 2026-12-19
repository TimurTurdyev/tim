package servers

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

const (
	// pulseSSH: -G из подставного конфига, а заход отвечает файлом say, держится, пока есть hold, и кончается кодом из code.
	pulseSSH = `#!/bin/sh
h=HOMEDIR
for a in "$@"; do case "$a" in -*|/*|*" "*|*=*|22|u) ;; *) alias=$a;; esac; done
get() { awk -v h="$alias" -v k="$1" '$1=="Host"{on=($2==h)} on&&$1==k{print $2;exit}' "$h/.ssh/config"; }
case "$*" in *-G*) printf 'hostname %s\nport 22\nuser %s\n' "$(get HostName)" "$(get User)"; exit;; esac
echo "$alias $$" >> "$h/asked"
echo start >> "$h/turns"
[ -e "$h/hold" ] && sleep 30 &
wait
cat "$h/say"; cat "$h/err" >&2
echo end >> "$h/turns"
exit "$(cat "$h/code")"
`
	pulseSay = "@@load\n0.50 0 0\n@@cores\n2\n@@mem\nMemTotal: 1000 kB\nMemAvailable: 400 kB\n@@df\nF B U A C M\n/dev/a 100 50 50 50% /\n@@end\n"
)

func pulseHome(t *testing.T) (string, *Follow) {
	t.Helper()
	home := fakeHome(t, "Include extra\n"+twoLogins)
	put(t, home, "bin/ssh", strings.ReplaceAll(pulseSSH, "HOMEDIR", home))
	put(t, home, "say", pulseSay)
	put(t, home, "err", "")
	put(t, home, "code", "0")
	f := NewFollow("mail", func() {})
	f.now.Every = 10 * time.Millisecond
	t.Cleanup(func() { f.Leave("") })
	return home, f
}

func put(t *testing.T, home, name, text string) {
	t.Helper()
	path := filepath.Join(home, name)
	if err := os.WriteFile(path+".new", []byte(text), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(path+".new", path); err != nil {
		t.Fatal(err)
	}
}

func lines(home, name string) []string {
	data, _ := os.ReadFile(filepath.Join(home, name))
	return strings.Fields(strings.ReplaceAll(string(data), " ", "-"))
}

func eventually(t *testing.T, what string, ok func() bool) {
	t.Helper()
	for end := time.Now().Add(8 * time.Second); !ok(); time.Sleep(2 * time.Millisecond) {
		if time.Now().After(end) {
			t.Fatal("не дождались: " + what)
		}
	}
}

// Обрыв оставляет прежние показатели со своим временем, частичный ответ не стирает остальное, связь возвращается.
func TestFollowLostAndBack(t *testing.T) {
	home, f := pulseHome(t)
	f.Start(EntryOf("mail"), "")
	eventually(t, "показатели", func() bool { return f.See().Load.Pulse.HasLoad })
	put(t, home, "say", "")
	put(t, home, "err", "ssh: connect to host 192.0.2.9 port 22: Connection refused")
	put(t, home, "code", "255")
	eventually(t, "обрыв", func() bool { return f.See().Missed > 1 })
	got := f.See()
	if !got.On || got.Load.Pulse.Load != 0.5 || !got.Load.At.Before(got.Last.At) || strings.Contains(got.Last.Trouble.Text, "192.") {
		t.Fatalf("%+v", got)
	}
	put(t, home, "say", "@@load\n@@mem\n@@df\nF B U A C M\n/dev/a 100 70 30 70% /\n@@end\n")
	put(t, home, "code", "0")
	eventually(t, "связь", func() bool { return f.See().Gap > 0 && f.See().Missed == 0 })
	if got = f.See(); got.Disk.Pulse.DiskPct != 70 || got.Load.Pulse.Load != 0.5 || !got.Load.At.Before(got.Disk.At) {
		t.Fatalf("%+v", got)
	}
	eventually(t, "полная лента", func() bool { return len(f.See().Beats) == beatsMax && f.See().Count > beatsMax })
	if _, err := os.Stat(filepath.Join(home, "state")); err == nil {
		t.Error("наблюдение что-то записало на диск")
	}
}

// Отказ во входе и чужой ключ не повторяются.
func TestFollowRefused(t *testing.T) {
	for _, said := range []string{"u@mail.invalid: Permission denied (publickey).", "ssh: чего-то не вышло", "@ WARNING: REMOTE HOST IDENTIFICATION HAS CHANGED! @\nHost key verification failed."} {
		home, f := pulseHome(t)
		put(t, home, "say", "")
		put(t, home, "err", said)
		put(t, home, "code", "255")
		f.Start(EntryOf("mail"), "")
		eventually(t, "остановка", func() bool { return !f.See().On })
		time.Sleep(50 * time.Millisecond)
		if got := f.See(); got.Why == "" || len(lines(home, "asked")) != 1 {
			t.Errorf("%q: %q, заходов %d", said, got.Why, len(lines(home, "asked")))
		}
	}
}

// Отказ после обрыва связи остается главным, что сказано.
func TestFollowRefusedAfterLost(t *testing.T) {
	home, f := pulseHome(t)
	put(t, home, "say", "")
	put(t, home, "err", "ssh: connect to host mail.invalid port 22: Connection refused")
	put(t, home, "code", "255")
	f.Start(EntryOf("mail"), "")
	eventually(t, "обрыв", func() bool { return f.See().Missed > 1 })
	put(t, home, "err", "u@mail.invalid: Permission denied (publickey).")
	eventually(t, "остановка", func() bool { return !f.See().On })
	got := f.See()
	if v := got.Verdict(); v.Said != "вход не разрешен" || v.More == "" || got.Missed < 2 {
		t.Errorf("%+v", v)
	}
}

// Остановка обрывает повисший заход вместе с потомками, быстрый перезапуск не заходит вторым рядом.
func TestFollowHaltHung(t *testing.T) {
	home, f := pulseHome(t)
	put(t, home, "hold", "")
	f.Start(EntryOf("mail"), "")
	f.Start(EntryOf("mail"), "")
	eventually(t, "заход", func() bool { return len(lines(home, "asked")) == 1 })
	_ = os.Remove(filepath.Join(home, "hold"))
	began := time.Now()
	f.Halt("")
	f.Start(EntryOf("mail"), "")
	if took := time.Since(began); took > 100*time.Millisecond {
		t.Errorf("остановка ждала %v", took)
	}
	eventually(t, "новый заход", func() bool { return f.See().Count > 0 })
	f.Leave("")
	if got := lines(home, "turns"); got[0] != "start" || got[1] != "start" || got[2] != "end" {
		t.Errorf("порядок заходов: %v", got)
	}
	n := len(lines(home, "asked"))
	f.Start(EntryOf("mail"), "")
	f.Leave("")
	time.Sleep(50 * time.Millisecond)
	if got := f.See(); len(lines(home, "asked")) != n || got.Count != 0 || got.On {
		t.Errorf("после ухода до старта: %+v", got)
	}
}

// Вход отключили или поправили, пока сервер думал: заход оборван, ответа нет.
func TestFollowLoginChanged(t *testing.T) {
	for name, change := range map[string]func(home string) error{
		"отключен": func(string) error { return SetOff("mail", true) },
		"поправлен": func(home string) error {
			return os.WriteFile(filepath.Join(home, ".ssh/config"), []byte(strings.Replace(twoLogins, "mail.invalid", "other.invalid", 1)), 0o600)
		},
		"не основной": func(home string) error {
			return os.WriteFile(filepath.Join(home, ".ssh/config"), []byte(twoLogins+"Host mail-root\nHostName mail.invalid\nUser root\n"), 0o600)
		},
	} {
		home, f := pulseHome(t)
		put(t, home, "hold", "")
		f.Start(EntryOf("mail"), "")
		eventually(t, "заход", func() bool { return len(lines(home, "asked")) == 1 })
		if err := change(home); err != nil {
			t.Fatal(err)
		}
		eventually(t, name, func() bool { return !f.See().On })
		if got := f.See(); got.Why == "" || got.Count != 0 || len(lines(home, "asked")) != 1 {
			t.Errorf("%s: %+v", name, got)
		}
	}
}

// Между выбором и стартом вход поправили: по старому клику к новой цели не идем.
func TestFollowStartedForOther(t *testing.T) {
	home, f := pulseHome(t)
	seen := EntryOf("mail")
	put(t, home, ".ssh/config", strings.Replace(twoLogins, "mail.invalid", "other.invalid", 1))
	f.Start(seen, "")
	eventually(t, "остановка", func() bool { return !f.See().On })
	f.Start(EntryOf("mail"), "u@mail.invalid:22")
	eventually(t, "остановка по цели", func() bool { return !f.See().On })
	if got := f.See(); !strings.Contains(got.Why, "другое место") || !strings.Contains(got.Login, "other.invalid") || len(lines(home, "asked")) != 0 {
		t.Errorf("%+v, заходов %d", got, len(lines(home, "asked")))
	}
}

func TestFollowBlock(t *testing.T) {
	pulseHome(t)
	for alias, want := range map[string]string{"mail": "", "shop-root": "", "shop": "shop-root", "git.x": "git", "nobody": "нет в ~/.ssh/config"} {
		if got := FollowBlock(alias); want == "" && got != "" || !strings.Contains(got, want) {
			t.Errorf("%s: %q", alias, got)
		}
	}
	if err := SetOff("mail", true); err != nil {
		t.Fatal(err)
	}
	if got := FollowBlock("mail"); !strings.Contains(got, "отключен") {
		t.Errorf("%q", got)
	}
}
