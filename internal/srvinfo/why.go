package srvinfo

import (
	"path"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/TimurTurdyev/tim/internal/ui"
)

// Что скрипт видит в журнале systemd.
const (
	Started     = "start"
	Stopped     = "stop"
	StartFailed = "startfail"
	Failed      = "fail"
	OutOfMemory = "oom"
)

// Почему часть данных не прочитана.
const (
	Denied   = "denied"
	Absent   = "none"
	TimedOut = "timeout"
	Down     = "down"
	TooLate  = "late"
	Turned   = "off"     // журнал выключен
	Syslog   = "syslog"  // пишется не в файл
	Special  = "special" // не обычный файл
	HighOnly = "level"   // пишутся только самые тяжелые ошибки
)

// WhyRequests и WhyErrors: так в Unread названы журналы nginx, дальше бывает путь.
const (
	WhyRequests = "журнал запросов"
	WhyErrors   = "журнал ошибок nginx"
)

// Main и Any: чьи ответы посчитаны - главной или любых страниц.
const (
	Main = "r"
	Any  = "p"
)

var (
	ported   = regexp.MustCompile(`:\d+$`)
	whyParts = []string{"clock", "load", "web", "conf", "disk", "log", "errors", "up", "units", "apt", "site", "docker"}
	whyNames = map[string]string{"conf": "настройки nginx", "disk": "место на дисках", "log": WhyRequests, "errors": WhyErrors,
		"up": "приложение за nginx", "units": "журнал системы", "apt": "история apt", "site": "папка сайта", "docker": "docker"}
)

// Why: что сервер знает об одном сайте прямо сейчас.
type Why struct {
	Now, Boot time.Time
	Spent     time.Duration // сколько работал скрипт; меньше нуля - не договорил
	Zone      *time.Location
	NoSudo    bool

	Load              float64
	Cores             int
	MemFree, MemTotal int64

	Nginx       bool     // процесс есть
	Addrs       []string // адреса самого сервера
	Port        string   // 443: listen, silent, unknown
	PortBy      string   // кто держит 443
	Emerg       WhyNote  // почему nginx не запустился
	Jobs        []WhyJob // что запускалось по расписанию не чаще 12 раз за это время
	Conf        string   // files - прочитан целиком; part, none - нет
	Block       string   // как nginx узнал сайт: exact, wild, regex; default - своего блока нет, plain - он есть, но без https
	Names       []string
	Shared      bool                // журнал запросов общий с другими сайтами, и строки по сайтам не разобрать
	common      []string            // журналы, куда пишут и другие сайты
	SoftLog     bool                // в журнал запросов попадает не все или не сразу
	Pools       map[string][]string // upstream: имя - адреса
	ErrorsSince time.Time           // первая запись журнала ошибок, если спрашивали о прошлом
	CutAt       time.Time           // последняя запись журнала ошибок, которую nginx обрезал: чья она, не видно
	Certs       []WhyCert
	Root        string
	Disks       []WhyDisk
	LogsOn      []string // разделы с журналами сайта
	Logs        []WhyLog
	Errors      []WhyError
	Backends    []WhyBackend
	Units       map[string]string // юнит - состояние
	Events      []WhyEvent
	Kills       []WhyKill
	Notes       []WhyNote // прочее из журнала ядра
	Apt         []WhyApt
	Closed      []WhyNote // режим обслуживания: файл и когда появился
	AppLogs     []string
	Bans        []string
	Boxes       []WhyBox
	Unread      []WhyUnread
}

type WhyCert struct {
	Path string
	Till time.Time
}

// WhyDisk: свободное место раздела; Inodes меньше нуля - неизвестно.
type WhyDisk struct {
	Mount        string
	Free, Inodes int64
}

func (d WhyDisk) Full() bool { return d.Free <= 1<<20 || d.Inodes == 0 }

// WhyLog: один журнал запросов.
type WhyLog struct {
	Path              string
	Lines, Strange    int  // Strange - строки в чужом формате
	Sorted            bool // в строках есть имя сайта, и чужие отброшены
	Seen              int  // запросов по https от чужих внешних адресов за сутки
	SeenFrom, SeenTil time.Time
	SiteTil           time.Time            // последний из них к этому сайту: в общем журнале Seen считает и соседей
	Recent            int                  // из них за последние 3 часа
	Gap               time.Duration        // и самая долгая пауза между ними
	Good              map[string]time.Time // последний хороший ответ: Main и Any
	Own               int                  // запросов самого tim, к любым страницам и сайтам этого журнала
	OwnLast, OwnHit   time.Time            // последний и последний с тем же исходом, что виден снаружи
	OwnCode           int                  // чем ответили на последний
	Nameless          bool                 // в журнале не пишут, какой программой пришли: своего запроса там не узнать
	Outages           []WhyOutage
	Who               map[string]WhyWho
	Past              *WhyPast // только если спрашивали о прошлом
}

