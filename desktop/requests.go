package main

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"slices"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/TimurTurdyev/tim/internal/httpreq"
	"github.com/TimurTurdyev/tim/internal/kit"
	"github.com/TimurTurdyev/tim/internal/reqbook"
)

const (
	maxAsk   = 6*httpreq.MaxText + 1<<20 // текст в JSON бывает до шести раз длиннее
	shownTop = 300_000                   // столько знаков тела видит страница, остальное - копией и файлом
)

var errAsk = errors.New("запрос страницы не разобрать")

// draft: запрос со страницы. Секреты приходят только сюда, перед самой отправкой.
type draft struct {
	Template httpreq.Template `json:"template"`
	From     *reqbook.Mark    `json:"from,omitempty"` // какой шаблон открыт
	Env      *reqbook.Mark    `json:"env,omitempty"`
	Vars     []httpreq.Var    `json:"vars,omitempty"`
	Bound    string           `json:"bound,omitempty"` // для какой цели вводили секреты
	Seconds  int              `json:"seconds,omitempty"`
	Seq      int64            `json:"seq,omitempty"`
}

// order: просьба страницы с номером. Номера только растут, поэтому опоздавшую видно, даже если она пришла последней.
type order struct {
	Seq   int64 `json:"seq"`
	Dirty bool  `json:"dirty,omitempty"`
}

// ticket: собранный запрос. Уходит именно он и только один раз.
type ticket struct {
	id    string
	seq   int64
	ready *httpreq.Ready
	run   reqbook.Run
}

// held: ответ в памяти до ухода, закрытия окна или следующего ответа.
type held struct {
	id  string
	seq int64
	*httpreq.Response
}

// desktopRequests: раздел "Запросы". Чужой ответ и секреты дальше этой памяти не идут.
type desktopRequests struct {
	tools *desktopTools

	mu     sync.Mutex
	newest int64 // последняя подготовка
	dead   int64 // подготовки до этого номера отменены
	closed int64 // все до этого номера стерто вместе с экраном
	draft  order // есть ли на странице несохраненное
	ticket *ticket
	flying *ticket
	halt   context.CancelFunc
	last   *held
	pinned *held
}

// plan: куда уйдет набранное и чего не хватает.
type plan struct {
	Look    httpreq.Look   `json:"look"`
	Fault   *httpreq.Fault `json:"fault,omitempty"`
	Missing []string       `json:"missing"` // переменные, значение которых надо вписать
	Stale   bool           `json:"stale,omitempty"`
	Ticket  string         `json:"ticket,omitempty"`
	Gone    bool           `json:"gone,omitempty"` // за время подготовки ее отменили
}

// arrived: ответ для страницы.
type arrived struct {
	ID      string           `json:"id,omitempty"`
	Failure *httpreq.Failure `json:"failure,omitempty"`
	Gone    bool             `json:"gone,omitempty"` // экран за это время очистили
	Error   string           `json:"error,omitempty"`
	Answer  *shownAnswer     `json:"answer,omitempty"`
}

type shownAnswer struct {
	*httpreq.Response
	Kind    string `json:"kind"`
	JSON    bool   `json:"json"`
	Size    int    `json:"size"`
	Whole   bool   `json:"whole"`
	Text    string `json:"text"`
	Pretty  string `json:"pretty,omitempty"`
	Clipped bool   `json:"clipped,omitempty"` // на странице только начало
	Charset string `json:"charset,omitempty"`
}

