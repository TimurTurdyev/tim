package servers

import (
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"

	"github.com/TimurTurdyev/tim/internal/app"
	"github.com/TimurTurdyev/tim/internal/runner"
	"github.com/TimurTurdyev/tim/internal/shellq"
	"github.com/TimurTurdyev/tim/internal/sshconf"
	"github.com/TimurTurdyev/tim/internal/ui"
)

func runLogins(env *app.Env, asJSON bool) error {
	if !asJSON && app.Interactive() {
		return env.Open(LoginsScreen(env, ""))
	}
	list, err := Logins()
	if err != nil {
		return err
	}
	if asJSON {
		return ui.JSON(list)
	}
	if len(list) == 0 {
		return ui.Errorf("%s", noServers)
	}
	ui.Println(ui.Dim(ui.Pad("вход", 22) + ui.Pad("адрес", 40) + "в tim"))
	for _, l := range list {
		ui.Println(ui.Pad(ui.Clip(l.Alias, 21), 22) + ui.Pad(ui.Clip(l.where(), 39), 40) + l.role())
	}
	return nil
}

// where: пользователь, адрес и порт, если он не обычный; что решает только ssh, помечено.
func (l Login) where() string {
	host := l.Host
	if host == "" {
		host = "адрес записан не просто"
	}
	if l.User != "" {
		host = l.User + "@" + host
	}
	if l.Port != "" && l.Port != "22" {
		host += ":" + l.Port
	}
	if l.Unsure {
		host += " (?)"
	}
	return host
}

func (l Login) role() string {
	switch {
	case l.Git:
		return "git, не опрашивается"
	case l.Off:
		return "отключен"
	case l.Polled:
		return "опрашивается"
	}
	return "запасной"
}

func switchLogins(aliases []string, off bool) error {
	for _, a := range aliases {
		if err := SetOff(a, off); err != nil {
			return err
		}
		if runner.DryRun {
			ui.Println(ui.Dim("dry-run: " + a + map[bool]string{true: " был бы отключен в tim", false: " вернулся бы в опрос"}[off] + ", ничего не записано"))
			continue
		}
		if off {
			ui.Println(ui.Label(a) + " отключен в tim, ~/.ssh/config не тронут; " + restOf(a))
		} else {
			ui.Println(ui.Label(a) + " снова в опросе")
		}
	}
	return nil
}

// restOf: через кого теперь опрашивается та же машина.
func restOf(alias string) string {
	list, _ := Logins()
	i := slices.IndexFunc(list, func(l Login) bool { return l.Alias == alias })
	if i >= 0 && list[i].Address() != "" {
		for _, l := range list {
			if l.Polled && l.Alias != alias && l.Address() == list[i].Address() {
				return "сервер опрашивается через " + l.Alias
			}
		}
	}
	return "других включенных входов на этот сервер нет, в опросе его не будет"
}

func editLogin(alias, host, user, port, code string) error {
	if host+user+port == "" {
		if !app.Interactive() {
			return ui.Errorf("что поправить: --host, --user или --port")
		}
		var err error
		if host, user, port, err = askLogin(alias); err != nil {
			return err
		}
	}
	command := []string{"edit", alias}
	for _, f := range [][2]string{{"--host", host}, {"--user", user}, {"--port", port}} {
		if f[1] != "" {
			command = append(command, f[0], f[1])
		}
	}
	plan, err := sshconf.Edit(alias, host, user, port)
	if err != nil {
		return err
	}
	return change(plan, code, command, "записать?", func(code string) (sshconf.Done, error) { return EditLogin(alias, host, user, port, code) })
}

func removeLogin(alias, code string) error {
	plan, err := sshconf.Remove(alias)
	if err != nil {
		return err
	}
	return change(plan, code, []string{"rm", alias}, "убрать запись?", func(code string) (sshconf.Done, error) { return RemoveLogin(alias, code) })
}

