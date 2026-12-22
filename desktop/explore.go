package main

import (
	"context"
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"slices"

	"github.com/TimurTurdyev/tim/cmd"
	"github.com/TimurTurdyev/tim/internal/sites"
)

// runView: итог разбора для страницы; вместо файлов - только их виды, сами файлы страница не читает.
type runView struct {
	cmd.Result
	Files []string `json:"files,omitempty"`
}

func viewOf(res cmd.Result) runView {
	out := runView{Result: res}
	for _, f := range res.Files {
		out.Files = append(out.Files, f.Kind)
	}
	return out
}

// resultOf: последний итог строки, пусто - его нет.
func (a *desk) resultOf(line string) cmd.Result {
	a.mu.Lock()
	defer a.mu.Unlock()
	if i := slices.IndexFunc(a.view.Runs, func(o *run) bool { return o.Line == line }); i >= 0 {
		return a.view.Runs[i].result
	}
	return cmd.Result{}
}

func (a *desk) runResult(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	_ = json.NewEncoder(w).Encode(viewOf(a.resultOf(r.URL.Query().Get("line"))))
}

// runFile открывает или сохраняет файл из показанного итога, в сеть за этим не ходят.
func (a *desk) runFile(w http.ResponseWriter, r *http.Request) {
	q := form(w, r)
	files := a.resultOf(q.Get("line")).Files
	i := slices.IndexFunc(files, func(f sites.File) bool { return f.Kind == q.Get("kind") })
	if i < 0 {
		answer(w, saved{Error: "этого файла уже нет, повтори разбор"})
		return
	}
	if q.Get("do") == "save" {
		answer(w, a.tools.place(context.Background(), files[i].Name, files[i].Data))
		return
	}
	path, err := putTemp(files[i])
	if err == nil {
		err = a.browse(path)
	}
	if err != nil {
		answer(w, saved{Error: "не открыто: " + err.Error()})
		return
	}
	answer(w, saved{Path: path})
}

// putTemp кладет файл в новую временную папку: чужая ссылка на известное имя не подставится.
func putTemp(f sites.File) (string, error) {
	dir, err := os.MkdirTemp("", "tim-domain-")
	if err != nil {
		return "", err
	}
	path := filepath.Join(dir, filepath.Base(f.Name))
	return path, os.WriteFile(path, f.Data, 0o600)
}
