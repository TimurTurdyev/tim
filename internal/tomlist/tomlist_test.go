package tomlist

import "testing"

func TestWrite(t *testing.T) {
	only := func(i ...int) map[int]bool {
		out := map[int]bool{}
		for _, n := range i {
			out[n] = true
		}
		return out
	}
	const column = "# мое\nsites = [\n  \"a.ru\", # первый\n  # заметка\n  'b.ru' # второй\n]\nx = 1 # хвост\n"
	for name, c := range map[string]struct {
		in, out string
		drop    map[int]bool
		swap    map[int]string
		add     []string
	}{
		"добавить в строку":             {in: `sites = ["a.ru"] # мои` + "\n", add: []string{"b.ru"}, out: `sites = ["a.ru", "b.ru"] # мои` + "\n"},
		"запятая в конце":               {in: `sites = ["a.ru",]`, add: []string{"b.ru"}, out: `sites = ["a.ru", "b.ru",]`},
		"добавить в столбик":            {in: column, add: []string{"c.ru"}, out: "# мое\nsites = [\n  \"a.ru\", # первый\n  # заметка\n  'b.ru', # второй\n  \"c.ru\",\n]\nx = 1 # хвост\n"},
		"убрать из столбика":            {in: column, drop: only(1), out: "# мое\nsites = [\n  \"a.ru\", # первый\n  # заметка\n]\nx = 1 # хвост\n"},
		"убрать первый и добавить":      {in: column, drop: only(0), add: []string{"c.ru"}, out: "# мое\nsites = [\n  # заметка\n  'b.ru', # второй\n  \"c.ru\",\n]\nx = 1 # хвост\n"},
		"убрать все из столбика":        {in: column, drop: only(0, 1), out: "# мое\nsites = [\n  # заметка\n]\nx = 1 # хвост\n"},
		"заменить":                      {in: column, swap: map[int]string{1: "c.ru"}, out: "# мое\nsites = [\n  \"a.ru\", # первый\n  # заметка\n  \"c.ru\" # второй\n]\nx = 1 # хвост\n"},
		"убрать из середины":            {in: `sites = ["a.ru", "b.ru", "c.ru"]`, drop: only(1), out: `sites = ["a.ru", "c.ru"]`},
		"убрать хвост":                  {in: `sites = ["a.ru", "b.ru", "c.ru"]`, drop: only(1, 2), out: `sites = ["a.ru"]`},
		"убрать последний":              {in: `sites = [ "a.ru" ]`, drop: only(0), out: `sites = [  ]`},
		"убрать единственный с запятой": {in: `sites = ["a.ru",]`, drop: only(0), out: `sites = []`},
		"пустой":                        {in: "sites = []\n", add: []string{"a.ru"}, out: "sites = [\"a.ru\"]\n"},
		"внутри комментарий":            {in: "sites = [\n  # пусто\n]\n", add: []string{"a.ru"}, out: "sites = [\n  # пусто\n  \"a.ru\",\n]\n"},
		"ключа нет":                     {in: "dev = '''\n[не таблица]\n'''\n\n# про проекты\n[[project]]\nname = \"x\" # sites = []\n", add: []string{"a.ru"}, out: "dev = '''\n[не таблица]\n'''\nsites = [\"a.ru\"]\n\n# про проекты\n[[project]]\nname = \"x\" # sites = []\n"},
		"одни таблицы":                  {in: "# про проекты\n[tunnel]\nport = 1\n", add: []string{"a.ru"}, out: "sites = [\"a.ru\"]\n\n# про проекты\n[tunnel]\nport = 1\n"},
		"пустой файл":                   {in: "", add: []string{"a.ru", "b.ru", "c.ru", "d.ru"}, out: "sites = [\n  \"a.ru\",\n  \"b.ru\",\n  \"c.ru\",\n  \"d.ru\",\n]\n"},
		"без перевода строки":           {in: `dev = "~/Dev"`, add: []string{"a.ru"}, out: "dev = \"~/Dev\"\nsites = [\"a.ru\"]\n"},
		"виндовые строки":               {in: "sites = [\r\n  \"a.ru\"\r\n]\r\n", add: []string{"b.ru"}, out: "sites = [\r\n  \"a.ru\",\r\n  \"b.ru\",\r\n]\r\n"},
		"в кавычках и с решеткой":       {in: "note = \"[ # \\\" ]\"\n\"sites\" = [\"a.ru\"]\nd = { k = [1, \"}\"] }\n", drop: only(0), out: "note = \"[ # \\\" ]\"\n\"sites\" = []\nd = { k = [1, \"}\"] }\n"},
	} {
		l, err := Read([]byte(c.in), "sites")
		if err != nil {
			t.Errorf("%s: %v", name, err)
			continue
		}
		out, err := l.Write(c.drop, c.swap, c.add)
		if err != nil || string(out) != c.out {
			t.Errorf("%s: %v\n%s\nвместо\n%s", name, err, out, c.out)
		}
	}
}

// Что нельзя поправить точно, не правится вовсе.
func TestRefuse(t *testing.T) {
	for name, in := range map[string]string{
		"битый файл":     "sites = [",
		"не список":      `sites = "a.ru"`,
		"не строка":      `sites = ["a.ru", 1]`,
		"другие буквы":   `Sites = ["a.ru"]`,
		"таблица":        "[sites]\na = 1\n",
		"массив таблиц":  "[[sites]]\na = 1\n",
		"составной ключ": "sites.x = 1\n",
	} {
		if _, err := Read([]byte(in), "sites"); err == nil {
			t.Errorf("%s: принято", name)
		}
	}
	// Чужой комментарий между строками одной строки файла ушел бы вместе с соседом.
	l, err := Read([]byte("sites = [\"a.ru\" # важное\n , \"b.ru\"]"), "sites")
	if err != nil {
		t.Fatal(err)
	}
	if out, err := l.Write(map[int]bool{1: true}, nil, nil); err == nil {
		t.Errorf("потерян чужой комментарий: %s", out)
	}
}
