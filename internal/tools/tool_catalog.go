package tools

import (
	"errors"
	"strings"

	"github.com/TimurTurdyev/tim/internal/kit"
	"github.com/TimurTurdyev/tim/internal/ui"
	"github.com/TimurTurdyev/tim/internal/view"
	"github.com/TimurTurdyev/tim/report"
)

type toolLine struct {
	Name  string `json:"name"`
	Title string `json:"title"`
	Hint  string `json:"hint"`
	Group string `json:"group"`
	Use   string `json:"use"`
}

// showCatalog: каталог по группам, целиком или по слову.
func showCatalog(query string) error {
	list := []toolLine{}
	for _, e := range kit.Catalog {
		if e.Matches(query) {
			list = append(list, toolLine{e.ID, e.Title, e.Hint, kit.Groups[e.Group], "tim tool " + e.ID + toolSpecs[e.ID].use(e)})
		}
	}
	if view.AsJSON {
		return view.JSON(report.Report{Schema: "tim.tools/1", Data: struct {
			Tools []toolLine `json:"tools"`
		}{list}})
	}
	if len(list) == 0 {
		return errors.New("по этому слову ничего нет: весь список - tim tool")
	}
	group := ""
	for _, l := range list {
		if l.Group != group {
			if group != "" {
				ui.Println()
			}
			group = l.Group
			ui.Println(ui.Info(group))
		}
		ui.Println("  " + ui.Label(ui.Pad(l.Name, 10)) + l.Title + ui.Dim(" - "+l.Hint))
	}
	ui.Println()
	ui.Println(ui.Dim("Данные - через stdin или файлом: tim tool json < answer.json. Справка: tim tool json --help"))
	return nil
}

// ToolUse: вызов инструмента и его примеры для внешнего терминала.
func ToolUse(e kit.Entry) (use string, examples []string) {
	s := toolSpecs[e.ID]
	return "tim tool " + e.ID + s.use(e), strings.Split(s.example, "\n")
}
