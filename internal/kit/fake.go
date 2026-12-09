package kit

import (
	"bytes"
	"context"
	"encoding/csv"
	"errors"
	"fmt"
	"math/rand/v2"
	"strconv"
	"strings"
	"time"
	"unicode"
)

const (
	maxFakeRows   = 10_000
	maxFakeFields = 32
	maxName       = 63 // байт: столько помещается в имя PostgreSQL
	insertRows    = 500
	fakeDays      = 2192 // 2020-01-01 - 2025-12-31
	fakeDefault   = "id:id, name:name, email:email, created:date, total:number, active:bool"
)

// Выдуманные люди: имя и латиница. У фамилий женская форма добавляется через "а", с = не склоняется.
var (
	fakeWomen    = strings.Fields("Анна/anna Вера/vera Дарья/darya Елена/elena Ирина/irina Мария/maria Нина/nina Ольга/olga София/sofia Юлия/yulia")
	fakeMen      = strings.Fields("Антон/anton Борис/boris Глеб/gleb Денис/denis Егор/egor Иван/ivan Кирилл/kirill Максим/maxim Павел/pavel Роман/roman")
	fakeSurnames = strings.Fields("Орлов/orlov Зимин/zimin Лесков/leskov Рябов/ryabov Северин/severin Полянин/polyanin Марков/markov Тихонов/tikhonov Громов/gromov Ясенев/yasenev О'Рейн=/orein Кедр=/kedr")

	// FakeTypes: виды полей по порядку показа.
	FakeTypes = []string{"id", "name", "email", "date", "number", "bool", "uuid"}
)

type fakeField struct {
	name, kind string
	salt       uint64 // какое это по счету поле того же вида: иначе два числа в строке совпали бы
}

// fakeCell: raw - в JSON и SQL пишется без кавычек.
type fakeCell struct {
	text string
	raw  bool
}

func fakeRows(ctx context.Context, q Request) (Result, error) {
	rows, err := q.whole("rows", 10, 1, maxFakeRows, "строк")
	if err != nil {
		return Result{}, err
	}
	seed, err := q.whole("seed", 1, 0, 1<<31-1, "seed")
	if err != nil {
		return Result{}, err
	}
	fields, err := parseFields(q.Opt["fields"])
	if err != nil {
		return Result{}, err
	}
	var w fakeWriter
	switch q.Opt["format"] {
	case "", "json":
		w = &fakeJSON{fields: fields}
	case "csv":
		w = &fakeCSV{fields: fields}
	case "sql":
		if w, err = newFakeSQL(fields, q.Opt["table"], q.Opt["dialect"]); err != nil {
			return Result{}, err
		}
	default:
		return Result{}, errors.New("формат: json, csv или sql")
	}
	var b bytes.Buffer
	cells := make([]fakeCell, len(fields))
	for i := range rows {
		if ctx.Err() != nil {
			return Result{}, stopped(ctx)
		}
		for k, f := range fields {
			cells[k] = f.value(uint64(seed), i)
		}
		w.row(&b, i, i == rows-1, cells)
		if b.Len() > maxOut {
			return Result{}, errors.New("результат больше 32 МБ: убавь строки или поля")
		}
	}
	return Result{Text: b.String(), File: &File{Name: "rows." + w.ext()}}, nil
}

// whole: число из настройки; вне границ - ошибка, а не молчаливая замена.
func (q Request) whole(key string, def, lo, hi int, title string) (int, error) {
	v := strings.TrimSpace(q.Opt[key])
	if v == "" {
		return def, nil
	}
	n, err := strconv.Atoi(v)
	if err != nil || n < lo || n > hi {
		return 0, fmt.Errorf("%s: целое число от %d до %d", title, lo, hi)
	}
	return n, nil
}

// parseFields: "имя:вид, имя:вид".
func parseFields(s string) ([]fakeField, error) {
	if strings.TrimSpace(s) == "" {
		s = fakeDefault
	}
	parts := strings.Split(s, ",")
	if len(parts) > maxFakeFields {
		return nil, fmt.Errorf("полей может быть до %d", maxFakeFields)
	}
	var out []fakeField
	seen, kinds := map[string]int{}, map[string]uint64{}
	for i, p := range parts {
		name, kind, ok := strings.Cut(p, ":")
		name, kind = strings.TrimSpace(name), strings.TrimSpace(kind)
		if !ok {
			return nil, fmt.Errorf("поле %d: нужны имя и вид через двоеточие, например total:number", i+1)
		}
		if why := badName(name); why != "" {
			return nil, fmt.Errorf("поле %d: %s", i+1, why)
		}
		if !fakeKind(kind) {
			return nil, fmt.Errorf("поле %d: вид - один из %s", i+1, strings.Join(FakeTypes, ", "))
		}
		key := strings.ToLower(name)
		if was := seen[key]; was > 0 {
			return nil, fmt.Errorf("поле %d: имя уже занято полем %d", i+1, was)
		}
		seen[key] = i + 1
		out = append(out, fakeField{name, kind, kinds[kind]})
		kinds[kind]++
	}
	return out, nil
}