func (d *desktopRequests) api(mux *http.ServeMux) {
	serve(mux, "look", func(_ context.Context, q draft) any { return d.look(q) })
	serve(mux, "prepare", func(_ context.Context, q draft) any { return d.prepare(q) })
	serve(mux, "send", func(ctx context.Context, q struct {
		Ticket string `json:"ticket"`
	}) any {
		return d.send(ctx, q.Ticket)
	})
	serve(mux, "stop", func(_ context.Context, q order) any { d.stop(q.Seq); return saved{} })
	serve(mux, "clear", func(_ context.Context, q order) any { d.clearTo(q.Seq); return saved{} })
	serve(mux, "draft", func(_ context.Context, q order) any { d.note(q); return saved{} })
	serve(mux, "pin", func(_ context.Context, q struct {
		ID string `json:"id"`
	}) any {
		return d.pin(q.ID)
	})
	serve(mux, "compare", func(ctx context.Context, q struct {
		Pretty bool `json:"pretty"`
	}) any {
		return d.compare(ctx, q.Pretty)
	})
	serve(mux, "take", func(ctx context.Context, q taking) any { return d.take(ctx, q) })
	serve(mux, "format", func(_ context.Context, q struct {
		Text string `json:"text"`
	}) any {
		text, err := httpreq.FormatJSON(q.Text)
		return map[string]any{"text": text, "fault": faultOf(err)}
	})
	serve(mux, "keep", func(_ context.Context, q httpreq.Template) any {
		kept, lost := httpreq.Keep(q)
		return map[string]any{"template": kept, "lost": append([]string{}, lost...), "doubts": append([]string{}, httpreq.Doubts(kept)...), "fault": faultOf(httpreq.CheckKept(kept))}
	})
	serve(mux, "book", func(_ context.Context, q edit) any { return q.apply() })
}

// serve: только тело POST, строго нужного вида. Адреса и данные в строку запроса не попадают.
func serve[T any](mux *http.ServeMux, name string, fn func(context.Context, T) any) {
	mux.HandleFunc("POST /api/request/"+name, func(w http.ResponseWriter, r *http.Request) {
		var q T
		body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, maxAsk))
		switch {
		case err != nil:
			err = errors.New("слишком много данных: тело до 2 МБ")
		case r.URL.RawQuery != "" || kit.StrictJSON(body, &q) != nil:
			err = errAsk
		}
		if err != nil {
			answer(w, map[string]any{"error": err.Error(), "fault": faultOf(err)})
			return
		}
		answer(w, fn(r.Context(), q))
	})
}

func faultOf(err error) *httpreq.Fault {
	if err == nil {
		return nil
	}
	if f, ok := errors.AsType[*httpreq.Fault](err); ok {
		return f
	}
	return &httpreq.Fault{Text: err.Error(), Offset: -1}
}

// values: переменные окружения и вписанные на этот запуск. Окружение берется с диска той версии, что на экране.
func (q draft) values() (list []httpreq.Var, book reqbook.Book, err error) {
	if book, err = reqbook.Load(); err != nil {
		return nil, book, err
	}
	if q.Env != nil {
		i := slices.IndexFunc(book.Envs, func(e reqbook.Env) bool { return e.Mark == *q.Env })
		if i < 0 {
			return nil, book, reqbook.ErrStale
		}
		list = slices.Clone(book.Envs[i].Vars)
	}
	for _, v := range q.Vars {
		v.Secret = true
		i := slices.IndexFunc(list, func(x httpreq.Var) bool { return x.Name == v.Name })
		switch {
		case i < 0:
			list = append(list, v)
		case list[i].Secret:
			list[i] = v
		}
	}
	return list, book, nil
}

// typed: секреты вписаны руками, а не взяты из окружения.
func (q draft) typed() bool {
	_, lost := httpreq.Keep(q.Template)
	return len(q.Vars) > 0 || len(lost) > 0
}

// look показывает цель, пока человек набирает. Значений секретов здесь нет, только имена.
func (d *desktopRequests) look(q draft) plan {
	list, _, err := q.values()
	if err != nil {
		return plan{Look: httpreq.Look{Headers: []httpreq.Field{}}, Fault: faultOf(err), Missing: []string{}, Stale: errors.Is(err, reqbook.ErrStale)}
	}
	out := plan{Missing: []string{}}
	used := q.Template.Names()
	for _, v := range list {
		given := slices.ContainsFunc(q.Vars, func(x httpreq.Var) bool { return x.Name == v.Name })
		if v.Secret && !given && slices.Contains(used, v.Name) {
			out.Missing = append(out.Missing, v.Name)
		}
	}
	if out.Look, err = httpreq.Preview(q.Template, list, nil); err != nil {
		out.Fault = faultOf(err)
		out.Missing = append(out.Missing, out.Fault.Missing...)
	}
	return out
}

