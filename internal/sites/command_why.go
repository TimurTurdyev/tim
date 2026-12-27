package sites

import (
	"cmp"
	"context"
	"errors"
	"net/url"
	"os"
	"os/signal"
	"strings"

	"github.com/spf13/cobra"

	"github.com/TimurTurdyev/tim/internal/app"
	"github.com/TimurTurdyev/tim/internal/reach"
	"github.com/TimurTurdyev/tim/internal/runner"
	"github.com/TimurTurdyev/tim/internal/sshx"
	"github.com/TimurTurdyev/tim/internal/ui"
	"github.com/TimurTurdyev/tim/internal/view"
	"github.com/TimurTurdyev/tim/report"
)

func whyCommand() *cobra.Command {
	var server string
	var past bool
	c := &cobra.Command{
		Use:   "why <сайт[/страница]> [--past] [--server алиас]",
		Short: "Почему сайт не открывается или тормозит: у кого, с какого времени и что сломалось на сервере",
		Long: `Открывает сайт или его страницу отсюда по https. Если не вышло, спрашивает публичный DNS (Cloudflare или Google), смотрит мимо VPN и
один раз заходит по ssh на сервер сайта: только чтение, без вопросов. На сервере читает журналы nginx, Apache или Caddy, systemd,
ядра, apt и docker, место и что слушает порты. Причину называет, только если нашел в журнале ошибку от своего же запроса.
Если страницы нет (404), говорит, кто так ответил: сам сайт, правило в настройке веб-сервера или пропавший файл, с какого
времени и откуда на нее приходят. Если страница открывается дольше полутора секунд, открывает ее еще раз или два и в
это время смотрит, чем занят на сервере процесс, который ее собирает: ждет базу, чужой сервис, очередь или считает сам.
Сервер находит по адресу сайта среди ~/.ssh/config; за CDN его надо назвать один раз через --server, дальше tim
помнит. Ничего не чинит: команды только предлагает.
С --past заходит на сервер, даже если сайт открывается, и рассказывает, когда он падал за последние сутки и почему.
Код выхода 1, если сайт не открывается.`,
		Example: `  tim why example.com
  tim why example.com/catalog         # одна страница: почему ошибка, почему ее нет или почему она медленная
  tim why example.com --past          # что было ночью: сбои за сутки
  tim why example.com --server prod   # если сайт за CDN`,
		Args:              cobra.ExactArgs(1),
		ValidArgsFunction: siteNames,
		RunE:              func(cmd *cobra.Command, args []string) error { return printWhy(args[0], server, past) },
	}
	c.Flags().StringVar(&server, "server", "", "алиас сервера из ~/.ssh/config, где живет сайт")
	c.Flags().BoolVar(&past, "past", false, "сбои за последние сутки, даже если сайт сейчас открывается")
	_ = c.RegisterFlagCompletionFunc("server", func(*cobra.Command, []string, string) ([]string, cobra.ShellCompDirective) {
		return sshx.Aliases(), cobra.ShellCompDirectiveNoFileComp
	})
	return app.WithJSON(c)
}

func printWhy(arg, server string, past bool) error {
	host, page, err := sitePage(arg)
	if err != nil {
		return ui.Errorf("%v", err)
	}
	if past && page != "/" {
		return ui.Errorf("--past считает сбои всего сайта, страницу называть не надо: tim why %s --past", host)
	}
	if server != "" && !sshx.IsAlias(server) {
		return ui.Errorf("в ~/.ssh/config нет записи %s: tim servers logins", server)
	}
	if runner.DryRun {
		if view.AsJSON {
			return ui.Errorf("с --dry-run проверки нет, и показать в JSON нечего")
		}
		where := "сервер, чей адрес у сайта"
		if server != "" {
			where = server
		}
		when := ", а если не вышло - один раз зайти по ssh на "
		if past {
			when = " и один раз зайти по ssh на "
		}
		runner.Note("открыть https://" + host + page + when + where + " и прочитать журналы")
		return nil
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	tell := func(s string) { ui.Aside(ui.Dim, s) }
	if past {
		d, err := WhyPast(ctx, host, server, tell)
		if err != nil {
			return ui.Errorf("остановлено")
		}
		if err := view.Show(d.Page(), view.AsJSON); err != nil || d.Open {
			return err
		}
		return ui.Verdictf("%s: %s", host, ui.Plain(d.Text))
	}
	a, err := Why(ctx, host, page, server, tell)
	if err != nil {
		return ui.Errorf("остановлено")
	}
	if err := view.Show(a.Page(), view.AsJSON); err != nil {
		return err
	}
	if a.Level == report.Bad {
		return ui.Verdictf("%s: %s", host, ui.Plain(a.Text))
	}
	return nil
}

// sitePage разбирает "сайт" и "сайт/страница". page - путь с параметрами, у главной "/".
func sitePage(arg string) (host, page string, err error) {
	full := strings.TrimSpace(arg)
	if !strings.Contains(full, "://") {
		full = "https://" + full
	}
	u, err := url.Parse(full)
	if err != nil || strings.Trim(u.Path, "/") == "" && u.RawQuery == "" {
		host, err = CleanSite(arg)
		return host, "/", err
	}
	page = cmp.Or(u.EscapedPath(), "/")
	if u.RawQuery != "" {
		page += "?" + u.RawQuery
	}
	u.Path, u.RawPath, u.RawQuery, u.Fragment, u.RawFragment = "", "", "", "", ""
	if host, err = CleanSite(u.String()); err == nil && !reach.SimplePage(page) {
		err = errors.New("в адресе страницы есть знаки, которые не найти в журнале сервера. Попробуй без параметров после ?")
	}
	return host, page, err
}
