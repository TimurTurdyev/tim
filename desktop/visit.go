package main

import (
	"bytes"
	"cmp"
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/TimurTurdyev/tim/internal/guard"
	"github.com/TimurTurdyev/tim/internal/oneoff"
	"github.com/TimurTurdyev/tim/internal/paths"
	"github.com/TimurTurdyev/tim/internal/runner"
	"github.com/TimurTurdyev/tim/internal/ui"
	"github.com/TimurTurdyev/tim/report"
)

const (
	visitWord  = "visit" // tim-desktop visit <адрес>: открыть страницу движком Safari, ход - строками JSON
	visitLimit = 25 * time.Second
	visitKeep  = 5  // снимки тяжелые, помнятся только последние сайты
	thinText   = 40 // меньше знаков на странице - смотреть там не на что
	gateText   = 600
	visitCodes = 6        // столько ответов показываем: страница может открывать себя заново без конца
	lineLimit  = 16 << 20 // длиннее строк наши процессы не пишут
)

// Экраны, с которых открывается сайт.
const (
	sideDesk  = "desk"
	sidePhone = "phone"
)

// Беды, у которых нет своего номера в системе.
const (
	failFile  = -1
	failCrash = -2
	failStuck = -3
)

// visitAddress: что открыть; проверочная сборка подставляет свой сервер.
var visitAddress = func(host string) string { return "https://" + host + "/" }

// visitLine: строка отдельного процесса. Code - ответ на переход, Over - экран закончен.
type visitLine struct {
	Side string `json:"side"`
	Code int    `json:"code"`
	Ms   int64  `json:"ms"`
	Over bool   `json:"over"`
	Late bool   `json:"late"`
	Fail int    `json:"fail"`

	Title    string   `json:"title"`
	Host     string   `json:"host"`
	Text     int      `json:"text"`
	Images   int      `json:"images"`
	Broken   int      `json:"broken"`
	Wide     int      `json:"wide"`
	Viewport bool     `json:"viewport"`
	First    int64    `json:"first"`
	Full     int64    `json:"full"`
	Captcha  bool     `json:"captcha"`
	Errors   []string `json:"errors"`
	Failed   int      `json:"failed"`
	Shot     string   `json:"shot"`
}

// visitSide: сайт с одного экрана, готовый к показу.
type visitSide struct {
	Side  string       `json:"side"`
	Busy  bool         `json:"busy"`
	Codes []int        `json:"codes,omitempty"` // первые и последний
	Moves int          `json:"moves,omitempty"` // сколько ответов было всего
	Level report.Level `json:"level"`
	Text  string       `json:"text"`
	Rows  []oneoff.Row `json:"rows,omitempty"`
	Shot  string       `json:"shot,omitempty"` // номер снимка

	line visitLine
}

// visit: сайт глазами посетителя.
type visit struct {
	Host  string      `json:"host"`
	Busy  bool        `json:"busy"`
	Ended int64       `json:"ended,omitempty"`
	Error string      `json:"error,omitempty"`
	Sides []visitSide `json:"sides,omitempty"`

	shots map[string][]byte
}

// liveVisits живут в памяти окна. Идет всегда один заход: новый останавливает прежний.
type liveVisits struct {
	tell func()
	open func(ctx context.Context, address string, each func(visitLine)) error

	mu   sync.Mutex
	list []*visit // последние сверху
	stop context.CancelFunc
	run  int
	last int // номер последнего снимка
}

func newLiveVisits(tell func()) *liveVisits { return &liveVisits{tell: tell, open: visitApart} }

// visitApart: страница открывается в отдельном процессе. Чужие скрипты живут вдали от окна, а вместе с процессом пропадают
// cookie и все остальное.
func visitApart(ctx context.Context, address string, each func(visitLine)) error {
	self, err := os.Executable()
	if err != nil {
		return err
	}
	return runner.StreamUntil(ctx, visitLimit+10*time.Second, paths.Home(), nil, &jsonLines[visitLine]{each: each}, self, visitWord, address)
}

func (l *liveVisits) start(host string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.halt()
	v := &visit{Host: host, Busy: true, shots: map[string][]byte{}, Sides: []visitSide{{Side: sideDesk, Busy: true}, {Side: sidePhone, Busy: true}}}
	l.list = slices.DeleteFunc(l.list, func(o *visit) bool { return o.Host == host })
	l.list = slices.Insert(l.list, 0, v)
	l.list = l.list[:min(len(l.list), visitKeep)]
	ctx, stop := context.WithTimeout(context.Background(), visitLimit+15*time.Second)
	l.stop = stop
	mine := l.run
	change := func(do func()) {
		l.mu.Lock()
		defer l.mu.Unlock()
		if l.run == mine {
			do()
			l.tell()
		}
	}
	go func() {
		defer stop()
		err := l.open(ctx, visitAddress(host), func(m visitLine) { change(func() { l.take(v, m) }) })
		change(func() {
			v.Busy, v.Ended = false, now()
			whole := !slices.ContainsFunc(v.Sides, func(s visitSide) bool { return s.Busy })
			for i := range v.Sides {
				v.Sides[i].Busy = false
			}
			if err != nil && !whole {
				v.Error = "браузер не доработал: " + ui.Plain(ui.ShortErr(err))
			} else if !whole {
				v.Error = "браузер закрылся раньше времени"
			}
		})
	}()
	l.tell()
}

