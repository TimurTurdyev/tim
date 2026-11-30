package home

import (
	"cmp"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"golang.org/x/text/unicode/norm"

	"github.com/TimurTurdyev/tim/internal/stack"
)

const (
	projectDepth = 4    // work/<компания>/<сервис>/app
	projectDirs  = 5000 // предел на случай, если корень разработки указывает на весь диск
)

// innerDir: код проекта лежит в этой папке внутри его обертки.
const innerDir = "app"

// project: локальная папка с кодом. Name - имя обертки, Dir - где сам код, rel - путь от корня разработки.
type project struct{ Name, Dir, rel string }

// findProjects: папки с кодом под root по именам и файлам в корне; содержимое файлов не читается. Ссылки,
// скрытые папки и зависимости пропускаются, внутрь проекта обход не идет. Архивное - в конце.
func findProjects(root string) []project {
	var out []project
	left := projectDirs
	add := func(dir string) {
		rel, _ := filepath.Rel(root, dir)
		named := rel
		for filepath.Base(named) == innerDir && filepath.Dir(named) != "." {
			named = filepath.Dir(named)
		}
		out = append(out, project{Name: norm.NFC.String(filepath.Base(named)), Dir: dir, rel: norm.NFC.String(rel)})
	}
	var walk func(dir string, depth int)
	walk = func(dir string, depth int) {
		entries, err := os.ReadDir(dir)
		if err != nil {
			return
		}
		for _, e := range entries {
			if left <= 0 {
				return
			}
			if !e.IsDir() || skipDir(e.Name()) {
				continue
			}
			left--
			sub := filepath.Join(dir, e.Name())
			inner := filepath.Join(sub, innerDir)
			switch {
			case hasCode(sub):
				add(sub)
			case realDir(inner) && hasCode(inner):
				add(inner)
			case depth < projectDepth:
				walk(sub, depth+1)
			}
		}
	}
	walk(root, 1)
	slices.SortStableFunc(out, func(a, b project) int {
		return cmp.Or(cmp.Compare(archived(a.rel), archived(b.rel)), cmp.Compare(a.rel, b.rel))
	})
	return out
}

func skipDir(name string) bool {
	return strings.HasPrefix(name, ".") || name == "node_modules" || name == "vendor"
}

func hasCode(dir string) bool {
	if st, err := os.Lstat(filepath.Join(dir, ".git")); err == nil && st.Mode()&fs.ModeSymlink == 0 {
		return true
	}
	return stack.Own(dir) != "other"
}

func realDir(p string) bool {
	st, err := os.Lstat(p)
	return err == nil && st.Mode().Type() == fs.ModeDir
}

func archived(rel string) int {
	if strings.HasPrefix(rel, "archive"+string(filepath.Separator)) {
		return 1
	}
	return 0
}
