// Package reqbook: сохраненные запросы, окружения и история запусков. Файлы одни у окна и терминала. Секретов в них нет:
// они отбрасываются при записи, кто бы ее ни просил.
package reqbook

import (
	"crypto/rand"
	"encoding/json"
	"errors"
	"path/filepath"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/TimurTurdyev/tim/internal/config"
	"github.com/TimurTurdyev/tim/internal/httpreq"
	"github.com/TimurTurdyev/tim/internal/kit"
)

const (
	bookSchema     = "tim.requests/1"
	maxBook        = 8 << 20
	maxTemplate    = 256 << 10
	maxCollections = 100
	maxRequests    = 500
	maxEnvs        = 50
	maxVars        = 100
	maxValue       = 8 << 10
	maxName        = 60
)

var (
	// ErrStale: за это время запись изменили, удалили или создали заново.
	ErrStale = errors.New("это уже изменили или удалили в другом месте: открой заново")
	ErrBusy  = errors.New("такое имя уже есть")
	ErrNone  = errors.New("такого нет")

	errBook = errors.New("файл запросов не разобрать, он оставлен как есть: requests/book.json рядом с config.toml")
)

// Mark: постоянный номер и версия. Версия новая при каждой записи, номер - только у новой записи.
type Mark struct {
	ID  string `json:"id"`
	Rev string `json:"rev"`
}

type Collection struct {
	Mark
	Name string `json:"name"`
}

type Request struct {
	Mark
	Collection string           `json:"collection"` // номер коллекции
	Name       string           `json:"name"`
	Template   httpreq.Template `json:"template"`
}

// Env: окружение. У секретной переменной хранится только имя.
type Env struct {
	Mark
	Name string        `json:"name"`
	Vars []httpreq.Var `json:"vars"`
}

type Book struct {
	Schema      string       `json:"schema"`
	Collections []Collection `json:"collections"`
	Requests    []Request    `json:"requests"`
	Envs        []Env        `json:"environments"`
}

// Path: где лежат запросы.
func Path() string { return filepath.Join(filepath.Dir(config.Path()), "requests", "book.json") }

// Load читает все; списки - по алфавиту.
func Load() (Book, error) {
	data, err := load(Path(), maxBook)
	if err != nil {
		return empty(), err
	}
	b, err := parse(data)
	if err != nil {
		return empty(), err
	}
	low := strings.ToLower
	slices.SortStableFunc(b.Collections, func(x, y Collection) int { return strings.Compare(low(x.Name), low(y.Name)) })
	slices.SortStableFunc(b.Requests, func(x, y Request) int { return strings.Compare(low(x.Name), low(y.Name)) })
	slices.SortStableFunc(b.Envs, func(x, y Env) int { return strings.Compare(low(x.Name), low(y.Name)) })
	return b, nil
}

func empty() Book {
	return Book{Schema: bookSchema, Collections: []Collection{}, Requests: []Request{}, Envs: []Env{}}
}

func parse(data []byte) (Book, error) {
	b := empty()
	if data == nil {
		return b, nil
	}
	if kit.StrictJSON(data, &b) != nil || b.Schema != bookSchema || !b.sound() {
		return b, errBook
	}
	return b, nil
}

// sound: номера и имена не повторяются, у каждого запроса есть коллекция. Иначе непонятно, что править.
func (b Book) sound() bool {
	ids, names := map[string]bool{}, map[string]bool{}
	fresh := func(m Mark, scope, name string) bool {
		key := scope + "/" + strings.ToLower(name)
		if m.ID == "" || m.Rev == "" || ids[m.ID] || names[key] || CheckName(name) != nil {
			return false
		}
		ids[m.ID], names[key] = true, true
		return true
	}
	for _, c := range b.Collections {
		if !fresh(c.Mark, "collection", c.Name) {
			return false
		}
	}
	for _, r := range b.Requests {
		if !slices.ContainsFunc(b.Collections, func(c Collection) bool { return c.ID == r.Collection }) || !fresh(r.Mark, r.Collection, r.Name) || httpreq.CheckKept(r.Template) != nil {
			return false
		}
	}
	for _, e := range b.Envs {
		if !fresh(e.Mark, "env", e.Name) || checkVars(e.Vars) != nil {
			return false
		}
	}
	return true
}

func edit(fn func(b *Book) error) error {
	return change(Path(), maxBook, func(was []byte) ([]byte, error) {
		b, err := parse(was)
		if err != nil {
			return nil, err
		}
		if err := fn(&b); err != nil {
			return nil, err
		}
		data, err := json.MarshalIndent(b, "", "  ")
		return append(data, '\n'), err
	})
}