// take зовется под замком.
func (l *liveVisits) take(v *visit, m visitLine) {
	i := slices.IndexFunc(v.Sides, func(s visitSide) bool { return s.Side == m.Side })
	if i < 0 {
		return
	}
	s := &v.Sides[i]
	if !m.Over {
		s.Moves++
		s.Codes = append(slices.Clone(s.Codes[:min(len(s.Codes), visitCodes-1)]), m.Code)
		return
	}
	if raw, err := base64.StdEncoding.DecodeString(m.Shot); err == nil && len(raw) > 0 {
		l.last++
		s.Shot = strconv.Itoa(l.last)
		v.shots[s.Shot] = raw
	}
	m.Shot = ""
	s.Busy, s.line = false, m
}

// halt зовется под замком: незаконченный заход пропадает целиком.
func (l *liveVisits) halt() {
	if l.stop != nil {
		l.stop()
	}
	l.run++
	l.list = slices.DeleteFunc(l.list, func(v *visit) bool { return v.Busy })
}

func (l *liveVisits) end() {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.halt()
	l.tell()
}

// others: открыли карточку host, заход на другой сайт уже не виден.
func (l *liveVisits) others(host string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if slices.ContainsFunc(l.list, func(v *visit) bool { return v.Busy && v.Host != host }) {
		l.halt()
		l.tell()
	}
}

// drop забывает сайт, пустое имя - все.
func (l *liveVisits) drop(host string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if host == "" || slices.ContainsFunc(l.list, func(v *visit) bool { return v.Busy && v.Host == host }) {
		l.halt()
	}
	l.list = slices.DeleteFunc(l.list, func(v *visit) bool { return host == "" || v.Host == host })
	l.tell()
}

// see: копия для страницы. g - защита, которую встретила разовая проверка.
func (l *liveVisits) see(host string, g *guard.Seen) *visit {
	l.mu.Lock()
	defer l.mu.Unlock()
	i := slices.IndexFunc(l.list, func(v *visit) bool { return v.Host == host })
	if i < 0 {
		return nil
	}
	out := *l.list[i]
	out.shots, out.Sides = nil, slices.Clone(out.Sides)
	for i := range out.Sides {
		if s := &out.Sides[i]; s.line.Over {
			s.Level, s.Text = s.judge(g)
			s.Rows = s.rows(host)
		}
	}
	return &out
}

func (l *liveVisits) shot(id string) []byte {
	l.mu.Lock()
	defer l.mu.Unlock()
	for _, v := range l.list {
		if raw := v.shots[id]; raw != nil {
			return raw
		}
	}
	return nil
}

func (l *liveVisits) api(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/visit/shot", func(w http.ResponseWriter, r *http.Request) {
		raw := l.shot(r.URL.Query().Get("id"))
		if raw == nil {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "image/jpeg")
		w.Header().Set("Cache-Control", "no-store")
		_, _ = w.Write(raw)
	})
}

// judge: увидел бы посетитель сайт.
func (s *visitSide) judge(g *guard.Seen) (report.Level, string) {
	m, code := s.line, 0
	if len(s.Codes) > 0 {
		code = s.Codes[len(s.Codes)-1]
	}
	switch {
	case m.Fail != 0:
		return report.Bad, "Не открылся: " + visitTrouble(m.Fail)
	case s.gate(g, code):
		return report.Info, "Защита просит человека пройти капчу, дальше браузер не пошел"
	case code >= 500:
		return report.Bad, fmt.Sprintf("Сервер ответил ошибкой %d", code)
	case code == http.StatusNotFound || code == http.StatusGone:
		return report.Warn, fmt.Sprintf("По главному адресу страницы нет: код %d", code)
	case code >= 400:
		return report.Warn, fmt.Sprintf("Браузер тоже не пустили: код %d", code)
	case code == 0:
		return report.Warn, "Сайт не ответил за " + ui.Short(visitLimit)
	case m.Text < thinText && m.Images == 0:
		return report.Warn, "Ответ пришел, но страница пустая"
	case s.Codes[0] >= 400 || g != nil:
		return report.OK, "Открывается: защита проверила браузер и пустила"
	}
	return report.OK, "Открывается"
}

// gate: дальше капчи браузер не прошел. На обычной странице она стоит у формы и ничему не мешает.
func (s *visitSide) gate(g *guard.Seen, code int) bool {
	return s.line.Captcha && (code >= 400 || g != nil && s.line.Text < gateText)
}