func fakeKind(kind string) bool {
	for _, k := range FakeTypes {
		if k == kind {
			return true
		}
	}
	return false
}

func badName(s string) string {
	for i, r := range s {
		if r != '_' && !unicode.IsLetter(r) && (i == 0 || !unicode.IsDigit(r)) {
			return "в имени - буквы, цифры и _, первой не цифра"
		}
	}
	switch {
	case s == "":
		return "имя пустое"
	case len(s) > maxName:
		return "имя длиннее 63 байт"
	}
	return ""
}

// value зависит только от seed, номера строки и вида: порядок полей и число строк значений не меняют.
func (f fakeField) value(seed uint64, row int) fakeCell {
	r := rand.NewPCG(seed, uint64(row)<<8|f.salt)
	pick := func(n int) int { return int(r.Uint64() % uint64(n)) }
	switch f.kind {
	case "id":
		return fakeCell{itoa(row + 1), true}
	case "name", "email":
		first, female := fakeMen, pick(2) == 0
		if female {
			first = fakeWomen
		}
		name, latin, _ := strings.Cut(first[pick(len(first))], "/")
		last, latinLast, _ := strings.Cut(fakeSurnames[pick(len(fakeSurnames))], "/")
		last, fixed := strings.CutSuffix(last, "=")
		if female && !fixed {
			last, latinLast = last+"а", latinLast+"a"
		}
		if f.kind == "name" {
			return fakeCell{name + " " + last, false}
		}
		return fakeCell{latin + "." + latinLast + itoa(row+1) + "@example.com", false}
	case "date":
		return fakeCell{time.Date(2020, 1, 1+pick(fakeDays), 0, 0, 0, 0, time.UTC).Format(time.DateOnly), false}
	case "number":
		return fakeCell{itoa(1 + pick(10_000)), true}
	case "bool":
		return fakeCell{strconv.FormatBool(pick(2) == 0), true}
	}
	hi, lo := r.Uint64()&^0xf000|0x4000, r.Uint64()&^(3<<62)|1<<63
	return fakeCell{fmt.Sprintf("%08x-%04x-%04x-%04x-%012x", hi>>32, hi>>16&0xffff, hi&0xffff, lo>>48, lo&(1<<48-1)), false}
}

type fakeWriter interface {
	row(b *bytes.Buffer, i int, last bool, cells []fakeCell)
	ext() string
}

type fakeJSON struct{ fields []fakeField }

func (w *fakeJSON) ext() string { return "json" }

func (w *fakeJSON) row(b *bytes.Buffer, i int, last bool, cells []fakeCell) {
	if i == 0 {
		b.WriteString("[\n")
	}
	b.WriteString("  {")
	for k, c := range cells {
		if k > 0 {
			b.WriteString(", ")
		}
		b.WriteString(quote(w.fields[k].name) + ": ")
		if c.raw {
			b.WriteString(c.text)
		} else {
			b.WriteString(quote(c.text))
		}
	}
	if last {
		b.WriteString("}\n]\n")
	} else {
		b.WriteString("},\n")
	}
}

type fakeCSV struct{ fields []fakeField }

func (w *fakeCSV) ext() string { return "csv" }

func (w *fakeCSV) row(b *bytes.Buffer, i int, _ bool, cells []fakeCell) {
	c := csv.NewWriter(b)
	line := make([]string, len(cells))
	if i == 0 {
		for k, f := range w.fields {
			line[k] = f.name
		}
		_ = c.Write(line)
	}
	for k, v := range cells {
		line[k] = v.text
	}
	_ = c.Write(line)
	c.Flush()
}

type fakeSQL struct{ head string }

// newFakeSQL: имена в кавычках диалекта, поэтому слова вроде order тоже годятся.
func newFakeSQL(fields []fakeField, table, dialect string) (fakeWriter, error) {
	mark := `"`
	switch dialect {
	case "", "postgres":
	case "mysql":
		mark = "`"
	default:
		return nil, errors.New("диалект: postgres или mysql")
	}
	if table = strings.TrimSpace(table); table == "" {
		table = "users"
	}
	if why := badName(table); why != "" {
		return nil, errors.New("таблица: " + why)
	}
	names := make([]string, len(fields))
	for i, f := range fields {
		names[i] = mark + f.name + mark
	}
	return &fakeSQL{"INSERT INTO " + mark + table + mark + " (" + strings.Join(names, ", ") + ") VALUES\n"}, nil
}

func (w *fakeSQL) ext() string { return "sql" }

func (w *fakeSQL) row(b *bytes.Buffer, i int, last bool, cells []fakeCell) {
	if i%insertRows == 0 {
		b.WriteString(w.head)
	}
	b.WriteString("  (")
	for k, c := range cells {
		if k > 0 {
			b.WriteString(", ")
		}
		if c.raw {
			b.WriteString(strings.ToUpper(c.text))
		} else {
			b.WriteString("'" + strings.ReplaceAll(c.text, "'", "''") + "'")
		}
	}
	if last || i%insertRows == insertRows-1 {
		b.WriteString(");\n")
	} else {
		b.WriteString("),\n")
	}
}
