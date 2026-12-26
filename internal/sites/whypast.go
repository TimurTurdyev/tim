package sites

import (
	"context"
	"time"

	"github.com/TimurTurdyev/tim/internal/servers"
	"github.com/TimurTurdyev/tim/internal/why"
	"github.com/TimurTurdyev/tim/report"
)

// WhyPast отвечает, когда и почему сайт падал за сутки, даже если сейчас он открывается.
func WhyPast(ctx context.Context, host, server string, tell func(string)) (why.Day, error) {
	v, page := follow(ctx, host, "/", tell)
	r := v.First
	tell("снаружи: " + r.Text)
	if ctx.Err() != nil {
		return why.Day{}, ctx.Err()
	}
	now := why.Glance(v, time.Now())
	home := homeOf(ctx, v, server)
	d := why.Day{Site: host, Asked: now.Asked, Now: r.Text, Open: now.Level == report.OK, Level: report.Skip, Falls: []why.Fall{}}
	if home.Alias == "" {
		d.Text = "Были ли сбои, не знаю: " + noHome(home)
		todo, more := whereElse(host, " --past", home.Choice)
		if d.Todo = todo; more != "" {
			d.Facts = append(d.Facts, more)
		}
		return d, nil
	}
	tell("сервер " + home.Alias + ": читаю журналы за сутки")
	ask := question(v, page)
	ask.Past = true
	w, reason, err := askHome(ctx, home, ask)
	if ctx.Err() != nil {
		return why.Day{}, ctx.Err()
	}
	if err != nil {
		d.Server, d.Text = home.Alias, "Были ли сбои, не знаю: "+reason
		return d, nil
	}
	d = why.Past(now, r, w, visit(ctx, home, r, w, now.Asked))
	switch {
	case d.Key == "no-site":
		servers.ForgetHome(r.Host, home.Alias)
		d.Todo, _ = whereElse(host, " --past", servers.OtherThan(home.Alias))
	case d.Reached:
		servers.KeepHome(r.Host, home.Alias)
	}
	return d, nil
}