// Readable: формат журнала понятен.
func (l WhyLog) Readable() bool { return l.Lines > 0 && l.Strange*10 <= l.Lines }

// WhyOutage: сбой, как он виден в журнале запросов.
type WhyOutage struct {
	Of             string // Main или Any
	From, Last     time.Time
	Bad, Inside    int       // ответов с ошибкой и хороших между ними
	Before, LastOK time.Time // хороший ответ до сбоя и самый последний
	After          int       // хороших после последней ошибки
	Codes          string
}

// WhyWho: сколько посетителей с начала сбоя получили ошибку и сколько - ответ. Shared - за одним адресом много людей.
type WhyWho struct {
	Bad, Good int
	Shared    bool
}

// WhyError: одинаковые строки журнала ошибок. Mine - ее вызвал запрос tim, App - текст написал не nginx, а приложение.
// Whole - строка до чистки: по ней только ищут причину, показывать ее нельзя.
type WhyError struct {
	First, Last time.Time
	Count       int
	Mine, App   bool
	Text, Addr  string
	Whole       string `json:"-"`
}

// WhyBackend: куда nginx отдает запросы.
type WhyBackend struct{ Addr, Socket, State, Program, Unit string }

type WhyEvent struct {
	At                 time.Time
	Kind, Unit, Result string
}

// WhyKill: кого ядро остановило из-за памяти. Limit - кончился предел группы, а не память сервера.
type WhyKill struct {
	At          time.Time
	Text, Group string
	Limit       bool
}

type WhyNote struct {
	At   time.Time
	Text string
}

// WhyJob: запуск по расписанию. Who пусто - таймер systemd, Name пусто - программу по команде не узнать.
type WhyJob struct {
	At        time.Time
	Name, Who string
}

type WhyApt struct {
	From, To time.Time
	Text     string
}

type WhyBox struct {
	ID, Name, State   string
	Started, Finished time.Time
	Code              int
	Ports, Addrs      []string
}

type WhyUnread struct{ What, Why string }

func fields(line string, n int) []string {
	f := strings.Split(line, "|")
	for len(f) < n {
		f = append(f, "")
	}
	return f
}

func number(s string) int {
	n, _ := strconv.Atoi(strings.TrimSpace(s))
	return n
}

func moment(s string) time.Time {
	n, err := strconv.ParseInt(strings.TrimSpace(s), 10, 64)
	if err != nil || n <= 0 {
		return time.Time{}
	}
	return time.Unix(n, 0)
}

// ParseWhy читает и оборванный ответ: чего нет, о том сказано в Unread.
func ParseWhy(out string) Why {
	sec := Sections(out)
	_, noSudo := sec["nosudo"]
	w := Why{NoSudo: noSudo, Units: map[string]string{}, Pools: map[string][]string{}, Zone: time.UTC}
	if _, ended := sec["end"]; !ended {
		// Последний начатый раздел тоже мог оборваться.
		whole := len(whyParts)
		for whole > 0 && !has(sec, whyParts[whole-1]) {
			whole--
		}
		for _, p := range whyParts[max(0, whole-1):] {
			if name := whyNames[p]; name != "" {
				w.Unread = append(w.Unread, WhyUnread{name, TooLate})
			}
		}
	}
	w.clock(first(sec["clock"]))
	w.Spent = -1
	if l := first(sec["spent"]); l != "" {
		w.Spent = time.Duration(number(l)) * time.Second
	}
	mem := fields(first(sec["load"]), 4)
	w.Load, _ = strconv.ParseFloat(mem[0], 64)
	w.Cores, w.MemTotal, w.MemFree = number(mem[1]), int64(number(mem[2]))*1024, int64(number(mem[3]))*1024
	for _, lines := range sec {
		for _, l := range lines {
			if f := fields(l, 3); f[0] == "src" && f[2] != "ok" {
				w.Unread = append(w.Unread, WhyUnread{plain(f[1]), f[2]})
			}
		}
	}
	slices.SortFunc(w.Unread, func(a, b WhyUnread) int { return strings.Compare(a.What, b.What) })
	w.Unread = slices.Compact(w.Unread)
	w.web(sec["web"])
	w.conf(sec["conf"])
	w.disks(sec["disk"])
	w.logs(sec["log"])
	w.errors(sec["errors"])
	w.pastErrors(sec["errors"])
	for _, l := range sec["up"] {
		switch f := fields(l, 6); f[0] {
		case "l":
			w.Backends = append(w.Backends, WhyBackend{Addr: plain(f[1]), Socket: f[2], State: f[3], Program: plain(f[4]), Unit: plain(f[5])})
		case "g":
			pool := strings.Fields(plain(f[2]))
			for i, a := range pool {
				if !strings.HasPrefix(a, "unix:") && !ported.MatchString(a) {
					pool[i] = a + ":80"
				}
			}
			w.Pools[plain(f[1])] = pool
		}
	}
	w.units(sec["units"])
	for _, l := range sec["apt"] {
		if f := fields(l, 4); f[0] == "a" {
			w.Apt = append(w.Apt, WhyApt{moment(f[1]), moment(f[2]), plain(f[3])})
		}
	}
	for _, l := range sec["site"] {
		switch f := fields(l, 3); f[0] {
		case "maint":
			w.Closed = append(w.Closed, WhyNote{moment(f[1]), path.Clean(plain(f[2]))})
		case "applog":
			w.AppLogs = append(w.AppLogs, path.Clean(plain(f[1])))
		case "ban":
			w.Bans = append(w.Bans, plain(f[1]))
		}
	}
	w.boxes(sec["docker"])
	return w
}

