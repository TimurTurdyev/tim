package kit

import (
	"context"
	"errors"
	"fmt"
	"math/big"
	"strconv"
	"strings"
	"time"
	_ "time/tzdata" // на сервере без базы поясов зоны тоже работают

	"github.com/TimurTurdyev/tim/internal/conv"
	"github.com/TimurTurdyev/tim/internal/cronx"
)

var weekdays = []string{"воскресенье", "понедельник", "вторник", "среда", "четверг", "пятница", "суббота"}

func ago(t time.Time) string {
	d := time.Until(t).Round(time.Second)
	past := d < 0
	if past {
		d = -d
	}
	var s string
	switch {
	case d < time.Second:
		return "сейчас"
	case d < time.Minute:
		s = plural(int(d.Seconds()), "секунду", "секунды", "секунд")
	case d < time.Hour:
		s = plural(int(d.Minutes()), "минуту", "минуты", "минут")
	case d < 48*time.Hour:
		s = plural(int(d.Hours()), "час", "часа", "часов")
	default:
		s = plural(int(d.Hours()/24), "день", "дня", "дней")
	}
	if past {
		return s + " назад"
	}
	return "через " + s
}

func explainTime(_ context.Context, q Request) (Result, error) {
	loc := time.Local
	if z := q.Opt["zone"]; z != "" {
		l, err := time.LoadLocation(z)
		if err != nil {
			return Result{}, errors.New("такого часового пояса нет")
		}
		loc = l
	}
	s := strings.TrimSpace(q.Text)
	t, err := conv.ParseTime(s, loc)
	if n, e := strconv.ParseInt(s, 10, 64); e == nil {
		switch q.Opt["unit"] {
		case "s":
			t = time.Unix(n, 0)
		case "ms":
			t = time.UnixMilli(n)
		case "us":
			t = time.UnixMicro(n)
		}
	}
	if err != nil {
		return Result{}, errors.New("дату не понять: подойдет 1797984000, 2026-12-23 14:30, 23.12.2026 или 2026-12-23T14:30:00Z")
	}
	if t.Year() < 1 || t.Year() > 9999 {
		return Result{}, errors.New("год за пределами 1-9999: проверь, секунды это или миллисекунды")
	}
	t = t.In(loc)
	_, week := t.ISOWeek()
	return Result{Facts: []Fact{
		{Key: "Дата", Value: t.Format("2006-01-02 15:04:05.999 MST")}, {Key: "День", Value: fmt.Sprintf("%s, неделя %d, день года %d", weekdays[t.Weekday()], week, t.YearDay())}, {Key: "Когда", Value: ago(t)},
		{Key: "UTC", Value: t.UTC().Format("2006-01-02 15:04:05.999")}, {Key: "ISO 8601", Value: t.Format(time.RFC3339Nano)}, {Key: "Для писем", Value: t.Format(time.RFC1123Z)},
		{Key: "Unix, секунды", Value: strconv.FormatInt(t.Unix(), 10)}, {Key: "Миллисекунды", Value: strconv.FormatInt(t.UnixMilli(), 10)},
	}}, nil
}

func explainCron(_ context.Context, q Request) (Result, error) {
	s, err := cronx.Parse(q.Text)
	if err != nil {
		return Result{}, err
	}
	about := []rune(s.Describe())
	about[0] = []rune(strings.ToUpper(string(about[0])))[0]
	r := Result{Facts: []Fact{{Key: "Смысл", Value: string(about)}}}
	for _, f := range s.Fields() {
		name := []rune(f[0])
		r.Facts = append(r.Facts, Fact{Key: strings.ToUpper(string(name[:1])) + string(name[1:]), Value: f[1] + " - " + f[2], Group: "По полям"})
	}
	next := s.Next(time.Now(), q.num("n", 10, 1, 50))
	if len(next) == 0 {
		r.Notes = append(r.Notes, note("warn", "Такого дня не бывает: задача не запустится"))
	}
	t := &Table{Head: []string{"Запуск", "День", "Когда"}, All: len(next)}
	for _, n := range next {
		t.Rows = append(t.Rows, []string{n.Format("2006-01-02 15:04"), weekdays[n.Weekday()], ago(n)})
		r.Text += n.Format("2006-01-02 15:04") + "\n"
	}
	r.Table = t
	return r, nil
}

// parseNumber: base 0 - по приставке. Приставка должна подходить основанию: 0b1 в шестнадцатеричной - это число.
func parseNumber(s string, base int) (*big.Int, error) {
	t := strings.ToLower(strings.Join(strings.Fields(strings.ReplaceAll(s, "_", "")), ""))
	neg := strings.HasPrefix(t, "-")
	t = strings.TrimPrefix(strings.TrimPrefix(t, "-"), "+")
	for prefix, b := range map[string]int{"0x": 16, "0b": 2, "0o": 8} {
		if strings.HasPrefix(t, prefix) && (base == 0 || base == b) {
			base, t = b, t[2:]
		}
	}
	if base == 0 {
		base = 10
	}
	n, ok := new(big.Int).SetString(t, base)
	if !ok || strings.HasPrefix(t, "-") || strings.HasPrefix(t, "+") {
		if strings.ContainsAny(t, ".,") {
			return nil, errors.New("дробные числа не переводятся, только целые")
		}
		return nil, fmt.Errorf("это не целое число с основанием %d", base)
	}
	if neg {
		n.Neg(n)
	}
	return n, nil
}

func convertNumber(_ context.Context, q Request) (Result, error) {
	if len(q.Text) > 5000 {
		return Result{}, errors.New("число длиннее 5000 знаков")
	}
	base, _ := strconv.Atoi(q.Opt["base"])
	n, err := parseNumber(q.Text, base)
	if err != nil {
		return Result{}, err
	}
	group := func(s string, by int) string {
		sign := ""
		if s[0] == '-' {
			sign, s = "-", s[1:]
		}
		var parts []string
		for len(s) > by {
			parts = append([]string{s[len(s)-by:]}, parts...)
			s = s[:len(s)-by]
		}
		return sign + strings.Join(append([]string{s}, parts...), " ")
	}
	r := Result{Facts: []Fact{{Key: "Десятичное", Value: n.Text(10)}, {Key: "Шестнадцатеричное", Value: conv.Hex(n)}, {Key: "Восьмеричное", Value: n.Text(8)},
		{Key: "Двоичное", Value: group(n.Text(2), 4)}, {Key: "Занимает", Value: plural(n.BitLen(), "бит", "бита", "бит")}}}
	if n.Sign() < 0 && n.BitLen() <= 63 {
		r.Facts = append(r.Facts, Fact{Key: "В памяти, 64 бита", Value: fmt.Sprintf("0x%016x", uint64(n.Int64()))})
	}
	return r, nil
}
