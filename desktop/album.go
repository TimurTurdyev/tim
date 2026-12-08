package main

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"sync"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/TimurTurdyev/tim/internal/kit"
	"github.com/TimurTurdyev/tim/internal/pics"
)

const stopWait = 3 * time.Second

// albumView: очередь картинок для страницы.
type albumView struct {
	Known    bool           `json:"known"`
	Scan     bool           `json:"scan"` // папка еще просматривается
	Busy     bool           `json:"busy"`
	Stopped  bool           `json:"stopped"`
	Ended    bool           `json:"ended"`
	Error    string         `json:"error,omitempty"`
	Out      string         `json:"out"`
	Folder   string         `json:"folder"`
	Links    int            `json:"links"`
	Closed   int            `json:"closed"`
	Old      []string       `json:"old"`
	Pictures []pics.Picture `json:"pictures"`
	Total    pics.Total     `json:"total"`
}

// album: очередь "Сжать картинку". Пути знает только программа, странице достаются имена.
type album struct {
	pick   func(folder bool) ([]string, error) // пусто - передумали
	place  func() (string, error)
	reveal func(path string) error
	ended  func(text string)

	mu      sync.Mutex
	view    albumView
	plan    *pics.Plan
	from    []string
	out     string // папка, выбранная человеком
	turn    int    // номер очереди: опоздавший просмотр прежней ее не заменит
	stop    context.CancelFunc
	done    chan struct{}
	dropped string // одна брошенная картинка: ее забирает страница
}

func (b *album) api(mux *http.ServeMux) {
	serve := func(name string, fn func(ctx context.Context, arg albumAsk) string) {
		mux.HandleFunc("POST /api/pics/"+name, func(w http.ResponseWriter, r *http.Request) {
			var q albumAsk
			body, _ := io.ReadAll(http.MaxBytesReader(w, r.Body, 4096))
			_ = json.Unmarshal(body, &q)
			// Просмотр и очередь переживают запрос: их останавливает только человек.
			if text := fn(context.WithoutCancel(r.Context()), q); text != "" {
				answer(w, saved{Error: text})
				return
			}
			answer(w, b.look())
		})
	}
	mux.HandleFunc("GET /api/pics", func(w http.ResponseWriter, _ *http.Request) { answer(w, b.look()) })
	serve("pick", b.choose)
	serve("out", b.move)
	serve("names", func(_ context.Context, q albumAsk) string { b.rename(q.Opt["to"]); return "" })
	serve("start", b.start)
	serve("again", func(ctx context.Context, q albumAsk) string { return b.again(ctx, q.Opt["to"]) })
	serve("stop", func(context.Context, albumAsk) string { b.halt(); return "" })
	serve("clear", func(context.Context, albumAsk) string { b.clear(); return "" })
	serve("open", func(context.Context, albumAsk) string { return b.show() })
	mux.HandleFunc("POST /api/pics/dropped", b.give)
}

type albumAsk struct {
	Folder bool              `json:"folder"`
	Opt    map[string]string `json:"opt"`
}

func (b *album) look() albumView {
	b.mu.Lock()
	defer b.mu.Unlock()
	v := b.view
	v.Pictures = slices.Clone(v.Pictures)
	return v
}

func (b *album) busy() bool {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.view.Busy
}

func (b *album) choose(ctx context.Context, q albumAsk) string {
	if b.busy() {
		return "Сначала останови очередь"
	}
	from, err := b.pick(q.Folder)
	if err != nil {
		return "Окно выбора не открылось"
	}
	if len(from) == 0 {
		return ""
	}
	for i, one := range from {
		from[i] = pics.Picked(one)
	}
	return b.scan(ctx, from, "", q.Opt["to"])
}

func (b *album) move(ctx context.Context, q albumAsk) string {
	b.mu.Lock()
	from, busy := b.from, b.view.Busy
	b.mu.Unlock()
	if busy || len(from) == 0 {
		return "Сначала останови очередь"
	}
	out, err := b.place()
	if err != nil {
		return "Окно выбора не открылось"
	}
	if out == "" {
		return ""
	}
	return b.scan(ctx, from, pics.Picked(out), q.Opt["to"])
}

func (b *album) again(ctx context.Context, to string) string {
	b.mu.Lock()
	from, out := b.from, b.out
	b.mu.Unlock()
	return b.scan(ctx, from, out, to)
}

// scan составляет новую очередь. Неудача оставляет прежнюю.
func (b *album) scan(ctx context.Context, from []string, out, to string) string {
	ctx, stop := context.WithCancel(ctx)
	defer stop()
	b.mu.Lock()
	if b.view.Busy {
		b.mu.Unlock()
		return "Сначала останови очередь"
	}
	if b.stop != nil {
		b.stop()
	}
	b.turn++
	turn := b.turn
	b.stop, b.view.Scan = stop, true
	b.mu.Unlock()
	p, err := pics.New(ctx, from, out, to)
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.turn != turn {
		return ""
	}
	b.stop, b.view.Scan = nil, false
	if pics.Stopped(err) {
		return ""
	}
	if err != nil {
		return sentence(err.Error())
	}
	b.plan, b.from, b.out = p, from, out
	b.view = albumView{Known: true, Out: p.Out, Folder: p.Folder(), Links: p.Links, Closed: p.Closed, Old: p.Old, Pictures: slices.Clone(p.Pictures), Total: p.Total()}
	return ""
}

