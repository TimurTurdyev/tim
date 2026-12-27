package srvinfo

import (
	"path"
	"strings"
	"time"

	"github.com/TimurTurdyev/tim/internal/ui"
)

// Что лежит по пути на диске.
const (
	PathOK     = "ok"
	PathDir    = "dir"
	PathNone   = "none"   // нет, начиная с части Part
	PathLink   = "link"   // Part - ссылка, а того, на что она указывает, нет
	PathEmpty  = "empty"  // папка пуста
	PathFile   = "file"   // вместо папки файл
	PathShut   = "shut"   // есть, но tim прочитать не дали
	PathDenied = "denied" // папка выше закрыта для tim, и есть ли он, не видно
)

// Чем в настройке кончается путь адреса.
const (
	ByReturn   = "return"
	ByInternal = "internal"
	ByTry      = "try"  // последнее слово try_files - код
	ByFile     = "file" // файл с диска
	ByPHP      = "php"
	ByProxy    = "proxy"
	ByPage     = "page" // файла нет, и error_page передает запрос приложению
	ByKept     = "kept" // то же, но без знака =, и код остается прежним, что бы приложение ни ответило
	ByHide     = "hide" // файл есть, но веб-серверу велено его прятать
)

// Почему адрес не дошел до index.php в Apache.
const (
	FrontOverride = "override" // .htaccess есть, но AllowOverride его не разрешает
	FrontModule   = "module"   // не включен mod_rewrite
	FrontEngine   = "engine"   // правила есть, но не включены
	FrontNone     = "none"     // .htaccess нет
	FrontRules    = "rules"    // .htaccess есть, а таких правил в нем нет
)

// WhyLost: почему страницы может не быть - что говорит настройка веб-сервера и что лежит на диске.
type WhyLost struct {
	Place       string // образец location, который отвечает за страницу; пусто - ни один
	How         string // пусто - по настройке не понять
	Code        int    // у ByReturn
	If          []int  // коды от return, которые стоят под условием: сработало ли оно, по настройке не видно
	Page        string // своя страница ошибки по настройке
	Alias       string // alias этого location
	Folder      bool   // try_files смотрит и на папку
	Strict      bool   // запрос идет приложению, только если файл File есть
	OwnLog      bool   // у этого location свой журнал запросов или его нет
	OwnErrors   bool   // то же с журналом ошибок
	Swapped     bool   // код или страницу ошибки приложения мог подменить сам веб-сервер
	Root        WhyPath
	File        WhyPath // что должно открыться по настройке, которая лежит на диске
	Said        WhyPath // что искал сам веб-сервер, отвечая tim
	NoPage      string  // самой страницы ошибки на диске тоже нет
	Index       string  // главная страница в Root; пусто - нет ни одной из тех, что названы в настройке
	Below       string  // она же, но в папке глубже
	Other       string  // она же, но под именем, которого в настройке нет
	Alike       string  // то же имя, но другими буквами: большими или маленькими
	Near        []string
	Rule        string   // директива Apache, которая дала отказ
	RuleIn      string   // в каком она .htaccess; пусто - в общей настройке
	Front       []string // чего не хватает, чтобы адрес дошел до index.php
	FrontIn     string   // о каком .htaccess речь
	Spare       string   // рядом лежит похожий на него файл
	Hidden      string   // файл страницы лежит в папке сайта, но адрес забрал Alias
	Slash       bool     // путь обрывается на файле: в адресе после имени файла еще косая черта
	App         string   // wordpress, laravel, symfony, bitrix, spa
	StaleRoutes bool     // кэш маршрутов Laravel старше самих маршрутов
	Moves       []WhyMove
	ConfAt      time.Time // когда менялась настройка
	ConfFile    string
	ConfSoft    bool      // у файла настройки новое только время записи: могли сменить и одни права
	WebAt       time.Time // с какого времени веб-сервер работает с нынешней; пусто - не узнать

	// Остальное бывает только от Caddy.
	To       []string // кому отдан запрос
	OneOf    bool     // ответил кто-то из To, а кто именно, по настройке не видно
	Sent     string   // какой адрес получило приложение, если его начало Caddy отрезал
	Erred    bool     // у ByReturn: директива error, а не respond
	Worded   bool     // у ByReturn: вместе с кодом отдается и текст
	Homeless bool     // папка сайта в настройке не названа
	Entry    bool     // File - не сама страница, а общий вход из try_files, через который открываются все адреса без своего файла
	Ruled    bool     // файла нет, и на этот случай в настройке стоит respond или error
	Gate     bool     // To - служба входа; To пуст - она есть где-то на пути запроса
	While    string   // правило действует, пока этот файл есть на диске или, при Absent, пока его нет
	Absent   bool
	Barred   string // что на диске закрыто для самого Caddy
	Dropped  string // чего в файле настройки уже нет, хотя Caddy с этим работает
	Top      bool   // try_files ищет папку, но саму папку сайта новый Caddy так не находит
}