func has(sec map[string][]string, name string) bool {
	_, ok := sec[name]
	return ok
}

func plain(s string) string { return ui.Plain(strings.TrimSpace(s)) }

func (w *Why) clock(line string) {
	f := fields(line, 3)
	w.Now, w.Boot = moment(f[0]), moment(f[2])
	if t, err := time.Parse("-0700", f[1]); err == nil {
		_, off := t.Zone()
		w.Zone = time.FixedZone("", off)
	}
}

func (w *Why) web(lines []string) {
	w.Port = "unknown"
	for _, l := range lines {
		switch f := fields(l, 3); f[0] {
		case "nginx":
			w.Nginx = f[1] == "yes"
		case "ip":
			w.Addrs = strings.Fields(plain(f[1]))
		case "443":
			w.Port, w.PortBy = f[1], plain(f[2])
		}
	}
}

func (w *Why) conf(lines []string) {
	for _, l := range lines {
		if how, ok := strings.CutPrefix(l, "conf|"); ok {
			w.Conf = how
			continue
		}
		f := strings.Fields(l)
		switch {
		case len(f) > 0 && f[0] == "common":
			w.Shared = true
			w.common = append(w.common, plain(strings.Join(f[1:], " ")))
		case len(f) < 2:
		case f[0] == "block":
			w.Block = f[1]
		case f[0] == "name":
			w.Names = append(w.Names, plain(f[1]))
		case f[0] == "access_log" && f[len(f)-1] == "soft":
			w.SoftLog = true
		case f[0] == "root" && w.Root == "":
			w.Root = plain(f[1])
		case f[0] == "cert" && len(f) == 3:
			w.Certs = append(w.Certs, WhyCert{plain(f[1]), moment(f[2])})
		}
	}
}

func (w *Why) disks(lines []string) {
	at := func(mount string) *WhyDisk {
		i := slices.IndexFunc(w.Disks, func(d WhyDisk) bool { return d.Mount == mount })
		if i < 0 {
			w.Disks = append(w.Disks, WhyDisk{Mount: mount, Free: -1, Inodes: -1})
			i = len(w.Disks) - 1
		}
		return &w.Disks[i]
	}
	for _, l := range lines {
		f := fields(l, 4)
		switch n := int64(number(f[2])); f[0] {
		case "k":
			at(plain(f[1])).Free = n * 1024
		case "i":
			if n > 0 || number(f[3]) == 100 { // у btrfs и overlay число inode не ведется, там нули
				at(plain(f[1])).Inodes = n
			}
		case "logs":
			w.LogsOn = append(w.LogsOn, plain(f[1]))
		}
	}
	w.Disks = slices.DeleteFunc(w.Disks, func(d WhyDisk) bool { return d.Free < 0 })
}

