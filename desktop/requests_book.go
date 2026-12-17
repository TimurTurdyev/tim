package main

import (
	"errors"

	"github.com/TimurTurdyev/tim/internal/reqbook"
)

// bookView: сохраненное, как его видит страница.
type bookView struct {
	reqbook.Book
	Error string          `json:"error,omitempty"`
	Stale bool            `json:"stale,omitempty"`
	Saved *reqbook.Mark   `json:"saved,omitempty"`
	Runs  *[]reqbook.Past `json:"runs,omitempty"`
}

// edit: правка сохраненного. Пустое Do - прочитать, history - вместе с запусками.
type edit struct {
	Do         string              `json:"do"`
	Collection *reqbook.Collection `json:"collection,omitempty"`
	Seen       []reqbook.Mark      `json:"seen,omitempty"`
	Request    *reqbook.Request    `json:"request,omitempty"`
	Env        *reqbook.Env        `json:"env,omitempty"`
}

func (q edit) apply() bookView {
	mark, err := q.write()
	book, broken := reqbook.Load()
	out := bookView{Book: book, Stale: errors.Is(err, reqbook.ErrStale)}
	if err == nil {
		out.Saved, err = mark, broken
	}
	if q.Do == "history" || q.Do == "forget" {
		runs, bad := reqbook.History()
		if err == nil {
			err = bad
		}
		past := book.Tie(runs)
		out.Runs = &past
	}
	if err != nil {
		out.Error = err.Error()
	}
	return out
}

func (q edit) write() (*reqbook.Mark, error) {
	switch {
	case q.Do == "" || q.Do == "history":
		return nil, nil
	case q.Do == "forget":
		return nil, reqbook.ClearHistory()
	case q.Do == "save-collection" && q.Collection != nil:
		c, err := reqbook.SaveCollection(*q.Collection)
		return &c.Mark, err
	case q.Do == "drop-collection" && q.Collection != nil:
		return nil, reqbook.DropCollection(q.Collection.Mark, q.Seen)
	case q.Do == "save-request" && q.Request != nil:
		r, err := reqbook.SaveRequest(*q.Request)
		return &r.Mark, err
	case q.Do == "drop-request" && q.Request != nil:
		return nil, reqbook.DropRequest(q.Request.Mark)
	case q.Do == "save-env" && q.Env != nil:
		e, err := reqbook.SaveEnv(*q.Env)
		return &e.Mark, err
	case q.Do == "drop-env" && q.Env != nil:
		return nil, reqbook.DropEnv(q.Env.Mark)
	}
	return nil, errAsk
}
