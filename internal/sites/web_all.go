package sites

import (
	"cmp"
	"context"
	"slices"
	"strings"
	"time"

	"github.com/TimurTurdyev/tim/internal/app"
	"github.com/TimurTurdyev/tim/internal/domaudit"
	"github.com/TimurTurdyev/tim/internal/inspect"
	"github.com/TimurTurdyev/tim/internal/level"
	"github.com/TimurTurdyev/tim/internal/oneoff"
	"github.com/TimurTurdyev/tim/internal/par"
	"github.com/TimurTurdyev/tim/internal/runner"
	"github.com/TimurTurdyev/tim/internal/ui"
	"github.com/TimurTurdyev/tim/internal/view"
	"github.com/TimurTurdyev/tim/report"
	"github.com/TimurTurdyev/tim/sitecheck"
)

const allAsks = webAsks + "; домен целиком, как tim domain; безопасность, как tim audit"

// webEvery: ответ tim web <имя> all. Silent - какая из проверок не вышла и почему.
type webEvery struct {
	Host    string         `json:"host"`
	Show    string         `json:"show"`
	Domain  string         `json:"domain"`
	Started time.Time      `json:"started"`
	Ended   time.Time      `json:"ended"`
	Verdict oneoff.Verdict `json:"verdict"`
	Overview
	Silent []string `json:"silent,omitempty"`
}

// webEverything: разовая проверка, домен и безопасность разом. Свой сайт спрашивают полностью, чужой - осторожно.
func webEverything(ctx context.Context, env *app.Env, host string, trimmed bool, ask oneoff.Ask, asJSON bool) error {
	url, name := "https://"+host+"/", inspect.Registrable(host)
	own := ownSite(env.Cfg, name)
	if runner.DryRun {
		if asJSON {
			return view.JSON(report.Report{Schema: "tim.web.plan/1", Data: webPlan{true, host, url, trimmed, allAsks, "", ask.Asked()}})
		}
		runner.Note("проверить " + url + ": " + allAsks)
		return nil
	}
	if !asJSON {
		ui.Aside(ui.Dim, "проверяю "+url+", домен "+name+" целиком и безопасность, около минуты")
	}
	out := webEvery{Host: host, Show: oneoff.Show(host), Domain: name, Started: time.Now()}
	var look oneoff.Look
	var whole bool
	var rep *domaudit.Report
	var about domainAbout
	var guard report.Report
	var fail error
	par.All(func() { look, whole = oneoff.Run(ctx, host, ask, func(oneoff.Look) {}) },
		func() { rep = collectDomain(name, cardOptions(env, name)) },
		func() { about = aboutDomain(name, false) },
		func() { guard, fail = sitecheck.Check("https://"+host, sitecheck.Options{Intrusive: own}) })
	if !whole {
		return ui.Errorf("проверка прервана, итога нет")
	}
	found := remembered(rep, about)
	if fail != nil {
		out.Silent = append(out.Silent, "безопасность: "+ui.Plain(ui.ShortErr(fail)))
	}
	out.Ended, out.Verdict = time.Now(), look.Verdict
	out.Overview = together(&look, OverviewOf(&found), OverviewOf(&guard))
	return view.Show(everyReport(out, rep), asJSON)
}

// together складывает обзор из трех проверок. Разбор домена о почте и DNS знает больше разовой проверки.
func together(l *oneoff.Look, deep, guard *Overview) Overview {
	out := Overview{}
	if deep != nil {
		out = *deep
		out.Scheme = nil // это данные для рисунка, в tim domain --json они целиком
	}
	for _, t := range LookTiles(l) {
		switch i := slices.IndexFunc(out.Tiles, func(d Tile) bool { return d.ID == t.ID }); {
		case i < 0:
			out.Tiles = append(out.Tiles, t)
		case out.Tiles[i].Level == level.Skip:
			out.Tiles[i] = t
		}
	}
	var rest []report.Finding
	for _, n := range l.Notes {
		rest = append(rest, report.Finding{Area: n.Area, Level: n.Level, Text: n.Text, Fix: n.Fix})
	}
	if guard != nil {
		out.Tiles = append(out.Tiles, guard.Tiles...)
		rest = append(rest, guard.Fixes...)
	}
	out.Tiles = Tiles(out.Tiles)
	owns := slices.DeleteFunc(slices.Clone(out.Owns), func(area string) bool {
		return area == oneoff.AreaMail && inspect.Registrable(l.Host) != l.Host
	})
	out.Fixes = slices.Clone(out.Fixes)
	for _, f := range rest {
		if !slices.Contains(owns, f.Area) && !slices.ContainsFunc(out.Fixes, func(g report.Finding) bool { return g.Text == f.Text }) {
			out.Fixes = append(out.Fixes, f)
		}
	}
	out.Fixes = slices.DeleteFunc(out.Fixes, func(f report.Finding) bool { return f.Level < level.Warn && f.Fix == "" })
	slices.SortStableFunc(out.Fixes, func(a, b report.Finding) int { return cmp.Compare(b.Level, a.Level) })
	return out
}

func everyReport(all webEvery, rep *domaudit.Report) report.Report {
	r := report.Report{Schema: "tim.web.all/1", Title: all.Show, Verdict: report.Verdict{Level: all.Verdict.Level, Text: all.Verdict.Text}, Data: all}
	var short report.Facts
	for _, t := range all.Tiles {
		short = append(short, report.Fact{Key: t.Title, Value: strings.TrimSuffix(t.Value+" \u00b7 "+t.Note, " \u00b7 "), Level: t.Level})
	}
	for _, s := range all.Silent {
		short = append(short, report.Fact{Key: "не вышло", Value: s, Level: level.Warn})
	}
	r.Blocks = append(r.Blocks, short)
	if len(all.Fixes) > 0 {
		r.Blocks = append(r.Blocks, report.Heading("Что исправить"), report.Findings(all.Fixes))
	}
	if f := marksFacts(all.Marks); len(f) > 0 {
		r.Blocks = append(r.Blocks, report.Heading("Защита домена и писем"), f)
	}
	if t := portsTable(rep); len(t.Rows) > 0 {
		r.Blocks = append(r.Blocks, report.Heading("Серверы и порты"), t)
	}
	if f := pastFacts(rep, all.Events, all.Since); len(f) > 0 {
		r.Blocks = append(r.Blocks, report.Heading("История"), f)
	}
	r.Blocks = append(r.Blocks, report.Next{{Text: "имена, сети и карта домена", Command: "tim domain " + all.Domain},
		{Text: "записи, заголовки и скорость по отдельности", Command: "tim web " + all.Show + " dns|http|ssl|mail|seo|speed"}})
	return r
}