func (b *album) rename(to string) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.plan == nil || b.view.Busy || b.view.Ended {
		return
	}
	b.plan.Rename(to)
	b.view.Pictures = slices.Clone(b.plan.Pictures)
}

// start сжимает то, до чего очередь еще не дошла: после остановки это продолжение.
func (b *album) start(ctx context.Context, q albumAsk) string {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.plan == nil || b.view.Busy || b.view.Scan || b.plan.Total().Left == 0 {
		return "Сжимать нечего"
	}
	ctx, b.stop = context.WithCancel(ctx)
	b.done = make(chan struct{})
	b.plan.Rename(q.Opt["to"])
	b.view.Pictures = slices.Clone(b.plan.Pictures)
	b.view.Busy, b.view.Stopped, b.view.Ended, b.view.Error = true, false, false, ""
	go b.run(ctx, b.plan, q.Opt, b.done)
	return ""
}

func (b *album) run(ctx context.Context, p *pics.Plan, opt map[string]string, done chan struct{}) {
	defer close(done)
	err := p.Run(ctx, opt, func(i int, one pics.Picture) {
		b.mu.Lock()
		defer b.mu.Unlock()
		b.view.Pictures[i] = one
		b.view.Total = totalOf(b.view.Pictures)
	})
	b.mu.Lock()
	b.stop()
	b.stop = nil
	v := &b.view
	v.Busy, v.Ended, v.Stopped = false, true, pics.Stopped(err)
	v.Out, v.Folder, v.Total = p.Out, p.Folder(), p.Total()
	if err != nil && !v.Stopped {
		v.Error = sentence(err.Error())
	}
	text := "Картинки готовы: " + strconv.Itoa(v.Total.Done) + " из " + strconv.Itoa(len(v.Pictures))
	if v.Error != "" {
		text = "Очередь картинок остановилась: " + v.Error
	}
	stopped := v.Stopped
	b.mu.Unlock()
	if !stopped {
		b.ended(text)
	}
}

func totalOf(list []pics.Picture) pics.Total { return (&pics.Plan{Pictures: list}).Total() }

// halt останавливает очередь или просмотр папки и ждет, пока недописанный файл уберется.
func (b *album) halt() {
	b.mu.Lock()
	stop, done, busy := b.stop, b.done, b.view.Busy
	b.mu.Unlock()
	if stop == nil {
		return
	}
	stop()
	if busy {
		select {
		case <-done:
		case <-time.After(stopWait):
		}
	}
}

func (b *album) clear() {
	b.halt()
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.view.Busy {
		return
	}
	b.turn++
	b.view, b.plan, b.from, b.out, b.dropped = albumView{}, nil, nil, "", ""
}

func (b *album) show() string {
	b.mu.Lock()
	out, done := b.view.Out, b.view.Total.Done
	b.mu.Unlock()
	if done == 0 {
		return "В папке пока ничего нет"
	}
	if err := b.reveal(out); err != nil {
		return "Папка не открылась"
	}
	return ""
}

// drop решает, что бросили в окно: одну картинку заберет страница, остальное - очередь.
func (b *album) drop(paths []string) (single, trouble string) {
	switch {
	case len(paths) == 0:
		return "", ""
	case b.busy():
		return "", "Сначала останови очередь"
	}
	if name := b.single(paths); name != "" {
		return name, ""
	}
	return "", b.scan(context.Background(), paths, "", "")
}

// single запоминает один обычный файл, чтобы страница забрала его содержимое; иначе пусто.
func (b *album) single(paths []string) string {
	st, err := os.Lstat(paths[0])
	if len(paths) != 1 || err != nil || !st.Mode().IsRegular() {
		return ""
	}
	b.mu.Lock()
	b.dropped = paths[0]
	b.mu.Unlock()
	return filepath.Base(paths[0])
}

// give отдает странице ровно тот файл, что бросили, и только один раз.
func (b *album) give(w http.ResponseWriter, _ *http.Request) {
	b.mu.Lock()
	path := b.dropped
	b.dropped = ""
	b.mu.Unlock()
	data, err := readDropped(path)
	if err != nil {
		http.Error(w, err.Error(), http.StatusUnprocessableEntity)
		return
	}
	w.Header().Set("Content-Type", "application/octet-stream")
	w.Header().Set("Cache-Control", "no-store")
	_, _ = w.Write(data)
}

func readDropped(path string) ([]byte, error) {
	if path == "" {
		return nil, errors.New("файла нет")
	}
	f, err := os.Open(path)
	if err != nil {
		return nil, errors.New("файл не открывается")
	}
	defer func() { _ = f.Close() }()
	data, err := io.ReadAll(io.LimitReader(f, kit.MaxPhoto+1))
	if err != nil {
		return nil, errors.New("файл не прочитался")
	}
	if len(data) > kit.MaxPhoto {
		return nil, errors.New("файл больше 32 МБ")
	}
	return data, nil
}

// sentence: ошибка пакета с заглавной буквы.
func sentence(s string) string {
	r, n := utf8.DecodeRuneInString(s)
	return string(unicode.ToUpper(r)) + s[n:]
}
