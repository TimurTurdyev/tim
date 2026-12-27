package srvinfo

import (
	"maps"
	"path"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/TimurTurdyev/tim/internal/ui"
)

// Чем кончилась съемка. WatchOurs - узнали, где на сервере был наш запрос.
const (
	WatchOurs   = "ours"
	WatchKept   = "kept"   // то же, но запрос к приложению остался, когда соединение с tim закрылось: он наш, если tim ответа не дождался
	WatchMany   = "many"   // под него подходят несколько
	WatchNone   = "none"   // не подходит ни один
	WatchLost   = "lost"   // подходящие были, но кончились раньше нашего
	WatchCrowd  = "crowd"  // с нашего адреса пришли сразу несколько
	WatchShort  = "short"  // повторный запрос кончился быстро
	WatchUnseen = "unseen" // с нашего адреса никто не пришел
	WatchArch   = "arch"   // смотреть нечем: незнакомый процессор или нет часов
)

// Чем занят запрос в одном снимке. Остальное - название службы, чьего ответа ждут: mysql, redis, dns и другие.
const (
	Queued    = "queue" // ждет, пока освободится процесс
	Elsewhere = "far"   // его выполняет приложение на другом сервере или в контейнере
	Dialing   = "dial"  // не соединиться
	OnCPU     = "cpu"
	OnDisk    = "disk"
	Asleep    = "sleep"
	Locked    = "lock"
	Session   = "session"
	RedisLock = "redis-lock" // короткие паузы и вопросы к Redis: так ждут замка
	Child     = "child"
	Itself    = "self" // сайт открыл сам себя
	Outer     = "net"  // другая служба, по порту ее не узнать
	ToClient  = "client"
	Shared    = "app" // его выполняет процесс, который отвечает сразу многим: чем он занят, о нашем запросе не говорит
)

// WhyWatch: чем был занят сервер, пока tim открывал страницу еще раз.
type WhyWatch struct {
	End    string // пусто - съемки не было
	Kept   bool   // остались запросы к PHP: если tim не дождался ответа, наш среди них
	Where  string // на каком из своих адресов приложение приняло наш запрос
	Lasted time.Duration
	Ticks  []WhyTick
	Queue  []WhyQueue
	Busy   map[string]int // пока наш запрос ждал в очереди: чем заняты процессы этого пула
	Pool   WhyPool
	Stuck  WhyStuck
	System WhySystem
}

// WhyTick: наш запрос в одном снимке. Doing - чем занят, With - с кем, Program - программа на том конце, если она здесь.
type WhyTick struct {
	At               time.Duration // от запуска сервера
	PID, Threads     int
	Name             string // программа, которая выполняет запрос
	Doing            string
	With, Program    string
	Sent             time.Duration // сколько назад процесс спросил о чем-то по этому соединению; для сокета в файле ss этого не говорит
	CPU              time.Duration // сколько процессора процесс потратил всего
	Faults, Switches int           // страниц с диска и добровольных переключений, тоже всего
}

// WhyQueue: очередь к процессам приложения. Busy - сколько из них заняты, Held - сколько стоит без дела на открытом
// соединении с веб-сервером, All - сколько всего; ноль - неизвестно.
type WhyQueue struct{ Waiting, Busy, All, Held int }

// WhyPool: настройка пула PHP. SlowFrom пусто - журнал медленных запросов выключен.
type WhyPool struct {
	Name, Mode        string
	Max               int
	SlowFrom, SlowLog string
}

// WhyStuck: журнал медленных запросов PHP. Here - где застрял наш запрос, Places - где чаще всего застревали за сутки.
type WhyStuck struct {
	Count  int
	Since  time.Time
	Here   string
	Places []WhyPlace
}

type WhyPlace struct {
	Count int
	Last  time.Time
	Where string
}

// WhySystem: что за время съемки было с самим сервером. Меньше нуля - неизвестно. Доли - от времени съемки.
type WhySystem struct {
	CPU         float64 // занято процессоров
	IO, Memory  float64 // сколько времени кто-то ждал диска и памяти
	Starved     float64 // и процессора
	SwappedBack int     // страниц прочитано из подкачки
}

func (w *Why) watch(lines []string) {
	x, at := &w.Watch, map[string]int{}
	for _, l := range lines {
		f := fields(l, 15)
		switch f[0] {
		case "watch":
			x.End, x.Lasted, x.Kept = f[1], seconds(f[3]), number(f[5]) > 0
		case "w":
			t := WhyTick{At: seconds(f[2]), Doing: f[3], PID: number(f[4]), Name: plain(f[5]), Threads: number(f[7]), With: plain(f[9]), Program: plain(f[10]), Sent: time.Duration(number(f[11])) * time.Millisecond,
				CPU: time.Duration(number(f[12])) * 10 * time.Millisecond, Faults: number(f[13]), Switches: number(f[14])}
			if t.Doing == "work" {
				t.Doing = f[8]
			}
			if t.Doing == Elsewhere {
				at[t.With]++
			}
			x.Ticks = append(x.Ticks, t)
		case "q":
			at[plain(f[2])]++
			x.Queue = append(x.Queue, WhyQueue{number(f[3]), number(f[5]), number(f[6]), number(f[7])})
		case "b":
			if x.Busy == nil {
				x.Busy = map[string]int{}
			}
			x.Busy[f[1]] += number(f[3])
		case "pool":
			x.Pool = WhyPool{Name: plain(f[1]), Mode: plain(f[2]), Max: number(f[3]), SlowFrom: plain(f[4])}
			if x.Pool.SlowFrom == "0" || x.Pool.SlowFrom == "0s" {
				x.Pool.SlowFrom = ""
			}
			if log := plain(f[5]); strings.HasPrefix(log, "/") {
				x.Pool.SlowLog = path.Clean(log)
			}
		case "stuck":
			x.Stuck.Count, x.Stuck.Since = number(f[1]), moment(f[2])
		case "here":
			x.Stuck.Here = place(f[1], f[2])
		case "at":
			x.Stuck.Places = append(x.Stuck.Places, WhyPlace{number(f[1]), moment(f[2]), place(f[3], f[4])})
		case "sys":
			part := func(s string) float64 {
				if us, err := strconv.ParseFloat(s, 64); err == nil && us >= 0 && seconds(f[1]) > 0 {
					return us / 1e6 / seconds(f[1]).Seconds()
				}
				return -1
			}
			x.System = WhySystem{CPU: float64(number(f[2])) / 100, IO: part(f[3]), Memory: part(f[4]), Starved: part(f[5]), SwappedBack: number(f[6])}
		}
	}
	for _, addr := range slices.Sorted(maps.Keys(at)) {
		if at[addr] > at[x.Where] {
			x.Where = addr
		}
	}
}

// place: "query() в /srv/shop/lib.php:3".
func place(function, file string) string {
	if file = ui.Plain(file); file == "" {
		return plain(function)
	}
	return plain(function) + " в " + path.Clean(file)
}

func seconds(s string) time.Duration {
	v, err := strconv.ParseFloat(strings.TrimSpace(s), 64)
	if err != nil {
		return 0
	}
	return time.Duration(v * float64(time.Second))
}
