package srvinfo

import (
	"cmp"
	"slices"
	"strings"
	"time"
)

// pastLines: как начинаются строки о прошлом в разделе журнала запросов.
var pastLines = []string{"since", "quiet", "boot", "stray", "ep", "sole"}

// WhyPast: что журнал запросов помнит о прошлых сбоях.
type WhyPast struct {
	Since     time.Time // первая строка журнала
	Episodes  []WhyEpisode
	More      int // сбоев раньше первого из Episodes
	Stray     int // отдельные ошибки, которые в сбой не складываются
	StrayFrom time.Time
	StrayLast time.Time
	Quiet     []WhySpan // запросы шли каждую минуту, а тут тишина
	Boot      WhySpan   // последний запрос до перезагрузки сервера и первый после
}

// WhySpan: от последнего ответа до первого нового.
type WhySpan struct{ From, To time.Time }

// WhyEpisode: один прошлый сбой. End пусто - хорошего ответа после него еще не было.
type WhyEpisode struct {
	From, Last, End, Before time.Time
	Bad, Good               int // ответы от первой ошибки до последней
	Codes                   map[int]int
	Clients, Pages          int    // с разных адресов и о разных страницах
	Home                    bool   // ошибкой отвечала и главная
	Sole                    bool   // не открывалась одна страница, остальной сайт работал
	Page                    string // какая; пусто, если ее открывали меньше трех посетителей: в адресе бывает личное
	Errors                  []WhyError
	window                  int
}

// Code: чем чаще всего отвечал сайт.
func (e WhyEpisode) Code() (code int) {
	for c, n := range e.Codes {
		if n > e.Codes[code] || n == e.Codes[code] && c < code {
			code = c
		}
	}
	return code
}

func codesOf(s string) map[int]int {
	out := map[int]int{}
	for _, f := range strings.Fields(s) {
		c, n, _ := strings.Cut(f, ":")
		out[number(c)] += number(n)
	}
	return out
}

// past: одна строка о прошлом из журнала запросов. window - каким по счету был этот сбой: так скрипт называет его и в журнале ошибок.
func (l *WhyLog) past(line string, window int) {
	f := fields(line, 12)
	if l.Past == nil {
		l.Past = &WhyPast{}
	}
	switch p := l.Past; f[0] {
	case "since":
		p.Since = moment(f[1])
	case "quiet":
		p.Quiet = append(p.Quiet, WhySpan{moment(f[1]), moment(f[2])})
	case "boot":
		p.Boot = WhySpan{moment(f[1]), moment(f[2])}
	case "stray":
		p.Stray, p.StrayFrom, p.StrayLast, p.More = number(f[1]), moment(f[2]), moment(f[3]), number(f[4])
	case "ep":
		p.Episodes = append(p.Episodes, WhyEpisode{From: moment(f[1]), Last: moment(f[2]), End: moment(f[3]), Before: moment(f[4]), Bad: number(f[5]), Good: number(f[6]),
			Codes: codesOf(f[7]), Clients: number(f[8]), Pages: number(f[9]), Home: f[10] == "1", window: window})
	case "sole":
		f = strings.SplitN(line, "|", 8)
		if len(f) < 8 {
			return
		}
		e := WhyEpisode{From: moment(f[1]), Last: moment(f[2]), End: moment(f[3]), Bad: number(f[4]), Codes: map[int]int{number(f[5]): number(f[4])}, Clients: number(f[6]), Pages: 1, Sole: true, window: window}
		if e.Clients >= 3 {
			e.Page = plain(f[7][:min(len(f[7]), 120)])
		}
		p.Episodes = append(p.Episodes, e)
	}
}

// pastErrors раскладывает ошибки веб-сервера по сбоям, во время которых они записаны.
func (w *Why) pastErrors(lines []string) {
	files := 0
	for _, l := range lines {
		if at, ok := strings.CutPrefix(l, "esince|"); ok { // журналов бывает несколько, и верить можно самой короткой памяти
			t := moment(at)
			if files++; files == 1 || !w.ErrorsSince.IsZero() && (t.IsZero() || t.After(w.ErrorsSince)) {
				w.ErrorsSince = t
			}
		}
		rest, ok := strings.CutPrefix(l, "p|")
		if !ok {
			continue
		}
		window, rest, _ := strings.Cut(rest, "|")
		e, ok := w.failure("e|" + rest)
		if !ok {
			continue
		}
		for i := range w.Logs {
			if p := w.Logs[i].Past; p != nil {
				for n := range p.Episodes {
					if x := &p.Episodes[n]; x.window == number(window) {
						x.Errors = append(x.Errors, e)
					}
				}
			}
		}
	}
	for _, l := range w.Logs {
		if l.Past != nil {
			for _, x := range l.Past.Episodes {
				slices.SortStableFunc(x.Errors, func(a, b WhyError) int { return cmp.Compare(b.Count, a.Count) })
			}
		}
	}
}
