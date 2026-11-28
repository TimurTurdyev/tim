package tui

import (
	"strings"
	"testing"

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
