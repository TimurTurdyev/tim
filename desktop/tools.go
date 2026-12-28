package main

import (
	"context"
	"encoding/binary"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"

	"github.com/TimurTurdyev/tim/internal/kit"
)

// policy: страница грузит только себя. Чужой адрес из вставленных данных WebKit не откроет, даже если он
// попадет в разметку.
const policy = "default-src 'none'; script-src 'self'; style-src 'self' 'unsafe-inline'; img-src 'self' blob: data:; " +
	"connect-src 'self'%s; base-uri 'none'; form-action 'none'; frame-ancestors 'none'"

// makeMark: в номере сохранения, которое готовит файл. Остаток номера случайный и не повторяется.
const makeMark = "make-"

const maxBody = 2*kit.MaxText*6 + kit.MaxPhoto // текст в JSON бывает до шести раз длиннее

// desktopTools: разделу "Инструменты" от окна нужны буфер и выбор места. Данные здесь не остаются.
type desktopTools struct {
	copy  func(text string) error
	paste func() (string, bool)             // только по кнопке: сам tim буфер не читает
	ask   func(name string) (string, error) // путь новой копии, пусто - передумали

	mu   sync.Mutex
	stop map[string]context.CancelFunc
	gone []string // отмененные сохранения, запрос которых еще не дошел
}

func (t *desktopTools) api(mux *http.ServeMux) {
	mux.HandleFunc("POST /api/tool", t.run)
	mux.HandleFunc("POST /api/tool/stop", func(w http.ResponseWriter, r *http.Request) {
		id, _ := io.ReadAll(io.LimitReader(r.Body, 64))
		t.halt(string(id))
		w.WriteHeader(http.StatusNoContent)
	})
	mux.HandleFunc("POST /api/tool/copy", func(w http.ResponseWriter, r *http.Request) {
		text, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 64<<20))
		if err != nil {
			answer(w, saved{Error: "не скопировано: слишком много"})
			return
		}
		if err := t.copy(string(text)); err != nil {
			answer(w, saved{Error: "не скопировано: " + err.Error()})
			return
		}
		answer(w, saved{})
	})
	mux.HandleFunc("POST /api/tool/paste", func(w http.ResponseWriter, _ *http.Request) {
		text, ok := t.paste()
		switch {
		case !ok || text == "":
			answer(w, kit.Result{Fault: &kit.Fault{Text: "в буфере нет текста", Offset: -1}})
		case len(text) > kit.MaxText:
			answer(w, kit.Result{Fault: &kit.Fault{Text: "в буфере больше 2 МБ текста", Offset: -1}})
		default:
			answer(w, kit.Result{Text: text})
		}
	})
	mux.HandleFunc("POST /api/tool/save", t.save)
	mux.HandleFunc("POST /api/tool/make", t.make)
	mux.HandleFunc("POST /api/tool/sample", func(w http.ResponseWriter, r *http.Request) {
		var q kit.Request
		if _, err := open(w, r, &q); err != nil {
			answer(w, kit.Result{})
			return
		}
		text, _ := kit.Sample(q.Tool)
		answer(w, kit.Result{Text: text})
	})
}

// halt останавливает одну операцию.
func (t *desktopTools) halt(id string) {
	t.mu.Lock()
	if _, on := t.stop[id]; !on && strings.Contains(id, makeMark) {
		t.gone = append(t.gone, id)
		t.gone = t.gone[max(0, len(t.gone)-50):]
	}
	t.mu.Unlock()
	t.haltIf(func(k string) bool { return k == id })
}

func (t *desktopTools) haltIf(mine func(id string) bool) {
	t.mu.Lock()
	defer t.mu.Unlock()
	for k, stop := range t.stop {
		if mine(k) {
			stop()
		}
	}
}

func (t *desktopTools) run(w http.ResponseWriter, r *http.Request) {
	var q struct {
		kit.Request
		ID string `json:"id"`
	}
	file, err := open(w, r, &q)
	if err != nil {
		answer(w, kit.Result{Fault: &kit.Fault{Text: err.Error(), Offset: -1}})
		return
	}
	if len(file) > 0 {
		q.File = file
	}
	ctx, done := t.begin(r.Context(), q.ID)
	defer done()
	answer(w, kit.Run(ctx, q.Request))
}

// begin заводит операцию, которую можно остановить по номеру.
func (t *desktopTools) begin(parent context.Context, id string) (context.Context, func()) {
	ctx, cancel := context.WithCancel(parent)
	t.mu.Lock()
	defer t.mu.Unlock()
	if i := slices.Index(t.gone, id); i >= 0 {
		t.gone = slices.Delete(t.gone, i, i+1)
		cancel()
	}
	if t.stop == nil {
		t.stop = map[string]context.CancelFunc{}
	}
	t.stop[id] = cancel
	return ctx, func() {
		cancel()
		t.mu.Lock()
		delete(t.stop, id)
		t.mu.Unlock()
	}
}

