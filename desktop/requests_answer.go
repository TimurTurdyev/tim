package main

import (
	"context"
	"strings"
	"unicode/utf8"

	"github.com/TimurTurdyev/tim/internal/httpreq"
)

// shownAnswer: ответ, каким его видит страница.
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
	if err := d.tools.copy(string(data)); err != nil {
		return saved{Error: "не скопировано: " + err.Error()}
	}
	return saved{}
}
