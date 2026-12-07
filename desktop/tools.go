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
	"strconv"
	"strings"
	"sync"

	"github.com/TimurTurdyev/tim/internal/kit"
)

// policy: страница грузит только себя. Чужой адрес из вставленных данных WebKit не откроет, даже если он
// попадет в разметку.
const policy = "default-src 'none'; script-src 'self'; style-src 'self' 'unsafe-inline'; img-src 'self' blob: data:; " +
	"connect-src 'self'%s; base-uri 'none'; form-action 'none'; frame-ancestors 'none'"

const maxBody = 2*kit.MaxText*6 + kit.MaxPhoto // текст в JSON бывает до шести раз длиннее

// desktopTools: разделу "Инструменты" от окна нужны буфер и выбор места. Данные здесь не остаются.
type desktopTools struct {
	copy  func(text string)
	paste func() (string, bool)             // только по кнопке: сам tim буфер не читает
	ask   func(name string) (string, error) // путь новой копии, пусто - передумали

	mu   sync.Mutex
	stop map[string]context.CancelFunc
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
		t.copy(string(text))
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
func (t *desktopTools) halt(id string) { t.haltIf(func(k string) bool { return k == id }) }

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
	ctx, cancel := context.WithCancel(r.Context())
	defer cancel()
	t.mu.Lock()
	if t.stop == nil {
		t.stop = map[string]context.CancelFunc{}
	}
	t.stop[q.ID] = cancel
	t.mu.Unlock()
	res := kit.Run(ctx, q.Request)
	t.mu.Lock()
	delete(t.stop, q.ID)
	t.mu.Unlock()
	answer(w, res)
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
	path, err := t.ask(filepath.Base(q.Name))
	if err != nil {
		answer(w, saved{Error: "окно выбора не открылось"})
		return
	}
	if path == "" {
		answer(w, saved{})
		return
	}
	path, err = writeNew(path, data)
	if err != nil {
		answer(w, saved{Error: "не сохранено: " + cause(err)})
		return
	}
	answer(w, saved{Path: path})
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

// guard ставит политику страницы на каждый ответ.
func guard(h http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Security-Policy", strings.Replace(policy, "%s", policyExtra, 1))
		h.ServeHTTP(w, r)
	})
}
