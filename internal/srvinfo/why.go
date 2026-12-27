package srvinfo

import "time"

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
	Partial  = "partly"  // понято не все
	Mixed    = "shared"  // в общем журнале ошибок не видно, чья это
)

// WhyRequests и WhyErrors: так в Unread названы журналы веб-сервера, дальше бывает путь.
const (
	WhyRequests = "журнал запросов"
	WhyErrors   = "журнал ошибок"
)

// Какие веб-серверы tim понимает.
const (
	Nginx  = "nginx"
	Apache = "apache"
	Caddy  = "caddy"
)

// Main и Any: чьи ответы посчитаны - главной или любых страниц.
const (
	Main = "r"
	Any  = "p"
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

	Web         string   // чей это веб-сервер: Nginx, Apache, Caddy; пусто - никакого из них нет
	WebOn       bool     // он работает
	WebUnit     string   // его служба: nginx, apache2, httpd, caddy
	Addrs       []string // адреса самого сервера
	Port        string   // 443: listen, silent, unknown
	PortBy      string   // кто держит 443
	Queue, Room int      // сколько соединений ждет на 443 и сколько там помещается
	Emerg       WhyNote  // почему веб-сервер не запустился
	Reload      WhyNote  // последняя перезагрузка настройки не прошла, и веб-сервер работает с прежней
	Refused     WhyRefused
	SelfCode    string   // этой странице веб-сервер сам отвечает таким кодом: так задано в его настройке
	SelfMaybe   []string // а такими - при условии, которое отсюда не проверить; any - любым
	Hurt        int      // сколько других посетителей получили ту же ошибку за последние две минуты, по журналу ошибок
	Odd         int      // сколько ошибок вызвали испорченные запросы: сайт тут ни при чем
	Jobs        []WhyJob // что запускалось по расписанию не чаще 12 раз за это время
	Conf        string   // files - прочитан целиком; part, none - нет
	Unnamed     bool     // у этого блока Apache нет ServerName, и имя в Names - имя самой машины
	Block       string   // как веб-сервер узнал сайт: exact, wild, regex; default - своего блока нет, plain - он есть, но без https
	Names       []string
	Shared      bool                // журнал запросов общий с другими сайтами, и строки по сайтам не разобрать
	common      []string            // журналы, куда пишут и другие сайты
	SoftLog     bool                // в журнал запросов попадает не все или не сразу
	Pools       map[string][]string // upstream: имя - адреса
	ErrorsSince time.Time           // первая прочитанная запись журнала ошибок; пусто - записей нет или о ней не спрашивали
	CutAt       time.Time           // последняя запись журнала ошибок, которую веб-сервер обрезал: чья она, не видно
	Certs       []WhyCert
	Root        string
	Index       []string // какие главные страницы лежат в папке, где Apache их не нашел
	Entries     int      // сколько в ней всего файлов; меньше нуля - не смотрели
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
	Lost        WhyLost // только если страница ответила 403, 404 или 410
	Watch       WhyWatch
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
	Past              *WhyPast  // только если спрашивали о прошлом
	PageSince         time.Time // с какого времени журнал помнит страницу, если спрашивали о 404
	PageAsked         int       // сколько раз ее открывали за это время, кроме tim
	Links             []WhyLink // откуда на нее приходят
	Timed             bool      // в строках есть время ответа. Дальше - только если спрашивали о медленном или о прошлом
	OwnTook           time.Duration
	Slow              []WhyPace // страницы, которые чаще всего собирались долго
}

// WhyPace: страница, которая бывает медленной: сколько раз ее открывали, сколько из них долго и сколько это заняло всего.
type WhyPace struct {
	Page        string
	Asked, Slow int
	Took, Worst time.Duration
	Last        time.Time
}

// WhyLink: откуда приходят на страницу, которой нет: страница этого же сайта или имя чужого. People - сколько разных адресов.
type WhyLink struct {
	Page, Site string
	People     int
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

// WhyError: одинаковые строки журнала ошибок. Mine - ее вызвал запрос tim, App - текст написал не веб-сервер, а приложение.
// Near - похожа на нашу по времени, но кто ее вызвал, в журнале нет. Late - ее записали, когда уже собирали страницу ошибки.
// Whole - строка до чистки: по ней только ищут причину, показывать ее нельзя.
type WhyError struct {
	First, Last time.Time
	Count       int
	Mine, App   bool
	Near, Late  bool
	Text, Addr  string
	Whole       string `json:"-"`
}

// WhyBackend: куда веб-сервер отдает запросы. Full - соединений там ждет больше, чем помещается в очередь, Waits - столько
// запросов прямо сейчас без ответа.
type WhyBackend struct {
	Addr, Socket, State, Program, Unit string
	Full                               bool
	Waits                              int
}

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