// prepare собирает запрос целиком и выдает на него одноразовый номер.
func (d *desktopRequests) prepare(q draft) plan {
	late := plan{Gone: true, Missing: []string{}}
	if !d.begin(q.Seq) {
		return late
	}
	list, book, err := q.values()
	if err != nil {
		return plan{Fault: faultOf(err), Missing: []string{}, Stale: errors.Is(err, reqbook.ErrStale)}
	}
	list = slices.DeleteFunc(list, func(v httpreq.Var) bool { return v.Secret && v.Value == "" })
	ready, err := httpreq.Prepare(q.Template, list, nil, time.Duration(q.Seconds)*time.Second)
	if err != nil {
		f := faultOf(err)
		return plan{Fault: f, Missing: append([]string{}, f.Missing...)}
	}
	look := ready.Look()
	if look.Secret && q.typed() && q.Bound != look.Origin {
		return plan{Look: look, Fault: &httpreq.Fault{Part: "auth", Text: "секреты вводились для другой цели: впиши их заново", Offset: -1}, Missing: []string{}}
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	// Подготовка читает диск и настройки прокси: за это время экран могли закрыть, а запрос остановить или заменить.
	if q.Seq <= max(d.dead, d.closed) || q.Seq < d.newest {
		return late
	}
	if d.flying != nil {
		return plan{Look: look, Fault: &httpreq.Fault{Text: "предыдущий запрос еще идет", Offset: -1}, Missing: []string{}}
	}
	d.ticket = &ticket{id: rand.Text(), seq: q.Seq, ready: ready, run: reqbook.Run{Method: look.Method, From: "app", Env: q.Env, Request: from(book, q)}}
	return plan{Look: look, Missing: []string{}, Ticket: d.ticket.id}
}

// begin отмечает новую подготовку: прежняя вместе с ее снимком больше не нужна.
func (d *desktopRequests) begin(seq int64) bool {
	d.mu.Lock()
	defer d.mu.Unlock()
	if seq <= max(d.dead, d.closed, d.newest) {
		return false
	}
	d.newest, d.ticket = seq, nil
	return true
}

// from: связь с шаблоном для истории. Правленый черновик помнит только, из какого шаблона он вырос.
func from(b reqbook.Book, q draft) *reqbook.Mark {
	if q.From == nil {
		return nil
	}
	i := slices.IndexFunc(b.Requests, func(r reqbook.Request) bool { return r.ID == q.From.ID })
	if i < 0 {
		return nil
	}
	m := b.Requests[i].Mark
	if m != *q.From || !bytes.Equal(shape(q.Template), shape(b.Requests[i].Template)) {
		m.Rev = "draft"
	}
	return &m
}

// shape: шаблон, каким он лег бы на диск. Пустой список и его отсутствие здесь одно и то же.
func shape(t httpreq.Template) []byte {
	kept, _ := httpreq.Keep(t)
	b, _ := json.Marshal(kept)
	return b
}

func (d *desktopRequests) send(parent context.Context, id string) arrived {
	d.mu.Lock()
	t := d.ticket
	if t == nil || t.id != id || d.flying != nil {
		d.mu.Unlock()
		return arrived{Error: "этот запрос уже отправлен или отменен"}
	}
	ctx, halt := context.WithCancel(parent)
	defer halt()
	d.ticket, d.flying, d.halt = nil, t, halt
	d.mu.Unlock()

	epoch := reqbook.Begin()
	t.run.At = time.Now()
	res, bad := t.ready.Send(ctx)
	if bad != nil {
		t.run.Outcome, t.run.Took = bad.Kind, bad.Took
	} else {
		t.run.Outcome, t.run.Status, t.run.Took = reqbook.OutcomeAnswer, res.Status, res.Took
		if !res.Whole() {
			t.run.Outcome = reqbook.OutcomeBroken
		}
	}
	noted := reqbook.Record(epoch, t.run)

	d.mu.Lock()
	defer d.mu.Unlock()
	if d.flying == t {
		d.flying, d.halt = nil, nil
	}
	if t.seq <= d.closed {
		return arrived{Gone: true}
	}
	out := arrived{ID: id, Failure: bad}
	if noted != nil {
		out.Error = "В историю не записано: " + noted.Error()
	}
	if bad == nil {
		d.last = &held{id, t.seq, res}
		out.Answer = present(res)
	}
	return out
}

func present(r *httpreq.Response) *shownAnswer {
	read := r.Read()
	a := &shownAnswer{Response: r, Kind: read.Kind, JSON: read.JSON, Size: len(r.Body), Whole: r.Whole(), Charset: read.Charset}
	cut := func(s string) string {
		if len(s) <= shownTop {
			return s
		}
		a.Clipped = true
		n := shownTop
		for n > 0 && !utf8.RuneStart(s[n]) {
			n--
		}
		return s[:n]
	}
	a.Text = cut(read.Text)
	if pretty, err := read.Pretty(); err == nil {
		a.Pretty = cut(pretty)
	}
	return a
}

// stop отменяет подготовленное и идущее не новее seq.
func (d *desktopRequests) stop(seq int64) {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.cancel(seq)
}

// cancel - под замком.
func (d *desktopRequests) cancel(seq int64) {
	d.dead = max(d.dead, seq)
	if d.ticket != nil && d.ticket.seq <= seq {
		d.ticket = nil
	}
	if d.flying != nil && d.flying.seq <= seq {
		d.halt()
	}
}

// clear стирает все, что было в разделе: окно закрыто.
func (d *desktopRequests) clear() { d.clearTo(0) }

// clearTo стирает все не новее seq, без номера - все известное. Опоздавшая очистка нового экрана не тронет.
func (d *desktopRequests) clearTo(seq int64) {
	d.mu.Lock()
	defer d.mu.Unlock()
	if seq == 0 {
		seq = max(d.newest, d.draft.Seq, d.closed)
	}
	d.closed = max(d.closed, seq)
	d.cancel(seq)
	if d.flying != nil && d.flying.seq <= seq {
		d.flying, d.halt = nil, nil
	}
	if d.last != nil && d.last.seq <= seq {
		d.last = nil
	}
	if d.pinned != nil && d.pinned.seq <= seq {
		d.pinned = nil
	}
	if d.draft.Seq <= seq {
		d.draft = order{}
	}
}

// note запоминает, есть ли на странице несохраненное.
func (d *desktopRequests) note(q order) {
	d.mu.Lock()
	defer d.mu.Unlock()
	if q.Seq > max(d.closed, d.draft.Seq) {
		d.draft = q
	}
}

// busy: при закрытии есть что потерять.
func (d *desktopRequests) busy() bool {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.draft.Dirty || d.flying != nil
}

// pin держит ответ для сравнения со следующими; пустой номер - снять.
func (d *desktopRequests) pin(id string) saved {
	d.mu.Lock()
	defer d.mu.Unlock()
	switch {
	case id == "":
		d.pinned = nil
	case d.last == nil || d.last.id != id:
		return saved{Error: "этого ответа уже нет"}
	default:
		d.pinned = d.last
	}
	return saved{}
}

func (d *desktopRequests) compare(ctx context.Context, pretty bool) any {
	d.mu.Lock()
	a, b := d.pinned, d.last
	d.mu.Unlock()
	if a == nil || b == nil || a.id == b.id {
		return saved{Error: "сравнивать не с чем: закрепи ответ и отправь еще один"}
	}
	return httpreq.Compare(ctx, a.Response, b.Response, pretty)
}

// taking: что забрать из ответа: body, pretty, headers или snapshot, в буфер или в файл.
type taking struct {
	ID   string `json:"id"`
	What string `json:"what"`
	File bool   `json:"file"`
}

func (d *desktopRequests) take(ctx context.Context, q taking) saved {
	d.mu.Lock()
	r := d.last
	if d.pinned != nil && d.pinned.id == q.ID {
		r = d.pinned
	}
	d.mu.Unlock()
	if r == nil || r.id != q.ID {
		return saved{Error: "этого ответа уже нет"}
	}
	name, data := r.FileName(), r.Body
	var err error
	switch read := r.Read(); q.What {
	case "body":
		if !q.File && read.Kind != httpreq.KindText {
			return saved{Error: "это байты, их можно только сохранить"}
		}
		if !q.File {
			data = []byte(read.Text)
		}
	case "pretty":
		var text string
		text, err = read.Pretty()
		data = []byte(text)
	case "headers":
		var b strings.Builder
		for _, h := range r.Headers {
			b.WriteString(h.Name + ": " + h.Value + "\n")
		}
		name, data = "headers.txt", []byte(b.String())
	case "snapshot":
		name = "response-snapshot.json"
		data, err = r.Snapshot()
	default:
		err = errAsk
	}
	if err != nil {
		return saved{Error: err.Error()}
	}
	if q.File {
		return d.tools.place(ctx, name, data)
	}
	d.tools.copy(string(data))
	return saved{}
}