// made: чем кончилась подготовка файла. Сам файл в страницу не идет.
type made struct {
	saved
	Size  string     `json:"size,omitempty"`
	Fault *kit.Fault `json:"fault,omitempty"`
}

// make готовит файл, спрашивает место и пишет. Отмена действует до самой записи, даже пока открыто окно выбора.
func (t *desktopTools) make(w http.ResponseWriter, r *http.Request) {
	var q struct {
		kit.Request
		ID string `json:"id"`
	}
	file, err := open(w, r, &q)
	if err != nil {
		answer(w, made{saved: saved{Error: err.Error()}})
		return
	}
	ctx, done := t.begin(r.Context(), q.ID)
	defer done()
	if q.Opt == nil {
		q.Opt = map[string]string{}
	}
	q.File, q.Opt["do"] = file, "save"
	res := kit.Run(ctx, q.Request)
	if res.Fault != nil || res.File == nil || ctx.Err() != nil {
		answer(w, made{Fault: res.Fault})
		return
	}
	out := made{saved: t.place(ctx, res.File.Name, res.File.Data)}
	for _, f := range res.Facts {
		if f.Key == "Размер" {
			out.Size = f.Value
		}
	}
	answer(w, out)
}

// open читает тело: четыре байта длины, описание в JSON, за ним файл.
func open(w http.ResponseWriter, r *http.Request, head any) ([]byte, error) {
	if r.URL.RawQuery != "" {
		return nil, errors.New("данные принимаются только в теле запроса")
	}
	b, err := io.ReadAll(http.MaxBytesReader(w, r.Body, maxBody))
	if err != nil {
		return nil, errors.New("слишком много данных: до 2 МБ текста и 16 МБ в файле, снимок JPEG до 32 МБ")
	}
	if len(b) < 4 || int(binary.BigEndian.Uint32(b)) > len(b)-4 {
		return nil, errors.New("запрос не дошел целиком")
	}
	n := 4 + int(binary.BigEndian.Uint32(b))
	if json.Unmarshal(b[4:n], head) != nil {
		return nil, errors.New("запрос не дошел целиком")
	}
	return b[n:], nil
}

type saved struct {
	Path  string `json:"path,omitempty"`
	Error string `json:"error,omitempty"`
}

func (t *desktopTools) save(w http.ResponseWriter, r *http.Request) {
	var q struct {
		Name string `json:"name"`
	}
	r.Body = http.MaxBytesReader(w, r.Body, 64<<20)
	data, err := open(w, r, &q)
	if err != nil {
		answer(w, saved{Error: err.Error()})
		return
	}
	answer(w, t.place(context.Background(), q.Name, data))
}

// place спрашивает место и пишет новый файл; пустой ответ - передумали.
func (t *desktopTools) place(ctx context.Context, name string, data []byte) saved {
	path, err := t.ask(filepath.Base(name))
	if err != nil {
		return saved{Error: "окно выбора не открылось"}
	}
	if path == "" || ctx.Err() != nil {
		return saved{}
	}
	if path, err = writeNew(path, data); err != nil {
		return saved{Error: "не сохранено: " + cause(err)}
	}
	return saved{Path: path}
}

// writeNew создает только новый файл: занятое имя, в том числе ссылкой, получает номер.
func writeNew(path string, data []byte) (string, error) {
	ext := filepath.Ext(path)
	base := strings.TrimSuffix(path, ext)
	for n := 1; n < 1000; n++ {
		if n > 1 {
			path = base + " " + strconv.Itoa(n) + ext
		}
		f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
		if errors.Is(err, os.ErrExist) {
			continue
		}
		if err != nil {
			return "", err
		}
		_, err = f.Write(data)
		if err = errors.Join(err, f.Close()); err != nil {
			_ = os.Remove(path)
			return "", err
		}
		return path, nil
	}
	return "", os.ErrExist
}

// cause: причина без пути.
func cause(err error) string {
	if p, ok := errors.AsType[*os.PathError](err); ok {
		return p.Err.Error()
	}
	return err.Error()
}

func answer(w http.ResponseWriter, v any) {
	b, err := json.Marshal(v)
	if err != nil {
		http.Error(w, "ответ не собрался", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	_, _ = w.Write(b)
}

// withPolicy ставит политику страницы на каждый ответ.
func withPolicy(h http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Security-Policy", strings.Replace(policy, "%s", policyExtra, 1))
		h.ServeHTTP(w, r)
	})
}
