package main

import (
	"testing"
	"time"

	"github.com/TimurTurdyev/tim/report"
)

func TestSummaryOf(t *testing.T) {
	at := time.UnixMilli(1_800_000_000_000)
	ready := func(change func(*view)) *view {
		v := &view{PortsAt: 1, SitesKnown: true, ServersKnown: true, Machine: mac{At: 1, DiskFree: 1},
			Sites:   []site{{Name: "a.example", Group: siteOK, At: at.Add(-time.Hour).UnixMilli()}},
			Servers: []server{{Name: "alpha", Group: 2, At: at.Add(-time.Hour).UnixMilli()}}}
		change(v)
		return v
	}
	trouble1 := func(group int, level report.Level) []trouble { return []trouble{{Group: group, Level: level}} }
	for name, c := range map[string]struct {
		view              *view
		mood, label, note string
	}{
		"ничего не собрано":   {&view{}, "asleep", "...", "что не так, пока неизвестно"},
		"беда до конца сбора": {&view{Troubles: trouble1(troubleNow, report.Bad)}, "asleep", "1", "остальное еще собираю"},
		"мод еще не ответил":  {ready(func(v *view) { v.Mods = []*mod{{}} }), "asleep", "...", "что не так, пока неизвестно"},
		"беда":                {ready(func(v *view) { v.Troubles = trouble1(troubleNow, report.Bad) }), "upset", "1", "остальное в порядке"},
		"срочное без беды":    {ready(func(v *view) { v.Troubles = trouble1(troubleNow, report.Warn) }), "worried", "1", "остальное в порядке"},
		"порты не пришли":     {ready(func(v *view) { v.PortsError = "x" }), "worried", "!", "порты не прочитаны"},
		"сайт не проверяли":   {ready(func(v *view) { v.Sites[0].At = 0 }), "blank", "?", "не проверено 1"},
		"сервер молчит": {ready(func(v *view) {
			v.Servers[0] = server{Group: serverSilent}
			v.Troubles = trouble1(troubleNote, report.Warn)
		}), "calm", "", "есть замечания"},
		"почта прочитана не вся": {ready(func(v *view) { v.Sites[0].Checks = []check{{Level: report.OK, Part: true}} }), "blank", "?", "почта прочитана не вся 1"},
		"скрытая беда":           {ready(func(v *view) { v.Troubles = trouble1(troubleMuted, report.Bad) }), "calm", "", "скрыто 1"},
		"проверка давно":         {ready(func(v *view) { v.Sites[0].At = at.Add(-50 * time.Hour).UnixMilli() }), "calm", "", "самая давняя проверка 2 дн назад"},
		"все проверено и тихо":   {ready(func(*view) {}), "happy", "", "замечаний нет"},
	} {
		if s := summaryOf(c.view, at); s.Mood != c.mood || s.label != c.label || s.Note != c.note {
			t.Errorf("%s: %q %q %q", name, s.Mood, s.label, s.Note)
		}
	}
}