// WhyPath: путь на диске. State пусто - не проверяли.
type WhyPath struct{ State, Path, Part, To string }

// Missing: на диске этого точно нет.
func (p WhyPath) Missing() bool { return p.State == PathNone || p.State == PathLink }

// WhyMove: когда менялись файлы сайта. What: link - переставлена ссылка, dir - менялась папка сайта, in - папка, где лежала
// страница, иначе действие git.
type WhyMove struct {
	At         time.Time
	What, Path string
}

// caddy: пометки, которые ставит разбор настройки Caddy.
func (l *WhyLost) caddy(f []string) {
	has := func(mark string) bool { return strings.Contains(f[6], mark) }
	l.OneOf, l.Erred, l.Worded, l.Homeless = has("o"), has("r"), has("b"), has("w")
	l.Entry, l.Ruled, l.Gate, l.Swapped = has("g"), has("n"), has("t"), has("x")
	if l.How != ByProxy && l.How != "" {
		return
	}
	for _, to := range strings.Fields(f[2]) {
		l.To = append(l.To, plain(to))
	}
	if l.Alias = ""; has("c") {
		l.Sent = plain(f[4])
	}
}

func (w *Why) lost(lines []string) {
	l := &w.Lost
	on := func(f []string) WhyPath {
		p := WhyPath{State: f[0], Path: path.Clean(ui.Plain(f[1])), To: plain(f[3])}
		if f[2] != "" {
			p.Part = path.Clean(ui.Plain(f[2]))
		}
		if p.State == PathDir { // третьим словом здесь главная страница этой папки
			p.Part = plain(f[2])
		}
		return p
	}
	for _, line := range lines {
		switch f := fields(line, 7); f[0] {
		case "loc":
			f = strings.SplitN(line, "|", 10) // в образце бывает и сам знак "|"
			if len(f) < 10 {
				continue
			}
			l.How, l.Alias, l.Page, l.Place = f[1], plain(f[4]), strings.TrimPrefix(plain(f[8]), "="), plain(f[9])
			for _, code := range strings.Fields(f[7]) {
				l.If = append(l.If, number(code))
			}
			switch l.How {
			case "?":
				l.How = ""
			case ByReturn:
				l.Code = number(f[2])
			}
			l.OwnLog, l.OwnErrors = strings.Contains(f[6], "a"), strings.Contains(f[6], "e")
			l.Strict, l.Folder = strings.Contains(f[6], "s"), strings.Contains(f[6], "d")
			if l.Swapped = w.Web == Apache && strings.Contains(f[6], "o"); w.Web == Caddy {
				l.caddy(f)
			}
		case "rule":
			if f = strings.SplitN(line, "|", 3); len(f) == 3 {
				l.RuleIn, l.Rule = plain(f[1]), masked(plain(f[2]), false)
				if long := []rune(l.Rule); len(long) > 200 {
					l.Rule = string(long[:200]) + "..."
				}
			}
		case "front":
			l.Front, l.FrontIn = strings.Fields(f[1]), path.Clean(ui.Plain(f[2]))
		case "spare":
			l.Spare = plain(f[1])
		case "hidden":
			l.Hidden = path.Clean(ui.Plain(f[1]))
		case "root":
			l.Root = on(f[1:])
		case "file":
			l.File = on(f[1:])
		case "err":
			l.Said = on(f[1:])
		case "nopage":
			l.NoPage = path.Clean(ui.Plain(f[1]))
		case "index":
			if f[1] != "none" {
				l.Index = plain(f[1])
			}
		case "below":
			l.Below = plain(f[1])
		case "other":
			l.Other = plain(f[1])
		case "case":
			l.Alike = plain(f[1])
		case "near":
			l.Near = append(l.Near, plain(f[1]))
		case "app":
			l.App = f[1]
		case "slash":
			l.Slash = true
		case "routes":
			l.StaleRoutes = true
		case "dep":
			if at := moment(f[1]); !at.IsZero() {
				l.Moves = append(l.Moves, WhyMove{at, plain(f[2]), plain(f[3])})
			}
		case "bar":
			l.Barred = path.Clean(ui.Plain(f[1]))
		case "drop":
			l.Dropped = plain(f[1])
		case "while":
			l.While, l.Absent = path.Clean(ui.Plain(f[2])), f[1] == "no"
		case "top":
			l.Top = true
		case "conf":
			l.ConfAt, l.WebAt, l.ConfFile = moment(f[1]), moment(f[2]), plain(f[3])
			l.ConfSoft = f[4] == "?"
		}
	}
}
