package kit

import (
	"bytes"
	"context"
	"errors"
	"html"
	"strings"

	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/extension"
	"github.com/yuin/goldmark/renderer"
	"github.com/yuin/goldmark/util"
)

// quiet показывает ссылки и картинки текстом: превью ничего не открывает и не загружает.
type quiet struct{}

func (quiet) RegisterFuncs(r renderer.NodeRendererFuncRegisterer) {
	addr := func(w util.BufWriter, dest []byte) {
		_, _ = w.WriteString(" <small>" + html.EscapeString(string(dest)) + "</small>")
	}
	r.Register(ast.KindLink, func(w util.BufWriter, _ []byte, n ast.Node, in bool) (ast.WalkStatus, error) {
		if in {
			_, _ = w.WriteString("<u>")
		} else {
			_, _ = w.WriteString("</u>")
			addr(w, n.(*ast.Link).Destination)
		}
		return ast.WalkContinue, nil
	})
	r.Register(ast.KindAutoLink, func(w util.BufWriter, src []byte, n ast.Node, in bool) (ast.WalkStatus, error) {
		if in {
			_, _ = w.WriteString("<u>" + html.EscapeString(string(n.(*ast.AutoLink).URL(src))) + "</u>")
		}
		return ast.WalkContinue, nil
	})
	r.Register(ast.KindImage, func(w util.BufWriter, _ []byte, n ast.Node, in bool) (ast.WalkStatus, error) {
		if in {
			_, _ = w.WriteString("<small>картинка:</small> ")
		} else {
			addr(w, n.(*ast.Image).Destination)
		}
		return ast.WalkContinue, nil
	})
}

func markdown(_ context.Context, q Request) (Result, error) {
	if strings.TrimSpace(q.Text) == "" {
		return Result{}, errors.New("пусто: нужен текст Markdown")
	}
	var page, plain bytes.Buffer
	kinds := goldmark.WithExtensions(extension.Table, extension.Strikethrough, extension.TaskList)
	safe := goldmark.New(kinds, goldmark.WithRendererOptions(renderer.WithNodeRenderers(util.Prioritized(quiet{}, 1))))
	if err := safe.Convert([]byte(q.Text), &page); err != nil {
		return Result{}, errors.New("Markdown не разобрать")
	}
	if err := goldmark.New(kinds).Convert([]byte(q.Text), &plain); err != nil {
		return Result{}, errors.New("Markdown не разобрать")
	}
	r := Result{Page: page.String(), Text: plain.String(), File: &File{Name: "page.html"}}
	if strings.Contains(r.Text, "<!-- raw HTML omitted -->") {
		r.Notes = append(r.Notes, note("info", "HTML внутри Markdown пропущен"))
	}
	return r, nil
}
