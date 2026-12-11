// Package kit: локальные преобразования для "Инструментов" окна и команды tim tool. Не хранит данные, не пишет в журнал,
// не ходит в сеть и не запускает программы.
package kit

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
)

const (
	MaxText   = 2 << 20
	MaxFile   = 16 << 20
	MaxOut    = 32 << 20 // результат целиком
	maxOut    = MaxOut
	maxDepth  = 128
	maxPixels = 20_000_000
	limit     = 5 * time.Second
	photoTime = 20 * time.Second // JPEG больше 20 мегапикселей
)

var tools = map[string]func(context.Context, Request) (Result, error){
	"json": formatJSON, "sql": formatSQL, "xml": formatXML,
	"time": explainTime, "cron": explainCron, "table": tableJSON, "yaml": jsonYAML, "number": convertNumber,
	"diff": compareTexts, "lists": compareLists, "text": changeText, "redact": redactText, "steps": runSteps, "escape": escapeText, "markdown": markdown,
	"base64": convertBase64, "b64image": convertImageText, "jwt": handleJWT, "url": handleURL, "html": convertHTML,
	"gzip": handleGzip, "qr": handleQR, "cert": readCertificate,
	"hash": sumHash, "password": makePasswords, "uuid": makeUUIDs, "lorem": makeText, "fake": fakeRows,
	"jsonpath": selectJSON, "regex": matchRegex, "xsd": checkSchema,
	"image": convertImage, "vision": simulateVision,
}

// slots: библиотека без отмены дорабатывает в фоне, поэтому одновременно таких не больше трех.
var slots = make(chan struct{}, 3)

type Request struct {
	Tool string            `json:"tool"`
	Text string            `json:"text"`
	More string            `json:"more"` // второе поле: другой текст, ключ, выражение, схема
	Opt  map[string]string `json:"opt"`
	Name string            `json:"name"` // имя выбранного файла, без пути
	File []byte            `json:"-"`
	// Whole: результат целиком, без сокращений для экрана. Time: свой срок вместо обычного.
	Whole bool          `json:"-"`
	Time  time.Duration `json:"-"`
}

type Result struct {
	Text  string    `json:"text,omitempty"`
	Facts []Fact    `json:"facts,omitempty"`
	Table *Table    `json:"table,omitempty"`
	Diff  []Row     `json:"diff,omitempty"`
	Marks []Span    `json:"marks,omitempty"`
	Page  string    `json:"page,omitempty"` // разметка превью: страница собирает ее заново без атрибутов
	Shots []Picture `json:"shots,omitempty"`
	Notes []Note    `json:"notes,omitempty"`
	File  *File     `json:"file,omitempty"`
	// Partial: Text - только показ, настоящий результат в File.
	Partial bool   `json:"partial,omitempty"`
	Fault   *Fault `json:"fault,omitempty"`
}

type Fact struct {
	Key   string `json:"key"`
	Value string `json:"value"`
	Level string `json:"level,omitempty"`
	Group string `json:"group,omitempty"`
}

type Table struct {
	Head []string   `json:"head"`
	Rows [][]string `json:"rows"`
	All  int        `json:"all"` // сколько строк всего: показаны не все
}

type Span struct {
	Text string `json:"t"`
	On   bool   `json:"on,omitempty"` // отмечено; без текста - пустое совпадение
}

type Note struct {
	Level string `json:"level"`
	Text  string `json:"text"`
	Bare  string `json:"-"` // то же без кусков ввода: для журналов и stderr
}

// File: результат, который сохраняют файлом.
type File struct {
	Name string `json:"name"`
	Data []byte `json:"data"`
}

type Picture struct {
	Title  string `json:"title"`
	Width  int    `json:"width"`
	Height int    `json:"height"`
	Size   int    `json:"size,omitempty"`
	PNG    []byte `json:"png"`
}

// Fault: что не так и где. Offset - в единицах UTF-16, как считает поле ввода; -1 - место неизвестно.
type Fault struct {
	Text   string `json:"text"`
	Bare   string `json:"-"` // то же без кусков ввода
	Line   int    `json:"line,omitempty"`
	Col    int    `json:"col,omitempty"`
	Offset int    `json:"offset"`
	More   bool   `json:"more,omitempty"`  // ошибка во втором поле
	Large  bool   `json:"large,omitempty"` // снимок не войдет в этот формат, пока его не уменьшить
}

