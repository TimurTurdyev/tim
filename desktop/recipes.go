package main

import (
	"encoding/json"
	"errors"
	"net/http"

	"github.com/TimurTurdyev/tim/internal/kit"
	"github.com/TimurTurdyev/tim/internal/stepbook"
)

// shelf: рецепты цепочек, как их видит страница. Stale - правка опоздала, список уже свежий.
type shelf struct {
	List  []stepbook.Recipe `json:"list"`
	Saved *stepbook.Recipe  `json:"saved,omitempty"`
	Error string            `json:"error,omitempty"`
	Stale bool              `json:"stale,omitempty"`
}

func recipesAPI(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/recipes", func(w http.ResponseWriter, _ *http.Request) { answer(w, lookShelf(nil)) })
	mux.HandleFunc("POST /api/recipes", func(w http.ResponseWriter, r *http.Request) {
		var q struct {
			Do, Name, Rev string
			Steps         []kit.Step
		}
		if json.NewDecoder(http.MaxBytesReader(w, r.Body, 2*kit.MaxStepsBytes)).Decode(&q) != nil {
			answer(w, shelf{Error: "рецепт не разобрать"})
			return
		}
		var saved *stepbook.Recipe
		err := errors.New("такого действия нет")
		switch q.Do {
		case "save":
			var one stepbook.Recipe
			if one, err = stepbook.Save(q.Name, q.Steps, q.Rev); err == nil {
				saved = &one
			}
		case "drop":
			err = stepbook.Delete(q.Name, q.Rev)
		}
		s := lookShelf(err)
		s.Saved = saved
		answer(w, s)
	})
}

func lookShelf(err error) shelf {
	list, broken := stepbook.List()
	s := shelf{List: append([]stepbook.Recipe{}, list...), Stale: errors.Is(err, stepbook.ErrStale)}
	if err == nil {
		err = broken
	}
	if err != nil {
		s.Error = err.Error()
	}
	return s
}
