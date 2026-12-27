package srvinfo

import (
	"regexp"
	"slices"
	"strings"
	"time"
)

var (
	phpKind  = regexp.MustCompile(`^PHP [A-Z][\w ]*(?::\s+Uncaught [\w\\]+)?`)
	phpPlace = regexp.MustCompile(` in /\S+(?: on line \d+)?$`)
	// phpSelf: слова самого PHP и базы. Остальное в сообщении мог написать сайт, и в нем бывает что угодно.
	phpSelf = regexp.MustCompile(`Allowed memory size of \d+ bytes exhausted|Maximum execution time of \d+ seconds? exceeded|Call to undefined \w+ [\w\\:]+\(\)|SQLSTATE\[\w+\](?: \[\d+\])?|\(HY000/\d+\)`)
)

// WhyRefused: сертификат сайта не удалось получить или продлить, и удачи после этого не было.
type WhyRefused struct {
	First, Last  time.Time
	Renew        bool
	Issuer, Text string
	Whole        string `json:"-"` // текст до чистки: по нему ищут причину, показывать его нельзя
}

// caddy: то, что в ответе сервера бывает только от Caddy.
func (w *Why) caddy(sec map[string][]string) {
	if w.Web != Caddy {
		return
	}
	for _, l := range sec["conf"] {
		if code, ok := strings.CutPrefix(l, "answer "); ok {
			w.SelfCode = plain(code)
		}
		if code, ok := strings.CutPrefix(l, "perhaps "); ok {
			w.SelfMaybe = append(w.SelfMaybe, plain(code))
		}
	}
	for _, l := range sec["errors"] {
		if n, ok := strings.CutPrefix(l, "hurt|"); ok {
			w.Hurt = max(w.Hurt, number(n))
		}
		if n, ok := strings.CutPrefix(l, "odd|"); ok {
			w.Odd = max(w.Odd, number(n))
		}
		if f := strings.SplitN(l, "|", 6); f[0] == "t" && len(f) == 6 {
			w.Refused = WhyRefused{moment(f[1]), moment(f[2]), f[3] == "renew", plain(f[4]), plain(masked(f[5], true)), plain(f[5])}
		}
	}
	for _, l := range sec["units"] {
		if f := fields(l, 3); f[0] == "r" {
			w.Reload = WhyNote{moment(f[1]), plain(Redact(f[2]))}
		}
	}
	w.Shared = false // имя сайта у Caddy есть в каждой строке
	hush(w.Errors)
	for _, l := range w.Logs {
		if l.Past != nil {
			for _, e := range l.Past.Episodes {
				hush(e.Errors)
			}
		}
	}
	unit := w.WebUnit + ".service"
	// После неудачной перезагрузки настройки 2.6.2 остается в этом состоянии навсегда, а сайт работает.
	if w.WebOn && w.Units[unit] == "reloading" {
		w.Units[unit] = "active"
	}
	// С ошибкой в настройке 2.11 успевает сказать systemd, что запустился, и сразу падает.
	w.Events = slices.DeleteFunc(slices.Clone(w.Events), func(e WhyEvent) bool {
		return e.Unit == unit && e.Kind == Started && slices.ContainsFunc(w.Events, func(x WhyEvent) bool {
			return x.Unit == unit && (x.Kind == Failed || x.Kind == StartFailed) && !x.At.Before(e.At) && x.At.Sub(e.At) <= 2*time.Second
		})
	})
}

// hush оставляет от сообщений приложения вид ошибки, слова самого PHP и место в коде.
func hush(list []WhyError) {
	for i, e := range list {
		if !e.App {
			continue
		}
		text := strings.TrimPrefix(e.Text, "[error] ")
		kind := phpKind.FindString(text)
		if kind == "" {
			kind = "сообщение приложения"
		}
		if said := phpSelf.FindString(text); said != "" {
			kind += ": " + said
		}
		list[i].Text = kind + phpPlace.FindString(text)
	}
}