// change показывает разницу и пишет после согласия. Общего -y мало: согласиться можно только с тем, что показано.
func change(p sshconf.Plan, code string, command []string, question string, apply func(code string) (sshconf.Done, error)) error {
	if code == "" {
		printPlan(p)
		switch {
		case runner.DryRun:
			ui.Println(ui.Dim("dry-run: ~/.ssh/config не тронут"))
			return nil
		case !app.Interactive():
			line := shellq.Join(append([]string{"tim", "servers", "logins"}, append(command, "--confirm", p.Code)...))
			ui.Println("записать именно это: " + line)
			return ui.Verdictf("~/.ssh/config не тронут: нужно подтверждение")
		}
		yes, err := app.Ask(question, false)
		if err != nil || !yes {
			return app.ErrCanceled
		}
		code = p.Code
	}
	done, err := apply(code)
	if err != nil {
		return err
	}
	if done.Backup == "" {
		ui.Println(ui.Dim("dry-run: ~/.ssh/config не тронут"))
		return nil
	}
	ui.Println(ui.Label("записано") + ui.Dim("  открытому редактору перечитай файл, иначе он вернет старое"))
	ui.Println("копия прежнего файла; " + sshconf.RestoreNote + ":")
	ui.Println("  " + done.Restore)
	return nil
}

func printPlan(p sshconf.Plan) {
	ui.Println(ui.Dim("~/.ssh/config"))
	for _, d := range p.Diff {
		paint := ui.Bad
		if d.Sign == "+" {
			paint = ui.Label
		}
		ui.Println(paint(diffLine(d)))
	}
	for _, n := range p.Notes {
		ui.Println(ui.Warn("  " + n))
	}
}

func diffLine(d sshconf.Diff) string {
	return d.Sign + " " + strconv.Itoa(d.Line) + "  " + strings.ReplaceAll(d.Text, "\t", "    ")
}

func openLogin(alias string) error {
	line, err := lineOf(alias)
	if err != nil {
		return err
	}
	args := EditorArgs(firstNonEmpty(os.Getenv("VISUAL"), os.Getenv("EDITOR")), line, app.Interactive())
	if len(args) == 0 {
		ui.Println(sshconf.Place(line) + ", открыть нечем: задай EDITOR")
		return nil
	}
	ui.Println(ui.Dim(sshconf.Place(line)))
	return runner.Run(args[0], args[1:]...)
}

func lineOf(alias string) (int, error) {
	list, err := sshconf.List()
	if err != nil {
		return 0, err
	}
	i := slices.IndexFunc(list, func(e sshconf.Entry) bool { return e.Alias == alias })
	if i < 0 {
		return 0, ui.Errorf("в ~/.ssh/config нет записи %s: tim servers logins", alias)
	}
	return list[i].Line, nil
}

// EditorArgs: чем открыть ~/.ssh/config на строке. Без терминала редактор из терминала не годится, тогда файл
// открывает система, уже без строки.
func EditorArgs(editor string, line int, terminal bool) []string {
	path, n := sshconf.Path(), strconv.Itoa(line)
	args := strings.Fields(editor)
	if len(args) > 0 {
		switch filepath.Base(args[0]) {
		case "code", "cursor", "codium":
			return append(args, "--goto", path+":"+n)
		case "subl", "zed":
			return append(args, path+":"+n)
		case "mate":
			return append(args, "--line", n, path)
		case "vi", "vim", "nvim", "nano", "emacs", "micro", "kak", "joe":
			if terminal {
				return append(args, "+"+n, path)
			}
		case "hx", "helix":
			if terminal {
				return append(args, path+":"+n)
			}
		default:
			if terminal {
				return append(args, path)
			}
		}
	}
	switch {
	case runtime.GOOS == "darwin":
		return []string{"open", "-t", path}
	case runner.Has("xdg-open") && os.Getenv("DISPLAY")+os.Getenv("WAYLAND_DISPLAY") != "":
		return []string{"xdg-open", path}
	}
	return nil
}
