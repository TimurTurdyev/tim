package update

import (
	"cmp"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"time"

	"golang.org/x/sys/unix"

	"github.com/TimurTurdyev/tim/internal/paths"
	"github.com/TimurTurdyev/tim/internal/release"
	"github.com/TimurTurdyev/tim/internal/runner"
)

const (
	windowName    = "tim.app"
	windowProgram = "/Contents/MacOS/tim-desktop"
	// allowedByHand: человек уже разрешил macOS открыть скачанное.
	allowedByHand = 0x40
	// closeWithin: столько ждем, пока окно закроется само.
	closeWithin = 8 * time.Second
	findWithin  = 3 * time.Second
	inHome      = " в домашней папке"
)

// shared: общая папка Программ. Переменная - чтобы проверка не ставила ничего в настоящую.
var shared = "/Applications"

var (
	spotlightLine = regexp.MustCompile(`(?m)^(/.+\.app)\s+kMDItemVersion = (.*)$`)
	processLine   = regexp.MustCompile(`(?m)^\s*(\d+)\s+(\d+)\s+(/.+)` + windowProgram + `$`)
)

// Copy: одно из окон, стоящих на этом Mac.
type Copy struct {
	Program
	Home    bool // лежит в Программах
	Locked  bool // поставил другой пользователь: ни обновить, ни убрать
	Blocked bool // скачано из интернета и не разрешено: macOS вместо запуска предложит удалить
	PID     int  // запущено; 0 - нет
	Old     bool // запущено раньше, чем обновлено: работает еще прежняя версия
}

// Note: чем копия отличается от прочих.
func (c Copy) Note() string {
	switch {
	case c.PID > 0:
		return "открыто сейчас"
	case c.Locked:
		return "поставил другой пользователь, не трогаю"
	case c.Blocked:
		return "скачано из интернета, macOS может его не открыть"
	}
	return ""
}

// Temporary: запущено из временной копии, и где лежит само скачанное, узнать не вышло.
func (c Copy) Temporary() bool { return strings.Contains(c.Path, translocated) }

// Place: где лежит, словами.
func (c Copy) Place() string {
	dir := filepath.Dir(c.Path)
	switch {
	case c.Temporary():
		return "временная копия macOS"
	case dir == shared:
		return "Программы"
	case dir == ownHome():
		return "Программы" + inHome
	}
	if word, in := guarded(dir); word != "" {
		return word + in
	}
	return paths.Show(dir)
}

// guarded: папка, доступ к которой macOS спрашивает у человека, и путь внутри нее.
func guarded(dir string) (word, in string) {
	for name, word := range map[string]string{"Downloads": "Загрузки", "Desktop": "Рабочий стол", "Documents": "Документы"} {
		if at := filepath.Join(paths.Home(), name); dir == at || strings.HasPrefix(dir, at+"/") {
			return word, strings.TrimPrefix(dir, at)
		}
	}
	return "", ""
}

func ownHome() string { return filepath.Join(paths.Home(), "Applications") }

// Copies: все окна на этом Mac. В Загрузки и на рабочий стол сам не заглядывает: macOS спросила бы доступ, а путь и
// версию оттуда знает Spotlight.
func Copies() []Copy {
	if runtime.GOOS != "darwin" {
		return nil
	}
	list := installed()
	found, _ := runner.OutputWithin(findWithin, "mdfind", "-attr", "kMDItemVersion", "kMDItemCFBundleIdentifier == '"+windowID+"'")
	for _, c := range outside(found, paths.Home()) {
		if exists(c.Path) && find(list, c.Path) < 0 { // Spotlight узнает об уборке не сразу
			list = append(list, c)
		}
	}
	for path, pid := range running() {
		i := find(list, path)
		if i < 0 {
			p, ok := Window(path)
			if !ok {
				continue // папку уже убрали, программа доживает без нее
			}
			list = append(list, Copy{Program: p})
			i = len(list) - 1
		}
		list[i].PID, list[i].Blocked, list[i].Old = pid, false, replaced(pid, path+windowProgram)
	}
	return list
}

// replaced: процесс выполняет не тот файл, что лежит сейчас на месте exe. По времени не понять: Finder сохраняет дату
// сборки.
func replaced(pid int, exe string) bool {
	out, err := runner.Output("lsof", "-nP", "-a", "-p", strconv.Itoa(pid), "-d", "txt", "-Fi")
	var now unix.Stat_t
	if err != nil || unix.Stat(exe, &now) != nil {
		return false
	}
	return !slices.Contains(strings.Fields(out), "i"+strconv.FormatUint(now.Ino, 10))
}

// find: та же папка могла прийти другим путем - через ссылку вместо ~/Applications.
func find(list []Copy, path string) int {
	it, err := os.Stat(path)
	return slices.IndexFunc(list, func(c Copy) bool {
		have, fail := os.Stat(c.Path)
		return c.Path == path || err == nil && fail == nil && os.SameFile(it, have)
	})
}

// installed: окна в обеих папках Программ под любым именем. Ссылка на окно - не копия.
func installed() []Copy {
	var list []Copy
	for _, dir := range []string{shared, ownHome()} {
		programs, _ := filepath.Glob(filepath.Join(dir, "*.app"+windowProgram))
		for _, exe := range programs {
			at, err := os.Lstat(Bundle(exe))
			if err != nil || at.Mode()&os.ModeSymlink != 0 || find(list, Bundle(exe)) >= 0 {
				continue
			}
			if p, ok := Window(Bundle(exe)); ok {
				_, locked := Allowed([]Program{p})
				list = append(list, Copy{Program: p, Home: true, Locked: len(locked) > 0, Blocked: quarantined(p.Path)})
			}
		}
	}
	return list
}

