// Package httpreq: один HTTP-запрос по шаблону - подстановка переменных, проверка, отправка и разбор ответа. Сам ничего
// не хранит, не пишет в журнал и не повторяет отправку. В текстах ошибок нет значений из запроса.
package httpreq

import (
	"fmt"
	"slices"
	"strings"
	"time"
)

const (
	MaxURL       = 8 << 10
	MaxRows      = 100 // параметров и заголовков, каждых
	MaxHeaders   = 64 << 10
	MaxText      = 2 << 20
	MaxFile      = 16 << 20
	MaxSecret    = 64 << 10
	MaxAnswer    = 16 << 20 // после распаковки
	maxAnswerTop = 256 << 10

	UsualTime = 30 * time.Second
	MinTime   = time.Second
	MaxTime   = 10 * time.Minute
)

// Виды тела. Пустой вид - тела нет вовсе, это не то же, что пустой текст.
const (
	BodyText = "text"
	BodyJSON = "json"
)

// Виды авторизации; пустой - без нее.
const (
	AuthBearer = "bearer"
	AuthBasic  = "basic"
	AuthKey    = "key"
)

const usualKeyHeader = "X-API-Key"

// Methods: что умеет отправлять tim.
var Methods = []string{"GET", "HEAD", "POST", "PUT", "PATCH", "DELETE", "OPTIONS"}

// Pair: параметр или заголовок. Bare - параметр без знака "=".
type Pair struct {
	Name   string `json:"name"`
	Value  string `json:"value,omitempty"`
	Bare   bool   `json:"bare,omitempty"`
	Off    bool   `json:"off,omitempty"`
	Secret bool   `json:"secret,omitempty"` // значение не сохраняется
}

type Auth struct {
	Kind   string `json:"kind,omitempty"`
	Header string `json:"header,omitempty"` // только у key
	User   string `json:"user,omitempty"`   // только у basic
	Value  string `json:"value,omitempty"`
}

// Template: запрос, как его набрали, с {{переменными}}.
type Template struct {
	Method   string `json:"method"`
	URL      string `json:"url"`
	Query    []Pair `json:"query,omitempty"`
	Headers  []Pair `json:"headers,omitempty"`
	Auth     Auth   `json:"auth,omitzero"`
	BodyKind string `json:"body_kind,omitempty"`
	Body     string `json:"body,omitempty"`
}

// Var: переменная со значением на этот запуск.
type Var struct {
	Name   string `json:"name"`
	Value  string `json:"value,omitempty"`
	Secret bool   `json:"secret,omitempty"`
}

// Field: заголовок, как он уйдет или пришел.
type Field struct {
	Name   string `json:"name"`
	Value  string `json:"value"`
	Secret bool   `json:"secret,omitempty"`
}

// Fault: что не так в запросе и в какой его части: url, query, headers, auth, body, vars.
type Fault struct {
	Part    string   `json:"part"`
	Text    string   `json:"text"`
	Missing []string `json:"missing,omitempty"` // переменные без значения
	Offset  int      `json:"offset"`            // место в теле в единицах UTF-16, -1 - неизвестно
}

func (f *Fault) Error() string { return f.Text }

// Changes: метод может что-то изменить на сервере.
func Changes(method string) bool { return !slices.Contains([]string{"GET", "HEAD", "OPTIONS"}, method) }

func fault(part, format string, args ...any) *Fault {
	return &Fault{Part: part, Text: fmt.Sprintf(format, args...), Offset: -1}
}

// check: пределы и виды, не зависящие от переменных.
func (t Template) check() error {
	switch {
	case !slices.Contains(Methods, t.Method):
		return fault("url", "метод - один из: %s", strings.Join(Methods, ", "))
	case len(t.URL) > MaxURL:
		return fault("url", "адрес длиннее 8 КБ")
	case len(t.Query) > MaxRows:
		return fault("query", "параметров больше 100")
	case len(t.Headers) > MaxRows:
		return fault("headers", "заголовков больше 100")
	case t.BodyKind != "" && t.BodyKind != BodyText && t.BodyKind != BodyJSON:
		return fault("body", "такого вида тела нет")
	case t.BodyKind == "" && t.Body != "":
		return fault("body", "тело набрано, но выбрано \"без тела\"")
	case len(t.Body) > MaxText:
		return fault("body", "тело больше 2 МБ")
	case !slices.Contains([]string{"", AuthBearer, AuthBasic, AuthKey}, t.Auth.Kind):
		return fault("auth", "такой авторизации нет")
	}
	return nil
}
