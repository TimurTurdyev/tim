package servers

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"slices"
	"strings"

	"golang.org/x/sys/unix"

	"github.com/TimurTurdyev/tim/internal/cache"
	"github.com/TimurTurdyev/tim/internal/paths"
	"github.com/TimurTurdyev/tim/internal/runner"
	"github.com/TimurTurdyev/tim/internal/sshconf"
	"github.com/TimurTurdyev/tim/internal/sshx"
	"github.com/TimurTurdyev/tim/internal/ui"
)

// Login: запись ~/.ssh/config и что с ней делает tim. Сам ssh об этих отметках не знает.
type Login struct {
	sshconf.Entry
	Off    bool `json:"off"`    // отключен в tim
	Git    bool `json:"git"`    // не сервер, а доступ к git
	Polled bool `json:"polled"` // машину опрашивают через него
}

// way: один из входов на машину; machine пусто - адрес неизвестен, вход сам по себе.
type way struct {
	alias, machine string
	root           bool
}

// onePer: по одному входу на машину, root первым - под ним отчет полный.
func onePer(ways []way) []int {
	var out []int
	index := map[string]int{}
	for i, w := range ways {
		if w.machine == "" {
			w.machine = " " + w.alias
		}
		n, ok := index[w.machine]
		switch {
		case !ok:
			index[w.machine] = len(out)
			out = append(out, i)
		case w.root && !ways[out[n]].root:
			out[n] = i
		}
	}
	return out
}

// Logins: все записи с отметками tim. Файл только разбирается, ssh не запускается.
func Logins() ([]Login, error) {
	entries, err := sshconf.List()
	if err != nil {
		return nil, err
	}
	off, err := offList()
	if err != nil {
		return nil, err
	}
	list := make([]Login, 0, len(entries))
	for _, e := range entries {
		list = append(list, Login{Entry: e, Off: slices.Contains(off, e.Alias), Git: GitHost(e.Alias)})
	}
	slices.SortFunc(list, func(a, b Login) int {
		if a.Git != b.Git {
			if a.Git {
				return 1
			}
			return -1
		}
		return strings.Compare(a.Alias, b.Alias)
	})
	var ways []way
	var at []int
	for i, l := range list {
		if !l.Off && !l.Git {
			ways, at = append(ways, way{l.Alias, l.Address(), l.User == "root"}), append(at, i)
		}
	}
	for _, i := range onePer(ways) {
		list[at[i]].Polled = true
	}
	return list, nil
}

// LoginsStamp меняется с правкой ~/.ssh/config или отметок tim. Время смены ctime назад не поставить, в отличие от времени правки.
func LoginsStamp() string {
	var out strings.Builder
	for _, p := range []string{sshconf.Path(), offPath()} {
		var st unix.Stat_t
		if unix.Stat(p, &st) == nil {
			_, _ = fmt.Fprintf(&out, "%d %d %v %v;", st.Ino, st.Size, st.Mtim, st.Ctim)
		}
	}
	return out.String()
}

// offPath: какие входы не опрашивать.
func offPath() string { return paths.State("ssh-off", "off.json") }

// offList: нет файла - отключенных нет. Нечитаемый список - ошибка, а не пустой: иначе tim зайдет на отключенный вход.
func offList() ([]string, error) {
	data, err := os.ReadFile(offPath())
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	list := []string(nil)
	if err == nil && (json.Unmarshal(data, &list) != nil || list == nil) {
		err = errors.New("в файле не список JSON")
	}
	if err != nil {
		return nil, ui.Errorf("список отключенных входов не читается, сам tim на серверы не заходит. Поправь %s, нужен вид [\"алиас\"], или убери файл, и в опрос вернутся все: %v",
			paths.Show(offPath()), err)
	}
	return list, nil
}

// OffError: почему tim не знает, какие входы отключены. Пока не знает, без явных имен никого не опрашивает.
func OffError() error {
	_, err := offList()
	return err
}

// Off: вход отключен в tim или это не узнать.
func Off(alias string) bool {
	off, err := offList()
	return err != nil || slices.Contains(off, alias)
}

// AllOff: серверы в ~/.ssh/config есть, но все входы отключены.
func AllOff() bool {
	servers := slices.DeleteFunc(sshx.Aliases(), GitHost)
	return OffError() == nil && len(servers) > 0 && len(enabled(servers)) == 0
}

// enabled: что опрашивать без явных имен, по алфавиту.
func enabled(aliases []string) []string {
	off, err := offList()
	if err != nil {
		return nil
	}
	out := slices.DeleteFunc(slices.Clone(aliases), func(a string) bool { return GitHost(a) || slices.Contains(off, a) })
	slices.Sort(out)
	return out
}

// SetOff отключает вход в tim или возвращает. ~/.ssh/config не меняется.
func SetOff(alias string, off bool) error {
	if off && !sshx.IsAlias(alias) {
		return ui.Errorf("в ~/.ssh/config нет записи %s: tim servers logins", alias)
	}
	if off && GitHost(alias) {
		return ui.Errorf("%s - доступ к git, tim его и так не опрашивает", alias)
	}
	if runner.DryRun {
		return OffError()
	}
	defer cache.Lock(paths.State("ssh-off"))()
	list, err := offList()
	if err != nil {
		return err
	}
	has := slices.Contains(list, alias)
	switch {
	case off == has:
		return nil
	case off:
		list = append(list, alias)
	default:
		list = slices.DeleteFunc(list, func(a string) bool { return a == alias })
	}
	slices.Sort(list)
	data, err := json.Marshal(list)
	if err != nil {
		return err
	}
	return runner.WriteAtomic(offPath(), data, 0o644)
}

// EditLogin правит запись после показанной разницы с этим кодом.
func EditLogin(alias, host, user, port, code string) (sshconf.Done, error) {
	return sshconf.Apply(code, func() (sshconf.Plan, error) { return sshconf.Edit(alias, host, user, port) })
}

// RemoveLogin убирает запись. Отметка tim уходит с ней: новая запись с этим именем не должна оказаться отключенной.
func RemoveLogin(alias, code string) (sshconf.Done, error) {
	if err := OffError(); err != nil {
		return sshconf.Done{}, err
	}
	done, err := sshconf.Apply(code, func() (sshconf.Plan, error) { return sshconf.Remove(alias) })
	if err == nil {
		err = SetOff(alias, false)
	}
	return done, err
}

// warnOff: названный прямо вход опрашивается, но об отметке сказано - в stderr, мимо ответа.
func warnOff(aliases []string) {
	off, err := offList()
	if err != nil {
		ui.Aside(ui.Warn, err.Error())
	}
	for _, a := range aliases {
		if slices.Contains(off, a) {
			ui.Aside(ui.Dim, a+" отключен в tim, но ты назвал его прямо: захожу. Вернуть в опрос - tim servers logins on "+a)
		}
	}
}
