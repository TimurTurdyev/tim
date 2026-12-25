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
	"github.com/yuin/goldmark/parser"
	"github.com/yuin/goldmark/renderer"
	"github.com/yuin/goldmark/text"
	"github.com/yuin/goldmark/util"
)

const maxMarks = 4000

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

// brake прерывает разбор: у goldmark нет отмены, а время на скобках и звездочках растет квадратично.
type brake struct {
	ctx   context.Context
	block ast.Node
	marks int
}

type brakeError struct{ error }

func (*brake) Trigger() []byte { return []byte("[*_~") }

func (b *brake) Parse(parent ast.Node, block text.Reader, _ parser.Context) ast.Node {
	if b.block != parent {
		b.block, b.marks = parent, 0
		// Каждая скобка просматривает абзац до конца, поэтому отказать надо до первой.
		if parent.Type() == ast.TypeBlock {
			for _, line := range parent.Lines().Sliced(0, parent.Lines().Len()) {
				for _, c := range line.Value(block.Source()) {
					if bytes.IndexByte(b.Trigger(), c) >= 0 {
						b.marks++
					}
				}
			}
		}
	}
	if b.ctx.Err() != nil {
		panic(brakeError{stopped(b.ctx)})
	}
	if b.marks > maxMarks {
		panic(brakeError{errors.New("в одном абзаце слишком много скобок и звездочек: раздели его пустыми строками")})
	}
	return nil
}

// wall прерывает сборку: библиотека об ошибке записи узнает только в конце.
type wall struct{ capped }

func (w *wall) Write(p []byte) (int, error) {
	n, err := w.capped.Write(p)
	if err != nil {
		panic(brakeError{err})
	}
	return n, nil
}

func markdown(ctx context.Context, q Request) (r Result, err error) {
	defer func() {
		e := recover()
		if e == nil {
			return
		}
		r, err = Result{}, errors.New("не вышло разобрать Markdown")
		if own, ok := e.(brakeError); ok {
			err = own.error
		}
	}()
	if strings.TrimSpace(q.Text) == "" {
		return Result{}, errors.New("пусто: нужен текст Markdown")
	}
	page, plain := wall{capped{ctx: ctx}}, wall{capped{ctx: ctx}}
	kinds := goldmark.WithExtensions(extension.Table, extension.Strikethrough, extension.TaskList)
	stop := goldmark.WithParserOptions(parser.WithInlineParsers(util.Prioritized(&brake{ctx: ctx}, 1)))
	safe := goldmark.New(kinds, stop, goldmark.WithRendererOptions(renderer.WithNodeRenderers(util.Prioritized(quiet{}, 1))))
	if err := safe.Convert([]byte(q.Text), &page); err != nil {
		return Result{}, errors.New("не вышло разобрать Markdown")
	}
	if err := goldmark.New(kinds, stop).Convert([]byte(q.Text), &plain); err != nil {
		return Result{}, errors.New("не вышло разобрать Markdown")
	}
	if page.Len()+plain.Len() > maxOut {
		return Result{}, errLarge
	}
	r = Result{Text: plain.String(), File: &File{Name: "page.html"}}
	if q.Opt["show"] != "html" {
		r.Page = page.String()
	}
	if strings.Contains(r.Text, "<!-- raw HTML omitted -->") {
		r.Notes = append(r.Notes, note("info", "HTML внутри Markdown пропущен"))
	}
	return r, nil
}
