package main

import (
	"errors"
	"slices"
	"testing"
)

// Клавиши: новая берется раньше, чем отпускается прежняя, и любой отказ оставляет прежнюю рабочей.
func TestQuickKeyChange(t *testing.T) {
	held, busy := map[string]bool{}, map[string]bool{}
	var stored quickSetting
	var full bool
	k := &quickKey{set: quickSetting{Key: "I"},
		busy: func(l string) error {
			if busy[l] {
				return errors.New("занято")
			}
			return nil
		},
		bind: func(l string) error { held[l] = true; return nil },
		free: func(l string) error { delete(held, l); return nil },
		save: func(s quickSetting) error {
			if full {
				return errors.New("нет места")
			}
			stored = s
			return nil
		}}
	k.begin()
	if len(held) != 0 {
		t.Fatal("клавиша занята без спроса")
	}
	busy["J"] = true
	steps := []struct {
		to   quickSetting
		full bool
		fine bool
		held []string
		set  quickSetting
	}{
		{quickSetting{true, "J"}, false, false, nil, quickSetting{false, "I"}},
		{quickSetting{true, "I"}, false, true, []string{"I"}, quickSetting{true, "I"}},
		{quickSetting{true, "J"}, false, false, []string{"I"}, quickSetting{true, "I"}},
		{quickSetting{true, "K"}, true, false, []string{"I"}, quickSetting{true, "I"}},
		{quickSetting{false, "I"}, true, false, []string{"I"}, quickSetting{true, "I"}},
		{quickSetting{true, "T"}, false, false, []string{"I"}, quickSetting{true, "I"}},
		{quickSetting{true, "K"}, false, true, []string{"K"}, quickSetting{true, "K"}},
		{quickSetting{false, "K"}, false, true, nil, quickSetting{false, "K"}},
	}
	for i, s := range steps {
		full = s.full
		err := k.change(s.to)
		var now []string
		for l := range held {
			now = append(now, l)
		}
		if (err == nil) != s.fine || !slices.Equal(now, s.held) || k.look().quickSetting != s.set {
			t.Fatalf("шаг %d: ошибка %v, занято %v, настройка %+v", i, err, now, k.look())
		}
	}
	if stored != (quickSetting{false, "K"}) {
		t.Fatal(stored)
	}
	// При запуске занятая клавиша настройку не сбрасывает.
	k = &quickKey{set: quickSetting{true, "J"}, busy: k.busy, bind: k.bind, free: k.free, save: k.save}
	k.begin()
	if v := k.look(); !v.On || v.Trouble == "" || len(held) != 0 {
		t.Fatalf("%+v", v)
	}
}
