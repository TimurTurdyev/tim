package disk

import (
	"os"
	"slices"
	"strings"
	"time"

	"github.com/TimurTurdyev/tim/internal/diskuse"
	"github.com/TimurTurdyev/tim/internal/paths"
	"github.com/TimurTurdyev/tim/internal/tui"
)

// Overview: последний замер всего диска для окна. Without - свои папки, которые система не дала прочитать.
type Overview struct {
	tui.DiskData
	Took    time.Duration
	Without []string
}

// Measure меряет весь диск заново и сохраняет итог. step получает папку, сколько ее частей готово и всего.
func Measure(step func(done, total int, where string)) {
	diskuse.Map(diskuse.DefaultRoots(), true, func(done, total int, root string) { step(done, total, paths.Show(root)) })
}

// LastOverview: места последнего замера без тех, которых на диске уже нет.
func LastOverview() (Overview, bool) {
	last, ok := diskuse.LastMap()
	if !ok {
		return Overview{}, false
	}
	o := Overview{DiskData: overviewData(&state{roots: diskuse.DefaultRoots(), tree: last.Tree, at: last.At}), Took: last.Took}
	for i := range o.Tabs {
		tab := &o.Tabs[i]
		tab.Rows = slices.DeleteFunc(tab.Rows, func(r tui.DiskRow) bool {
			if r.Path == "" || r.Query != "" {
				return false
			}
			_, err := os.Lstat(r.Path)
			if !os.IsNotExist(err) {
				return false
			}
			tab.Total -= r.Size
			return true
		})
	}
	for _, p := range last.Denied {
		if strings.HasPrefix(p, paths.Home()) {
			o.Without = append(o.Without, paths.Show(p))
		}
	}
	return o, true
}
