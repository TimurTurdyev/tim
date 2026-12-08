package servers

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/TimurTurdyev/tim/internal/app"
	"github.com/TimurTurdyev/tim/internal/config"
	"github.com/TimurTurdyev/tim/internal/sshconf"
)

// fakeSSH (вместо $HOME в него вписан подставной дом) отвечает на -G из подставного конфига, отказывает входу из файла down и записывает каждый заход.
const fakeSSH = `#!/bin/sh
for a in "$@"; do case "$a" in -*|*=*|*" "*) ;; *) grep -q "^Host $a\$" "$HOME/.ssh/config" && alias=$a;; esac; done
get() { awk -v h="$alias" -v k="$1" '$1=="Host"{on=($2==h)} on&&$1==k{print $2;exit}' "$HOME/.ssh/config"; }
case "$*" in *-G*) printf 'hostname %s\nport 22\nuser %s\n' "$(get HostName)" "$(get User)"; exit;; esac
echo "$alias" >> "$HOME/ssh.log"
[ -e "$HOME/swap" ] && mv "$HOME/swap" "$HOME/.ssh/config"
grep -qx "$alias" "$HOME/down" 2>/dev/null && exit 255
cat "$HOME/report"
`

func fakeHome(t *testing.T, conf string) string {
	t.Helper()
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("TIM_STATE_DIR", filepath.Join(home, "state"))
	t.Setenv("PATH", filepath.Join(home, "bin")+":/usr/bin:/bin")
	report, err := os.ReadFile("../srvinfo/testdata/ubuntu.txt")
	if err != nil {
		t.Fatal(err)
	}
	for name, text := range map[string]string{"bin/ssh": strings.ReplaceAll(fakeSSH, "$HOME", home), ".ssh/config": conf, "report": string(report)} {
		path := filepath.Join(home, name)
		_ = os.MkdirAll(filepath.Dir(path), 0o700)
		if err := os.WriteFile(path, []byte(text), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	return home
}

const twoLogins = "Host shop\nHostName shop.invalid\nUser deploy\nHost shop-root\nHostName shop.invalid\nUser root\nHost mail\nHostName mail.invalid\nUser u\nHost git.x\nHostName git.invalid\nUser git\n"

func names(list []Server) string {
	var out []string
	for _, s := range list {
		out = append(out, s.Alias)
	}
	return strings.Join(out, " ")
}

func TestTargetsRespectOff(t *testing.T) {
	fakeHome(t, twoLogins)
	env := &app.Env{Cfg: &config.Config{}}
	polled := func() string {
		list, err := Logins()
		if err != nil {
			t.Fatal(err)
		}
		var out []string
		for _, l := range list {
			if l.Polled {
				out = append(out, l.Alias)
			}
		}
		return strings.Join(out, " ")
	}
	check := func(want string) {
		t.Helper()
		if got := names(Targets(env, nil)); got != want {
			t.Errorf("опрос: %q, жду %q", got, want)
		}
		if got := polled(); got != want {
			t.Errorf("отметки: %q, жду %q", got, want)
		}
	}
	check("mail shop-root")
	for _, c := range []struct {
		alias string
		off   bool
		want  string
	}{{"shop-root", true, "mail shop"}, {"shop", true, "mail"}, {"mail", true, ""}, {"shop-root", false, "shop-root"}} {
		if err := SetOff(c.alias, c.off); err != nil {
			t.Fatal(err)
		}
		check(c.want)
		if AllOff() != (c.want == "") {
			t.Errorf("после %v AllOff = %v", c, AllOff())
		}
	}
	// Названное прямо не подменяется и не склеивается.
	if got := names(Targets(env, []string{"shop", "shop-root", "shop"})); got != "shop shop-root" {
		t.Errorf("явные: %q", got)
	}
	if SetOff("нет", true) == nil || SetOff("git.x", true) == nil {
		t.Error("отключилось то, чего tim не опрашивает")
	}
}

// Битый список отключенных не должен вернуть их в опрос, и tim не вправе его затереть.
func TestBrokenOffList(t *testing.T) {
	home := fakeHome(t, twoLogins)
	env := &app.Env{Cfg: &config.Config{}}
	if err := SetOff("shop-root", true); err != nil {
		t.Fatal(err)
	}
	conf, _ := os.ReadFile(filepath.Join(home, ".ssh/config"))
	for _, bad := range []string{`["shop-root"`, "", "null", `{"shop-root":true}`} {
		if err := os.WriteFile(offPath(), []byte(bad), 0o600); err != nil {
			t.Fatal(err)
		}
		if got := names(Targets(env, nil)); got != "" || AllOff() || !Off("shop-root") {
			t.Errorf("%q: опрос %q, AllOff %v", bad, got, AllOff())
		}
		if got := names(Targets(env, []string{"shop-root"})); got != "shop-root" {
			t.Errorf("%q: названный прямо: %q", bad, got)
		}
		_, listErr := Logins()
		plan, _ := sshconf.Remove("shop")
		_, dropErr := RemoveLogin("shop", plan.Code)
		for what, err := range map[string]error{"список": listErr, "отключение": SetOff("mail", true), "возврат": SetOff("shop-root", false), "удаление": dropErr} {
			if err == nil {
				t.Errorf("%q: %s прошло молча", bad, what)
			}
		}
		if data, _ := os.ReadFile(offPath()); string(data) != bad {
			t.Errorf("список затерт: %q вместо %q", data, bad)
		}
		if data, _ := os.ReadFile(filepath.Join(home, ".ssh/config")); string(data) != string(conf) {
			t.Errorf("%q: запись убрана без отметки", bad)
		}
	}
	if err := os.Remove(offPath()); err != nil {
		t.Fatal(err)
	}
	if got := names(Targets(env, nil)); got != "mail shop-root" {
		t.Errorf("без файла: %q", got)
	}
}

// Ответ root не должен показаться ответом deploy: ни после отказа, ни после смены User под тем же именем.
func TestAnswersBelongToLogin(t *testing.T) {
	home := fakeHome(t, twoLogins)
	if s := collect(Server{Alias: "shop-root"}); s.Err != "" {
		t.Fatal(s.Err)
	}
	misses(LoginOf("shop-root"), false)
	misses(LoginOf("shop-root"), false)
	if err := os.WriteFile(filepath.Join(home, "down"), []byte("shop\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if s := collect(Server{Alias: "shop"}); s.Err == "" || s.Report.OS != "" {
		t.Errorf("отказ deploy: %+v", s)
	}
	if _, _, ok := saved("shop"); ok {
		t.Error("deploy показан ответ root")
	}
	if len(RoundLines("shop")) != 0 || len(RoundLines("shop-root")) == 0 {
		t.Error("отказы одного входа записаны другому")
	}
	if !Same("shop-root", "shop-root") || Same("shop", "shop-root") {
		t.Error("разные входы сочтены одним")
	}
	conf := filepath.Join(home, ".ssh/config")
	if err := os.WriteFile(conf, []byte(strings.Replace(twoLogins, "User root", "User admin", 1)), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, _, ok := saved("shop-root"); ok {
		t.Error("после смены User показан ответ прежнего")
	}
}

// Запись поправили, пока сервер думал: ответ прежнего входа не достается никому.
func TestLateAnswer(t *testing.T) {
	home := fakeHome(t, twoLogins)
	if err := os.WriteFile(filepath.Join(home, "swap"), []byte(strings.Replace(twoLogins, "User u", "User v", 1)), 0o600); err != nil {
		t.Fatal(err)
	}
	before := LoginOf("mail")
	if s := collect(Server{Alias: "mail"}); s.Err == "" || s.Login != before {
		t.Errorf("опоздавший ответ принят: %q %q", s.Err, s.Login)
	}
	if _, _, ok := saved("mail"); ok {
		t.Error("опоздавший ответ сохранен")
	}
}

func TestEditorArgs(t *testing.T) {
	t.Setenv("HOME", "/h")
	for _, c := range []struct {
		editor   string
		terminal bool
		want     string
	}{
		{"vim", true, "vim +7 /h/.ssh/config"}, {"code --wait", false, "code --wait --goto /h/.ssh/config:7"},
		{"/opt/subl", false, "/opt/subl /h/.ssh/config:7"}, {"ed", true, "ed /h/.ssh/config"},
	} {
		if got := strings.Join(EditorArgs(c.editor, 7, c.terminal), " "); got != c.want {
			t.Errorf("%s: %q", c.editor, got)
		}
	}
	if got := EditorArgs("vim", 7, false); slices.Contains(got, "vim") {
		t.Errorf("без терминала: %q", got)
	}
}

// Список читается без ssh: ssh -G выполнил бы Match exec. После опроса он показывает то, что ответил ssh.
func TestListWithoutSSH(t *testing.T) {
	home := fakeHome(t, "Host in\nInclude more\nHost shop\nHostName Shop.invalid\nUser deploy\nHost shop-root\nHostName shop.invalid\nUser root\n")
	real, trap := filepath.Join(home, "bin/ssh"), filepath.Join(home, "ran")
	script, _ := os.ReadFile(real)
	write := func(path, text string) {
		t.Helper()
		if err := os.WriteFile(path, []byte(text), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	list := func() string {
		t.Helper()
		write(real, "#!/bin/sh\ntouch "+trap+"\n")
		defer write(real, string(script))
		var out []string
		for _, l := range List() {
			_, _, _ = l.Last()
			l.News()
			out = append(out, l.Alias+"="+l.Login)
		}
		if _, err := os.Stat(trap); err == nil {
			t.Fatal("список запустил ssh")
		}
		return strings.Join(out, " ")
	}
	if got := list(); got != "in= shop-root=root@shop.invalid:22" {
		t.Errorf("до опроса: %q", got)
	}
	resolve("shop-root")
	write(filepath.Join(home, ".ssh/config"), "Host shop-root\nHostName shop.invalid\nUser admin\n")
	if got := list(); got != "shop-root=admin@shop.invalid:22" {
		t.Errorf("после правки: %q", got)
	}
}

// Отключенный во время обхода вход не опрашивается, названный прямо - опрашивается.
func TestCollectSkipsOff(t *testing.T) {
	fakeHome(t, twoLogins)
	targets := []Server{{"mail"}, {"shop-root"}}
	if err := SetOff("shop-root", true); err != nil {
		t.Fatal(err)
	}
	if got := collectAll(targets, false); len(got) != 1 || got[0].Target != "mail" {
		t.Errorf("обход: %+v", got)
	}
	if got := collectAll(targets, true); len(got) != 2 {
		t.Errorf("названные: %+v", got)
	}
}

func TestStampSeesSameSizeAndTime(t *testing.T) {
	home := fakeHome(t, twoLogins)
	conf, before := filepath.Join(home, ".ssh/config"), LoginsStamp()
	st, err := os.Stat(conf)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(conf, []byte(strings.Replace(twoLogins, "User root", "User demo", 1)), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Chtimes(conf, st.ModTime(), st.ModTime()); err != nil {
		t.Fatal(err)
	}
	if LoginsStamp() == before {
		t.Error("подмена с тем же размером и временем не видна")
	}
}