func (f *Fault) Error() string { return f.Text }

// Quiet: сообщение, которое не повторяет ввод.
func (f *Fault) Quiet() string {
	if f.Bare != "" {
		return f.Bare
	}
	return f.Text
}

func (n Note) Quiet() string {
	if n.Bare != "" {
		return n.Bare
	}
	return n.Text
}

// Run выполняет одну операцию. Ошибка данных лежит в Result.Fault.
func Run(ctx context.Context, q Request) Result {
	tool := tools[q.Tool]
	if tool == nil {
		return failed(errors.New("такого инструмента нет"))
	}
	if len(q.Text) > MaxText || len(q.More) > MaxText {
		return failed(errors.New("текст больше 2 МБ: столько tim не обрабатывает"))
	}
	if most := FileLimit(q.Tool); len(q.File) > most {
		return failed(fmt.Errorf("файл больше %d МБ: столько tim не обрабатывает", most>>20))
	}
	term := limit
	if (q.Tool == "image" || q.Tool == "vision") && bigPhoto(q.File) || q.Tool == "vision" && q.Opt["do"] == "save" {
		term = photoTime
	}
	if q.Time > 0 {
		term = q.Time
	}
	ctx, cancel := context.WithTimeoutCause(ctx, term, fmt.Errorf("не уложились в %.0f секунд: уменьши данные", term.Seconds()))
	defer cancel()
	select {
	case slots <- struct{}{}:
	case <-ctx.Done():
		return failed(stopped(ctx))
	}
	done := make(chan Result, 1)
	go func() {
		defer func() { <-slots }()
		// Содержимое паники может включать ввод, поэтому наружу оно не идет.
		defer func() {
			if recover() != nil {
				done <- failed(errors.New("эти данные разобрать не вышло"))
			}
		}()
		r, err := tool(ctx, q)
		if err != nil {
			r = failed(err)
		}
		done <- r
	}()
	select {
	case r := <-done:
		return r
	case <-ctx.Done():
		return failed(stopped(ctx))
	}
}

func stopped(ctx context.Context) error {
	if errors.Is(ctx.Err(), context.DeadlineExceeded) {
		return context.Cause(ctx)
	}
	return errors.New("остановлено")
}

func failed(err error) Result {
	if f, ok := errors.AsType[*Fault](err); ok {
		return Result{Fault: f}
	}
	return Result{Fault: &Fault{Text: err.Error(), Offset: -1}}
}

// at: ошибка в байте n текста s.
func at(s string, n int, text string) *Fault {
	n = max(0, min(n, len(s)))
	before := s[:n]
	line := strings.Count(before, "\n") + 1
	last := before[strings.LastIndexByte(before, '\n')+1:]
	return &Fault{Text: text, Line: line, Col: utf8.RuneCountInString(last) + 1, Offset: units(before)}
}

// atLine: ошибка в начале строки line.
func atLine(s string, line int, text string) *Fault {
	n := 0
	for range line - 1 {
		i := strings.IndexByte(s[n:], '\n')
		if i < 0 {
			break
		}
		n += i + 1
	}
	return at(s, n, text)
}

func units(s string) int {
	n := 0
	for _, r := range s {
		n++
		if r > 0xffff {
			n++
		}
	}
	return n
}

func (q Request) num(key string, def, lo, hi int) int {
	n, err := strconv.Atoi(q.Opt[key])
	if err != nil {
		return def
	}
	return max(lo, min(n, hi))
}

func (q Request) on(key string) bool { return q.Opt[key] == "on" }

func note(level, format string, args ...any) Note {
	return Note{Level: level, Text: fmt.Sprintf(format, args...)}
}

func itoa(n int) string { return strconv.Itoa(n) }

// plural: 1 строка, 2 строки, 5 строк.
func plural(n int, one, few, many string) string {
	word := many
	switch d, h := n%10, n%100; {
	case d == 1 && h != 11:
		word = one
	case d >= 2 && d <= 4 && (h < 12 || h > 14):
		word = few
	}
	return strconv.Itoa(n) + " " + word
}
