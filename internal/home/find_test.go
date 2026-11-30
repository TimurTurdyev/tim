package home

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/TimurTurdyev/tim/internal/tui"
)

// Обход находит код в обертках и без них, но не ходит по ссылкам, в зависимости, скрытое и внутрь проекта.
func TestFindProjects(t *testing.T) {
	base := t.TempDir()
	root := filepath.Join(base, "dev")
	for _, f := range []string{
		"dev/clients/falcon/app/composer.json", "dev/projects/falcon/app/go.mod", "dev/projects/falcon/app/node_modules/ghost/package.json",
		"dev/projects/falcon/app/tools/inner/go.mod", "dev/clients/Blue Fox/.git/HEAD", "dev/direct/go.mod", "dev/archive/falcon/go.mod",
		"dev/projects/double/app/app/go.mod", "dev/work/firm/service/app/go.mod", "dev/.hidden/fox/go.mod", "dev/projects/notes/readme.md",
		"outside/phantom/go.mod",
	} {
		p := filepath.Join(base, f)
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, nil, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	for _, link := range []string{"dev/link", "dev/projects/linked/app"} {
		p := filepath.Join(base, link)
		_ = os.MkdirAll(filepath.Dir(p), 0o755)
		if err := os.Symlink(filepath.Join(base, "outside", "phantom"), p); err != nil {
			t.Fatal(err)
		}
	}
	marker := filepath.Join(root, "empty", "go.mod")
	_ = os.MkdirAll(filepath.Dir(marker), 0o755)
	if err := os.Symlink(filepath.Join(base, "outside", "phantom", "go.mod"), marker); err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, p := range findProjects(root) {
		got = append(got, p.Name+" "+p.rel)
	}
	want := []string{"Blue Fox clients/Blue Fox", "falcon clients/falcon/app", "direct direct", "double projects/double/app/app",
		"falcon projects/falcon/app", "service work/firm/service/app", "falcon archive/falcon"}
	if !slices.Equal(got, want) {
		t.Errorf("нашлось\n%s\nнужно\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
}

func TestSearch(t *testing.T) {
	h := &Home{}
	cmds := withRecent([]tui.CommandEntry{{Line: "ports"}, {Line: "serve stop demo"}}, []tui.CommandEntry{
		{Line: "ports", Desc: "Кто слушает TCP-порты"}, {Line: "ports --old --kill", Desc: "забытое: закрыть"},
		{Line: "pass --human", Desc: "Kobira-tesuno-mapive-42, читается вслух"}, {Line: "audit example.com", Desc: "проверка", Template: true}})
	ix := &searchIndex{cmds: cmds, aliases: []string{"api", "api2", "github.com", "web3"}, domains: []string{"api.example.com", "docs.example.com"},
		sections: []tui.Section{{Key: "s", Title: "Серверы", Hint: "состояние"}}, secLines: []string{"Серверы состояние"}}
	for _, c := range cmds {
		ix.cmdNames, ix.lines = append(ix.cmdNames, c.Line), append(ix.lines, searchLine(c.Line, c.Desc))
	}
	projects := []project{{"falcon", "/d/clients/falcon/app", "clients/falcon/app"}, {"falcon", "/d/projects/falcon/app", "projects/falcon/app"},
		{"api", "/d/projects/api/app", "projects/api/app"}, {"Мой Фокс", "/d/fox", "clients/Мой Фокс"}}
	for q, want := range map[string]string{
		"api":              "серверы api|серверы ssh api|проекты api|серверы api2|сайты api.example.com",
		"falcon":           "проекты falcon|проекты falcon",
		"projects falcon":  "проекты falcon",
		"мой  фокс":        "проекты Мой Фокс",
		"мои\u0306 фо":     "проекты Мой Фокс",
		"docs.example.com": "сайты docs.example.com",
		"ports":            "команды ports|команды ports --old --kill",
		"ssh web":          "серверы ssh web3",
		"github":           "серверы ssh github.com",
		"qqzz":             "",
	} {
		var got []string
		for _, hit := range h.search(ix, projects, q) {
			got = append(got, hit.Kind+" "+hit.Title)
			if strings.Contains(hit.Title, "kill") || strings.Contains(hit.Title, "stop") {
				if a := hit.Open(); a.Command != hit.Title {
					t.Errorf("%q: %q выполняется без правки", q, hit.Title)
				}
			}
		}
		if s := strings.Join(got, "|"); s != want {
			t.Errorf("%q: %s, нужно %s", q, s, want)
		}
	}
	if hits := h.search(ix, projects, "ы"); len(hits) == 0 || hits[0].Title != "Серверы" {
		t.Errorf("буква раздела не первая: %+v", hits)
	}
}