func mark(old Mark) Mark {
	if old.ID == "" {
		old.ID = rand.Text()
	}
	return Mark{ID: old.ID, Rev: rand.Text()}
}

// spot: место записи под замком. Пустой номер - новая; чужая версия - ErrStale.
func spot[T any](list []T, seen Mark, of func(T) Mark) (int, error) {
	if seen.ID == "" {
		return -1, nil
	}
	i := slices.IndexFunc(list, func(x T) bool { return of(x).ID == seen.ID })
	if i < 0 || of(list[i]).Rev != seen.Rev {
		return -1, ErrStale
	}
	return i, nil
}

// SaveCollection заводит коллекцию или меняет ее имя.
func SaveCollection(c Collection) (Collection, error) {
	c.Name = strings.TrimSpace(c.Name)
	if err := CheckName(c.Name); err != nil {
		return c, err
	}
	seen := c.Mark
	c.Mark = mark(seen)
	return c, edit(func(b *Book) error {
		i, err := spot(b.Collections, seen, func(x Collection) Mark { return x.Mark })
		if err != nil {
			return err
		}
		if slices.ContainsFunc(b.Collections, func(x Collection) bool { return x.ID != c.ID && strings.EqualFold(x.Name, c.Name) }) {
			return ErrBusy
		}
		if i >= 0 {
			b.Collections[i] = c
			return nil
		}
		if len(b.Collections) >= maxCollections {
			return errors.New("коллекций уже 100: убери лишние")
		}
		b.Collections = append(b.Collections, c)
		return nil
	})
}

// DropCollection убирает коллекцию вместе с запросами, которые человек в ней видел. seen - их версии.
func DropCollection(m Mark, seen []Mark) error {
	return edit(func(b *Book) error {
		i, err := spot(b.Collections, m, func(x Collection) Mark { return x.Mark })
		if err != nil || i < 0 {
			return ErrStale
		}
		mine := func(r Request) bool { return r.Collection == m.ID }
		n := 0
		for _, r := range b.Requests {
			if mine(r) {
				if n++; !slices.Contains(seen, r.Mark) {
					return ErrStale
				}
			}
		}
		if n != len(seen) {
			return ErrStale
		}
		b.Requests = slices.DeleteFunc(b.Requests, mine)
		b.Collections = slices.Delete(b.Collections, i, i+1)
		return nil
	})
}

// SaveRequest записывает шаблон без секретов: что вернулось, то и на диске.
func SaveRequest(r Request) (Request, error) {
	r.Name = strings.TrimSpace(r.Name)
	if err := CheckName(r.Name); err != nil {
		return r, err
	}
	r.Template, _ = httpreq.Keep(r.Template)
	if err := httpreq.CheckKept(r.Template); err != nil {
		return r, err
	}
	if data, err := json.Marshal(r.Template); err != nil || len(data) > maxTemplate {
		return r, errors.New("шаблон больше 256 КБ: большое тело держи в файле")
	}
	seen := r.Mark
	r.Mark = mark(seen)
	return r, edit(func(b *Book) error {
		i, err := spot(b.Requests, seen, func(x Request) Mark { return x.Mark })
		if err != nil {
			return err
		}
		if !slices.ContainsFunc(b.Collections, func(c Collection) bool { return c.ID == r.Collection }) {
			return ErrStale
		}
		if slices.ContainsFunc(b.Requests, func(x Request) bool {
			return x.ID != r.ID && x.Collection == r.Collection && strings.EqualFold(x.Name, r.Name)
		}) {
			return ErrBusy
		}
		if i >= 0 {
			b.Requests[i] = r
			return nil
		}
		if len(b.Requests) >= maxRequests {
			return errors.New("запросов уже 500: убери лишние")
		}
		b.Requests = append(b.Requests, r)
		return nil
	})
}

func DropRequest(m Mark) error {
	return edit(func(b *Book) error {
		i, err := spot(b.Requests, m, func(x Request) Mark { return x.Mark })
		if err != nil || i < 0 {
			return ErrStale
		}
		b.Requests = slices.Delete(b.Requests, i, i+1)
		return nil
	})
}