func (s *visitSide) rows(host string) []oneoff.Row {
	m := s.line
	var out []oneoff.Row
	add := func(id, name string, l report.Level, text, note string) {
		out = append(out, oneoff.Row{ID: s.Side + "-" + id, Name: name, State: oneoff.Found, Level: l, Text: text, Note: note})
	}
	if len(s.Codes) > 0 {
		var list []string
		for _, c := range s.Codes {
			list = append(list, strconv.Itoa(c))
		}
		if s.Moves > len(s.Codes) {
			add("codes", "Ответы", report.Warn, fmt.Sprintf("%d, последний %s", s.Moves, list[len(list)-1]), "Страница раз за разом открывает себя заново")
		} else {
			add("codes", "Ответы", report.Info, strings.Join(list, ", потом "), "")
		}
	}
	if m.Fail != 0 {
		return out
	}
	note := ""
	if m.First > 0 && m.Full > 0 {
		note = fmt.Sprintf("Сама страница: первый байт %d мс, загрузка %s", m.First, briefly(m.Full))
	}
	if m.Late {
		add("time", "Загрузка", report.Warn, "Страница видна, но загрузка за 10 с не кончилась", "Что-то на ней отвечает очень долго или держит соединение")
	} else {
		add("time", "Готова за", report.Info, seconds(m.Ms), note)
	}
	if t := strings.TrimSpace(ui.Plain(m.Title)); t != "" {
		add("title", "Заголовок", report.Info, t, "")
	}
	if to := strings.TrimSuffix(m.Host, ":443"); to != "" && to != host {
		add("host", "Адрес", report.Info, "открылся "+oneoff.Show(ui.Plain(to)), "")
	}
	if m.Images > 0 {
		l, text := report.OK, strconv.Itoa(m.Images)
		if m.Broken > 0 {
			l, text = report.Warn, fmt.Sprintf("%d, не загрузились %d", m.Images, m.Broken)
		}
		add("images", "Картинки", l, text, "")
	}
	if m.Failed > 0 {
		var l []string
		for _, e := range m.Errors {
			if e = ui.Plain(e); e == "Script error." {
				e = "в скрипте с другого сайта, подробностей браузер не дает"
			}
			if !slices.Contains(l, e) {
				l = append(l, e)
			}
		}
		add("errors", "Скрипты", report.Warn, ui.Count(m.Failed, "ошибка", "ошибки", "ошибок"), strings.Join(l, "; "))
	}
	if s.Side == sidePhone {
		switch {
		case !m.Viewport:
			add("wide", "Телефон", report.Warn, "Сайт не говорит, что умеет узкий экран", "Нет тега viewport: телефон покажет страницу мелко, как на компьютере")
		case m.Wide > 1:
			add("wide", "Телефон", report.Warn, fmt.Sprintf("Страница шире экрана на %d точек", m.Wide), "Ее придется двигать вбок")
		default:
			add("wide", "Телефон", report.OK, "По ширине помещается", "")
		}
	}
	return out
}

func briefly(ms int64) string {
	if ms < 1000 {
		return fmt.Sprintf("%d мс", ms)
	}
	return seconds(ms)
}

func seconds(ms int64) string {
	return strings.Replace(strconv.FormatFloat(float64(ms)/1000, 'f', 1, 64), ".", ",", 1) + " с"
}

// visitTrouble: причина по номеру NSURLError.
func visitTrouble(code int) string {
	switch {
	case code == failFile:
		return "вместо страницы пришел файл"
	case code == failCrash:
		return "страница уронила браузер"
	case code == failStuck:
		return "страница зависла, ее скрипт не дает браузеру работать"
	case code <= -1200 && code >= -1206:
		return "сертификат не принят или нет защищенного соединения"
	case code == -1022:
		return "сайт отправил на адрес без https"
	case code == -1007:
		return "перенаправления идут по кругу"
	}
	return cmp.Or(map[int]string{-1001: "нет ответа " + ui.Short(visitLimit), -1003: "имя не нашлось в DNS", -1004: "сервер не принял соединение", -1005: "сервер оборвал соединение",
		-1009: "нет сети"}[code], fmt.Sprintf("ошибка сети %d", code))
}

// jsonLines разбирает вывод процесса: по записи на строку, незнакомое и слишком длинное пропускается.
type jsonLines[T any] struct {
	rest []byte
	each func(T)
	over bool // остаток строки уже не нужен
}

func (l *jsonLines[T]) Write(b []byte) (int, error) {
	l.rest = append(l.rest, b...)
	for {
		i := bytes.IndexByte(l.rest, '\n')
		if i < 0 {
			if l.over = l.over || len(l.rest) > lineLimit; l.over {
				l.rest = nil
			}
			return len(b), nil
		}
		if l.over {
			l.over, l.rest = false, l.rest[i+1:]
			continue
		}
		var m T
		if json.Unmarshal(l.rest[:i], &m) == nil {
			l.each(m)
		}
		l.rest = l.rest[i+1:]
	}
}
