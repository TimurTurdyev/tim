package tui

import (
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/TimurTurdyev/tim/internal/level"
	"github.com/TimurTurdyev/tim/internal/ui"
)

// Выделение держится за строку, а не за номер: данные приходят, пока человек читает, а окно сжимают.
func TestHomeSelection(t *testing.T) {
	h := NewHome(HomeOpts{}).(*home)
	page := func(names ...string) homeMachineMsg {
		rows := []HomeRow{{Head: true, Name: "ГРУППА"}}
		for _, n := range names {
			rows = append(rows, HomeRow{Key: n, Name: n, Parts: []string{"факт"}})
		}
		return homeMachineMsg{Pages: map[string][]HomeRow{"": rows}}
	}
	many := strings.Split("abcdefghijklmnopqrstuvwxyz", "")
	h.Update(page(many...), nil)
	h.inside = true
	h.list.End()
	h.Update(page(append([]string{"new"}, many...)...), nil)
	if r := h.row(); r == nil || r.Key != "z" {
		t.Fatalf("после обновления выделено %+v", r)
	}
	for _, height := range []int{40, 20, 10, 8} {
		if !strings.Contains(ui.StripANSI(h.View(80, height)), symBar+"   z") {
			t.Errorf("высота %d: выделенной строки не видно", height)
		}
	}
	h.Update(page("a"), nil)
	if r := h.row(); r == nil || r.Key != "a" || !h.inside {
		t.Errorf("строка пропала: выделено %+v", r)
	}
	h.Update(homeMachineMsg{}, nil)
	if h.row() != nil || h.inside {
		t.Error("пустой список, а выделение внутри")
	}
}

// Тесное место не должно прятать главное: причину, число остальных бед и выбранный раздел.
func TestHomeTightView(t *testing.T) {
	h := NewHome(HomeOpts{}).(*home)
	long := strings.Repeat("a", 45) + "." + strings.Repeat("b", 40) + ".example.com"
	h.Update(homeMachineMsg{Pages: map[string][]HomeRow{"": {
		{Key: "1", Name: long, Parts: []string{"сайт: 503"}},
		{Key: "2", Name: "web3", Parts: []string{"sshd: служба не работает совсем", "диск: занят на 97%"}}}}}, nil)
	for _, w := range []int{50, 64, 80, 120, 160} {
		out := ui.StripANSI(h.View(w, 24))
		if w < homeOnePane {
			h.inside = true
			out = ui.StripANSI(h.View(w, 24))
			h.inside = false
		}
		if !strings.Contains(out, "сайт: 503") {
			t.Errorf("ширина %d: причина пропала", w)
		}
		if !strings.Contains(out, "и еще 1") && !strings.Contains(out, "97%") {
			t.Errorf("ширина %d: вторая беда пропала", w)
		}
	}
	h.Update(homeDataMsg{Sections: []Section{{Key: "s", Title: "Серверы"}, {Key: "w", Title: "Сайты"}, {Key: "n", Title: "Сеть"},
		{Key: "m", Title: "Машина"}, {Key: "d", Title: "Диск"}, {Key: "u", Title: "Утилиты"}}}, nil)
	h.moveSection("end")
	for height := 9; height > 4; height-- {
		if !strings.Contains(ui.StripANSI(h.View(80, height)), "Утилиты") {
			t.Errorf("высота %d: выбранного раздела не видно", height)
		}
	}
}

// Обновление не должно подменять выбранную команду: следующий enter ее выполнит.
func TestHomeSearchKeepsChoice(t *testing.T) {
	h := NewHome(HomeOpts{}).(*home)
	data := homeDataMsg{Recent: []Hit{{Kind: KindRecent, Title: "ports"}, {Kind: KindRecent, Title: "serve stop demo"}}}
	h.Update(data, nil)
	h.searching = true
	h.search()
	h.searchKey(tea.KeyPressMsg{Code: tea.KeyDown}, nil)
	h.Update(data, nil)
	if e := h.hitAt(h.found.Cursor); e == nil || e.Title != "serve stop demo" {
		t.Errorf("после обновления выбрано %+v", e)
	}
}

func TestNoteLinesKeepsAge(t *testing.T) {
	note := "сайты проверены от 17 мин до 26 мин назад, 3 без проверки " + symSep + " серверы проверены от 2 ч до 4 ч назад, 2 без проверки"
	got := strings.Join(noteLines(note, 79, 2), " ")
	for _, want := range []string{"26 мин", "3 без проверки", "4 ч", "2 без проверки"} {
		if !strings.Contains(strings.Join(strings.Fields(got), " "), want) {
			t.Errorf("нет %q в %q", want, got)
		}
	}
}

// Счет и ошибки объекта не теряются, даже когда места на две строки, а имена длинные.
func TestNoteKeepsCountAndErrors(t *testing.T) {
	h := NewHome(HomeOpts{}).(*home)
	h.inside = true
	var kids []HomeRow
	for i := range 20 {
		kids = append(kids, HomeRow{Key: itoa(i), Name: strings.Repeat("a", 70) + itoa(i) + ".example.com"})
	}
	mail := HomeDetail{Level: level.Warn, Name: "почта", Short: "почта: неполно", Text: strings.Repeat("нет записи DMARC ", 9)}
	cert := HomeDetail{Level: level.Bad, Name: "сертификат", Short: "сертификат: истек", Text: strings.Repeat("срок вышел ", 20)}
	page := func(rows ...HomeRow) string {
		h.Update(homeMachineMsg{Pages: map[string][]HomeRow{"": rows}}, nil)
		return strings.Join(h.noteView(79, 2), " ")
	}
	if got := page(HomeRow{Key: "g", Name: "замечания к почте", Kids: kids}); !strings.Contains(got, "и еще 1") {
		t.Errorf("счет остальных пропал: %q", got)
	}
	got := page(HomeRow{Key: "m", Name: "замечания к почте", Note: kids[0].Name, Details: []HomeDetail{mail, cert}, Own: 1, At: time.Now()})
	if !strings.Contains(got, "сертификат") || !strings.Contains(got, "проверено") {
		t.Errorf("ошибка или давность пропала: %q", got)
	}
}