func (w *Why) logs(lines []string) {
	var cur *WhyLog
	windows := 0
	for _, l := range lines {
		f := fields(l, 10)
		if f[0] == "log" {
			w.Logs = append(w.Logs, WhyLog{Path: plain(f[1]), Lines: number(f[2]), Strange: number(f[3]), Sorted: f[4] == "1", Who: map[string]WhyWho{}, Good: map[string]time.Time{}})
			cur = &w.Logs[len(w.Logs)-1]
			if cur.Lines > 0 && !cur.Readable() {
				w.Unread = append(w.Unread, WhyUnread{WhyRequests + " " + cur.Path, "format"})
			}
			continue
		}
		if cur == nil {
			continue
		}
		switch f[0] {
		case "seen":
			cur.Seen, cur.SeenFrom, cur.SeenTil = number(f[1]), moment(f[2]), moment(f[3])
			cur.Recent, cur.Gap, cur.SiteTil = number(f[4]), time.Duration(number(f[5]))*time.Second, moment(f[6])
		case "good":
			cur.Good[f[1]] = moment(f[2])
		case "own":
			cur.Own, cur.OwnLast, cur.OwnHit, cur.OwnCode, cur.Nameless = number(f[1]), moment(f[2]), moment(f[3]), number(f[4]), f[5] == "1"
		case "o":
			cur.Outages = append(cur.Outages, WhyOutage{Of: f[1], From: moment(f[2]), Last: moment(f[3]), Bad: number(f[4]), Inside: number(f[5]), Before: moment(f[6]),
				After: number(f[7]), LastOK: moment(f[8]), Codes: strings.TrimSpace(f[9])})
		case "who":
			cur.Who[f[1]] = WhyWho{number(f[2]), number(f[3]), f[4] == "1"}
		default:
			if slices.Contains(pastLines, f[0]) {
				if f[0] == "ep" || f[0] == "sole" {
					windows++
				}
				cur.past(l, windows)
			}
		}
	}
	if len(w.Logs) > 0 {
		w.Shared = slices.ContainsFunc(w.Logs, func(l WhyLog) bool { return slices.Contains(w.common, l.Path) && (!l.Sorted || !l.Readable()) })
	}
}

func (w *Why) errors(lines []string) {
	for _, l := range lines {
		if at, ok := strings.CutPrefix(l, "cut|"); ok {
			w.CutAt = moment(at)
		}
		if e, ok := errorOf(l); ok {
			w.Errors = append(w.Errors, e)
		}
	}
}

// errorOf: строка "e|первая|последняя|сколько|наша|приложение|текст -> адрес".
func errorOf(l string) (WhyError, bool) {
	f := strings.SplitN(l, "|", 7)
	if len(f) < 7 || f[0] != "e" {
		return WhyError{}, false
	}
	text, addr := f[6], ""
	if i := strings.LastIndex(text, " -> "); i >= 0 {
		text, addr = text[:i], text[i+4:]
	}
	if _, rest, ok := strings.Cut(addr, "://"); ok {
		addr = rest
	}
	if strings.HasPrefix(addr, "unix:") {
		sock, _, _ := strings.Cut(strings.TrimPrefix(addr, "unix:"), ":")
		addr = "unix:" + sock
	} else {
		addr, _, _ = strings.Cut(addr, "/")
	}
	return WhyError{First: moment(f[1]), Last: moment(f[2]), Count: number(f[3]), Mine: f[4] == "1", App: f[5] == "1",
		Text: plain(masked(text, f[5] == "1")), Addr: plain(addr), Whole: plain(text)}, true
}

func (w *Why) units(lines []string) {
	for _, l := range lines {
		f := fields(l, 5)
		switch f[0] {
		case "s":
			w.Units[plain(f[1])] = plain(f[2])
		case "u":
			w.Events = append(w.Events, WhyEvent{moment(f[1]), f[2], plain(f[3]), plain(f[4])})
		case "k":
			if strings.Contains(f[2], "Killed process") {
				w.Kills = append(w.Kills, WhyKill{moment(f[1]), plain(f[2]), plain(f[3]), f[4] == "limit"})
			} else {
				w.Notes = append(w.Notes, WhyNote{moment(f[1]), plain(f[2])})
			}
		case "n":
			w.Emerg = WhyNote{moment(f[1]), plain(f[2])}
		case "j":
			w.Jobs = append(w.Jobs, WhyJob{moment(f[1]), plain(f[2]), plain(f[3])})
		}
	}
	slices.SortStableFunc(w.Events, func(a, b WhyEvent) int { return a.At.Compare(b.At) })
}

func (w *Why) boxes(lines []string) {
	stamp := func(s string) time.Time {
		t, err := time.Parse(time.RFC3339Nano, s)
		if err != nil || t.Year() < 2000 {
			return time.Time{}
		}
		return t
	}
	for _, l := range lines {
		if f := fields(l, 9); f[0] == "x" {
			w.Boxes = append(w.Boxes, WhyBox{ID: plain(f[1]), Name: strings.TrimPrefix(plain(f[2]), "/"), State: plain(f[3]), Started: stamp(f[4]), Finished: stamp(f[5]),
				Code: number(f[6]), Ports: strings.Fields(plain(f[7])), Addrs: strings.Fields(plain(f[8]))})
		}
	}
}

// UnitName: имя юнита или контейнера, которое можно вставить в команду.
func UnitName(s string) bool { return unitName.MatchString(s) && !strings.HasPrefix(s, "-") }