// outside: копии вне Программ, о которых знает Spotlight. Только из домашней папки: другой диск - не этот Mac.
func outside(found, home string) []Copy {
	var out []Copy
	for _, m := range spotlightLine.FindAllStringSubmatch(found, -1) {
		if in, ok := strings.CutPrefix(m[1], home+"/"); ok && !strings.HasPrefix(in, ".") && filepath.Dir(in) != "Applications" {
			out = append(out, Copy{Program: Program{Path: m[1], Version: strings.TrimPrefix(m[2], "(null)"), Window: true}})
		}
	}
	return out
}

// running: запущенные этим пользователем окна из домашней папки, Программ и временных копий macOS: папка - pid.
func running() map[string]int {
	out, _ := runner.Output("ps", "-Axo", "uid=,pid=,comm=")
	list := map[string]int{}
	for _, m := range processLine.FindAllStringSubmatch(out, -1) {
		near := strings.HasPrefix(m[3], paths.Home()+"/") || filepath.Dir(m[3]) == shared || strings.Contains(m[3], translocated)
		if near && m[1] == strconv.Itoa(os.Getuid()) {
			list[Origin(m[3])], _ = strconv.Atoi(m[2])
		}
	}
	return list
}

// quarantined: на программе метка "скачано из интернета", а открыть ее человек еще не разрешал.
func quarantined(path string) bool {
	buf := make([]byte, 256)
	n, err := unix.Getxattr(path, "com.apple.quarantine", buf)
	if err != nil {
		return false
	}
	flags, _, _ := strings.Cut(string(buf[:n]), ";")
	bits, err := strconv.ParseUint(flags, 16, 32)
	return err == nil && bits&allowedByHand == 0
}

// Tidy: как из нескольких окон сделать одно.
type Tidy struct {
	Keep Copy   // чьи файлы останутся
	To   string // где они будут лежать
	Drop []Copy // в Корзину
}

// Plan: что сделать, чтобы окно осталось одно и в Программах; false - так уже и есть или оставить нечего.
func Plan(list []Copy) (Tidy, bool) {
	free := unix.Access(shared, unix.W_OK) == nil
	if at := filepath.Join(shared, windowName); exists(at) {
		free = free && slices.ContainsFunc(list, func(c Copy) bool { return strings.EqualFold(c.Path, at) && !c.Locked })
	}
	return plan(list, free)
}

// plan: остается самое новое из тех, что точно открываются: стоящее в Программах или запущенное. free - в общие Программы
// можно ставить.
func plan(list []Copy, free bool) (Tidy, bool) {
	list = slices.DeleteFunc(slices.Clone(list), func(c Copy) bool { return c.Locked })
	good := slices.DeleteFunc(slices.Clone(list), func(c Copy) bool { return c.Blocked || !c.Home && c.PID == 0 })
	if len(good) == 0 {
		return Tidy{}, false
	}
	common, own := filepath.Join(shared, windowName), filepath.Join(ownHome(), windowName)
	t := Tidy{Keep: slices.MinFunc(good, func(a, b Copy) int {
		return cmp.Or(first(release.Newer(a.Version, b.Version), release.Newer(b.Version, a.Version)),
			first(a.Path == common, b.Path == common), first(a.Path == own, b.Path == own), first(a.PID > 0, b.PID > 0))
	}), To: own}
	// В боковой панели Finder - общие Программы: если там привыкли видеть tim, там он и останется.
	inShared := slices.ContainsFunc(list, func(c Copy) bool { return filepath.Dir(c.Path) == shared })
	if free && (inShared || !t.Keep.Home) {
		t.To = common
	}
	for _, c := range list {
		if c.Path != t.Keep.Path && !c.Temporary() {
			t.Drop = append(t.Drop, c)
		}
	}
	return t, len(t.Drop) > 0 || !t.Keep.Home
}

func first(x, y bool) int {
	switch {
	case x == y:
		return 0
	case x:
		return -1
	}
	return 1
}

// Moves: это запущенное окно надо открыть заново: его папка исчезнет, на ее место встанет другая копия или оно работает
// с прежней версией.
func (t Tidy) Moves(c Copy) bool {
	return c.PID > 0 && !c.Locked && (c.Old || c.Path != t.To || t.Keep.Path != t.To)
}

// Outdated: запущенные окна старее версии version, кроме own. Чья папка уже исчезла, тоже старое.
func Outdated(version, own string) []int {
	var out []int
	for path, pid := range running() {
		if p, ok := Window(path); path != own && (!ok || release.Newer(version, p.Version)) {
			out = append(out, pid)
		}
	}
	return out
}

// CloseWindow просит окно закрыться и ждет; false - оно осталось: спрашивает о несохраненном или не отвечает.
func CloseWindow(pid int) bool {
	if syscall.Kill(pid, syscall.SIGTERM) != nil {
		return true
	}
	for end := time.Now().Add(closeWithin); time.Now().Before(end); time.Sleep(100 * time.Millisecond) {
		if syscall.Kill(pid, 0) != nil {
			return true
		}
	}
	return false
}

func exists(path string) bool {
	_, err := os.Lstat(path)
	return err == nil
}
