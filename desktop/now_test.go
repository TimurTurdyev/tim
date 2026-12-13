package main

import (
	"slices"
	"testing"
	"time"

	"github.com/TimurTurdyev/tim/internal/health"
	"github.com/TimurTurdyev/tim/internal/reach"
	"github.com/TimurTurdyev/tim/report"
)

func troubleView() *view {
	return &view{SitesKnown: true, ServersKnown: true, PortsAt: 1,
		Machine: mac{At: 1, Troubles: []trouble{{ID: "mac:1", From: fromMac, Level: report.Warn, Title: "диск"}}},
		Sites: []site{
			{Name: "a.test", Group: siteBad, At: 1, Checks: []check{{Name: "почта", Level: report.Bad, Text: "плохо"}, {Name: "домен", Level: report.Warn, Text: "20 дн"}}},
			{Name: "b.test", Group: siteOK, At: 1, Checks: []check{{Name: "почта", Level: report.OK}}},
		},
		Servers: []server{
			{Name: "alpha", Group: serverWarn, At: 1, Findings: []report.Finding{{Area: "обновления", Level: report.Warn}}},
			{Name: "beta", Group: serverSilent},
		},
		Ports: []port{{ID: "7-80", Group: portForgotten, Ports: []int{80}, Project: "shop"}, {ID: "8-81", Group: portProject, Ports: []int{81}}},
		Mods: []*mod{
			{Name: "disk", At: 1, verdict: report.Verdict{Level: report.Bad, Text: "плохо"}, findings: []report.Finding{{Area: "диск", Level: report.Bad, Text: "занят 91%"}}},
			{Name: "calm", At: 1, verdict: report.Verdict{Level: report.OK, Text: "живой"}},
		},
	}
}

func idsOf(list []trouble, group int) []string {
	var out []string
	for _, t := range list {
		if t.Group == group {
			out = append(out, t.ID)
		}
	}
	return out
}

func TestTroublesGrouped(t *testing.T) {
	list := collectTroubles(troubleView(), nil)
	if got, want := idsOf(list, troubleNow), []string{"site:a.test", "mod:disk:диск", "mac:1", "port:7-80"}; !slices.Equal(got, want) {
		t.Errorf("требует внимания: %v, жду %v", got, want)
	}
	if got, want := idsOf(list, troubleNote), []string{"server:alpha", "server:beta:silent"}; !slices.Equal(got, want) {
		t.Errorf("замечания: %v, жду %v", got, want)
	}
}

func TestMutedTrouble(t *testing.T) {
	muteAll := func(v *view, ids ...string) map[string]string {
		muted := map[string]string{}
		for _, x := range collectTroubles(v, nil) {
			if slices.Contains(ids, x.ID) {
				muted[x.ID] = x.sign
			}
		}
		if len(muted) != len(ids) {
			t.Fatalf("скрыто %v, жду %v", muted, ids)
		}
		return muted
	}
	cases := []struct {
		name         string
		id           string
		change       func(v *view)
		hidden, gone bool // остается скрытой; пора забыть, что скрывали
	}{
		{"то же самое", "site:a.test", func(*view) {}, true, false},
		{"сменилось только число", "site:a.test", func(v *view) { v.Sites[0].Checks[1].Text = "19 дн" }, true, false},
		{"процент в моде", "mod:disk:диск", func(v *view) { v.Mods[0].findings[0].Text = "занят 92%" }, true, false},
		{"добавилась беда", "site:a.test", func(v *view) { v.Sites[0].Checks[1].Level = report.Bad }, false, true},
		{"прошла", "site:a.test", func(v *view) { v.Sites[0].Checks = nil }, false, true},
		{"сайты еще не прочитаны", "site:a.test", func(v *view) { v.Sites, v.SitesKnown = nil, false }, false, false},
		{"мод сломался", "mod:disk:диск", func(v *view) { v.Mods[0].Error = "упал" }, false, false},
		{"сервер замолчал", "server:alpha", func(v *view) { v.Servers[0].Group = serverSilent }, false, false},
		{"молчал, после перезапуска неизвестно", "server:beta:silent", func(v *view) { v.Servers[1].Group, v.started = serverUnknown, 5 }, false, false},
		{"молчал и ответил", "server:beta:silent", func(v *view) { v.Servers[1].Group, v.Servers[1].At = serverOK, 9 }, false, true},
	}
	for _, c := range cases {
		v := troubleView()
		muted := muteAll(v, c.id)
		c.change(v)
		list := collectTroubles(v, muted)
		if got := slices.Contains(idsOf(list, troubleMuted), c.id); got != c.hidden {
			t.Errorf("%s: скрыта %v, жду %v", c.name, got, c.hidden)
		}
		if got := slices.Contains(healed(v, muted, list), c.id); got != c.gone {
			t.Errorf("%s: забыта %v, жду %v", c.name, got, c.gone)
		}
	}
}

// Открывается ли сайт, говорит тот, кого спросили позже, а не тот, кто дольше отвечал.
func TestJudgeByAsked(t *testing.T) {
	at := func(s int) time.Time { return time.Date(2026, 1, 2, 3, 4, s, 0, time.UTC) }
	slow := &reach.Result{Started: at(0), Ended: at(9), Stop: reach.TLS, Level: report.Bad, Text: "Таймаут TLS", Brief: "таймаут TLS"}
	row := health.Row{Name: "shop.invalid", Checks: []health.Check{{Name: checkOpen, Level: report.OK, Text: "200", At: at(5)}}}
	for busy, want := range map[bool]string{false: "200", true: "200"} {
		s := siteOf(row, at(5))
		s.Steps = &stepsView{Busy: busy, open: ofSteps(slow)}
		judgeSite(&s)
		if s.Open.Text != want {
			t.Errorf("медленная прежняя подменила новую: %+v", s.Open)
		}
	}
	slow.Started, slow.Ended = at(6), at(12)
	s := siteOf(row, at(5))
	s.Steps = &stepsView{Busy: true, open: ofSteps(slow)}
	if judgeSite(&s); s.Open.Brief != "таймаут TLS" || s.Group != siteBad {
		t.Errorf("новый запуск вернул старый ответ: %+v", s.Open)
	}
}