// SaveEnv записывает окружение; значения секретных переменных отбрасываются.
func SaveEnv(e Env) (Env, error) {
	e.Name = strings.TrimSpace(e.Name)
	if err := CheckName(e.Name); err != nil {
		return e, err
	}
	e.Vars = slices.Clone(e.Vars)
	if e.Vars == nil {
		e.Vars = []httpreq.Var{}
	}
	for i := range e.Vars {
		e.Vars[i].Name = strings.TrimSpace(e.Vars[i].Name)
		if e.Vars[i].Secret {
			e.Vars[i].Value = ""
		}
	}
	if err := checkVars(e.Vars); err != nil {
		return e, err
	}
	seen := e.Mark
	e.Mark = mark(seen)
	return e, edit(func(b *Book) error {
		i, err := spot(b.Envs, seen, func(x Env) Mark { return x.Mark })
		if err != nil {
			return err
		}
		if slices.ContainsFunc(b.Envs, func(x Env) bool { return x.ID != e.ID && strings.EqualFold(x.Name, e.Name) }) {
			return ErrBusy
		}
		if i >= 0 {
			b.Envs[i] = e
			return nil
		}
		if len(b.Envs) >= maxEnvs {
			return errors.New("окружений уже 50: убери лишние")
		}
		b.Envs = append(b.Envs, e)
		return nil
	})
}

func DropEnv(m Mark) error {
	return edit(func(b *Book) error {
		i, err := spot(b.Envs, m, func(x Env) Mark { return x.Mark })
		if err != nil || i < 0 {
			return ErrStale
		}
		b.Envs = slices.Delete(b.Envs, i, i+1)
		return nil
	})
}

func checkVars(list []httpreq.Var) error {
	if len(list) > maxVars {
		return errors.New("переменных больше 100")
	}
	seen := map[string]bool{}
	for _, v := range list {
		if err := httpreq.CheckVarName(v.Name); err != nil {
			return err
		}
		switch {
		case seen[v.Name]:
			return errors.New("переменная " + v.Name + " записана дважды")
		case v.Secret && v.Value != "":
			return errors.New("у секретной переменной " + v.Name + " не должно быть значения")
		case len(v.Value) > maxValue || !utf8.ValidString(v.Value):
			return errors.New("значение " + v.Name + " больше 8 КБ или не текст")
		case strings.Contains(v.Value, "{{"):
			return errors.New("в значении " + v.Name + " есть {{: ссылки внутри значений не раскрываются")
		}
		if httpreq.CheckURLText(v.Value) != nil && strings.Contains(v.Value, "://") {
			return errors.New("в значении " + v.Name + " адрес с паролем: такое не сохраняется")
		}
		seen[v.Name] = true
	}
	return nil
}

// CheckName: имя коллекции, запроса или окружения. Косая черта занята: коллекция/запрос.
func CheckName(s string) error {
	switch {
	case s == "":
		return errors.New("впиши имя")
	case utf8.RuneCountInString(s) > maxName:
		return errors.New("имя длиннее 60 знаков")
	case strings.ContainsFunc(s, func(r rune) bool {
		return r == '/' || r == utf8.RuneError || unicode.IsControl(r) || unicode.Is(unicode.Bidi_Control, r)
	}) || strings.TrimSpace(s) != s || strings.HasPrefix(s, "-"):
		return errors.New("в имени не бывает косой черты и управляющих знаков, а первым не ставится дефис")
	}
	return nil
}

// FindRequest: запрос по "коллекция/имя" или по одному имени, если оно единственное.
func (b Book) FindRequest(s string) (Request, error) {
	where, name, scoped := strings.Cut(s, "/")
	if !scoped {
		name = s
	}
	var found []Request
	for _, r := range b.Requests {
		if strings.EqualFold(r.Name, name) && (!scoped || strings.EqualFold(b.CollectionName(r.Collection), where)) {
			found = append(found, r)
		}
	}
	switch len(found) {
	case 0:
		return Request{}, ErrNone
	case 1:
		return found[0], nil
	}
	return Request{}, errors.New("таких имен несколько: назови с коллекцией, коллекция/имя")
}

func (b Book) FindEnv(name string) (Env, error) {
	if i := slices.IndexFunc(b.Envs, func(e Env) bool { return strings.EqualFold(e.Name, name) }); i >= 0 {
		return b.Envs[i], nil
	}
	return Env{}, ErrNone
}

func (b Book) FindCollection(name string) (Collection, error) {
	if i := slices.IndexFunc(b.Collections, func(c Collection) bool { return strings.EqualFold(c.Name, name) }); i >= 0 {
		return b.Collections[i], nil
	}
	return Collection{}, ErrNone
}

func (b Book) CollectionName(id string) string {
	if i := slices.IndexFunc(b.Collections, func(c Collection) bool { return c.ID == id }); i >= 0 {
		return b.Collections[i].Name
	}
	return ""
}

// In: запросы одной коллекции.
func (b Book) In(id string) []Request {
	out := []Request{}
	for _, r := range b.Requests {
		if r.Collection == id {
			out = append(out, r)
		}
	}
	return out
}
