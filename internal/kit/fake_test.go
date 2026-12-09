package kit

import (
	"encoding/csv"
	"encoding/json"
	"regexp"
	"strings"
	"testing"
)

const everyKind = "id:id, name:name, mail:email, day:date, n:number, m:number, on:bool, key:uuid"

func TestFakeRepeats(t *testing.T) {
	make := func(rows, seed, format, fields string) string {
		return good(t, do(t, "fake", "", "", "rows", rows, "seed", seed, "format", format, "fields", fields)).Text
	}
	full := make("10000", "0", "csv", everyKind)
	if full != make("10000", "0", "csv", everyKind) || full == make("10000", "1", "csv", everyKind) {
		t.Error("seed не определяет результат")
	}
	if !strings.HasPrefix(full, make("7", "0", "csv", everyKind)) {
		t.Error("начало не совпало с целым")
	}
	rows, err := csv.NewReader(strings.NewReader(full)).ReadAll()
	if err != nil || len(rows) != 10001 {
		t.Fatal(len(rows), err)
	}
	uuid, mail := regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-4[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$`), regexp.MustCompile(`^[a-z]+\.[a-z]+[0-9]+@example\.com$`)
	seen, same := map[string]bool{}, 0
	for _, r := range rows[1:] {
		if !uuid.MatchString(r[7]) || !mail.MatchString(r[2]) || seen[r[7]] || seen[r[2]] {
			t.Fatal(r)
		}
		seen[r[7]], seen[r[2]] = true, true
		if r[4] == r[5] {
			same++
		}
	}
	if same > 20 {
		t.Error("два числа в строке повторяют друг друга", same)
	}
	var list []map[string]any
	if err := json.Unmarshal([]byte(make("50", "0", "json", "key:uuid, name:name")), &list); err != nil || len(list) != 50 {
		t.Fatal(err)
	}
	for i, x := range list {
		if x["name"] != rows[i+1][1] || x["key"] != rows[i+1][7] {
			t.Fatal("порядок полей изменил значения", x, rows[i+1])
		}
	}
}

func TestFakeSQL(t *testing.T) {
	fields := "id:id, order:name, on:bool"
	text := good(t, do(t, "fake", "", "", "rows", "501", "seed", "3", "format", "sql", "fields", fields, "table", "select")).Text
	head := "INSERT INTO \"select\" (\"id\", \"order\", \"on\") VALUES\n"
	row := regexp.MustCompile(`^  \([0-9]+, '(?:[^']|'')+', (?:TRUE|FALSE)\)[,;]$`)
	parts := strings.Split(text, head)
	if len(parts) != 3 || strings.Count(text, ";\n") != 2 || !strings.HasSuffix(text, ");\n") || !strings.Contains(text, "О''Рейн") {
		t.Fatal(text[:300])
	}
	for _, line := range strings.Split(strings.TrimSpace(strings.ReplaceAll(text, head, "")), "\n") {
		if !row.MatchString("  " + strings.TrimSpace(line)) {
			t.Fatal(line)
		}
	}
	if my := good(t, do(t, "fake", "", "", "rows", "1", "format", "sql", "fields", fields, "dialect", "mysql")).Text; !strings.HasPrefix(my, "INSERT INTO `users` (`id`, `order`, `on`) VALUES\n  (1, '") {
		t.Error(my)
	}
	for _, bad := range [][]string{{"fields", "a"}, {"fields", "a:x"}, {"fields", ":id"}, {"fields", "a:id,A:id"}, {"fields", `a"b:id`}, {"fields", "1a:id"}, {"fields", "a:id,"}, {"fields", strings.Repeat("я", 32) + ":id"},
		{"fields", strings.Repeat("a:id,", 32) + "b:id"}, {"format", "sql", "table", "a; drop table b"}, {"format", "sql", "table", "a.b"}, {"rows", "0"}, {"rows", "10001"}, {"rows", "x"}, {"seed", "-1"}, {"format", "xml"}, {"format", "sql", "dialect", "x"}} {
		if do(t, "fake", "", "", bad...).Fault == nil {
			t.Errorf("принято: %.60q", bad)
		}
	}
}
