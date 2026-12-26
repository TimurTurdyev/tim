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
	Root        WhyPath
	File        WhyPath // что должно открыться по настройке, которая лежит на диске
	Said        WhyPath // что искал сам веб-сервер, отвечая tim
	NoPage      string  // самой страницы ошибки на диске тоже нет
	Index       string  // главная страница в Root; пусто - нет ни одной из тех, что названы в настройке
	Below       string  // она же, но в папке глубже
	Other       string  // она же, но под именем, которого в настройке нет
	Alike       string  // то же имя, но другими буквами: большими или маленькими
	Near        []string
	Slash       bool   // путь обрывается на файле: в адресе после имени файла еще косая черта
	App         string // wordpress, laravel, symfony, bitrix, spa
	StaleRoutes bool   // кэш маршрутов Laravel старше самих маршрутов
	Moves       []WhyMove
	ConfAt      time.Time // когда менялась настройка
	ConfFile    string
	WebAt       time.Time // с какого времени веб-сервер работает с нынешней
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
		case "conf":
			l.ConfAt, l.WebAt, l.ConfFile = moment(f[1]), moment(f[2]), plain(f[3])
		}
	}
}
