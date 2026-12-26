package sites

import (
	"context"
	"os"
	"os/signal"

	"github.com/spf13/cobra"

	"github.com/TimurTurdyev/tim/internal/app"
	"github.com/TimurTurdyev/tim/internal/runner"
	"github.com/TimurTurdyev/tim/internal/sshx"
	"github.com/TimurTurdyev/tim/internal/ui"
	"github.com/TimurTurdyev/tim/internal/view"
	"github.com/TimurTurdyev/tim/report"
)

func whyCommand() *cobra.Command {
	var server string
	c := &cobra.Command{
		Use:   "why <сайт> [--server алиас]",
		Short: "Почему сайт не открывается: у кого, с какого времени и что сломалось на сервере",
		Long: `Открывает https://сайт/ отсюда. Если не вышло, спрашивает публичный DNS (Cloudflare или Google), смотрит мимо VPN и
один раз заходит по ssh на сервер сайта: только чтение, без вопросов. На сервере читает журналы nginx, systemd, ядра,
apt и docker, место и что слушает порты. Причину называет, только если нашел в журнале ошибку от своего же запроса.
Сервер находит по адресу сайта среди ~/.ssh/config; за CDN его надо назвать один раз через --server, дальше tim
помнит. Ничего не чинит: команды только предлагает.
Код выхода 1, если сайт не открывается.`,
		Example: `  tim why example.com
  tim why example.com --server prod   # если сайт за CDN`,
		Args:              cobra.ExactArgs(1),
		ValidArgsFunction: siteNames,
		RunE:              func(cmd *cobra.Command, args []string) error { return printWhy(args[0], server) },
	}
	c.Flags().StringVar(&server, "server", "", "алиас сервера из ~/.ssh/config, где живет сайт")
	_ = c.RegisterFlagCompletionFunc("server", func(*cobra.Command, []string, string) ([]string, cobra.ShellCompDirective) {
		return sshx.Aliases(), cobra.ShellCompDirectiveNoFileComp
	})
	return app.WithJSON(c)
}

func printWhy(arg, server string) error {
	host, err := CleanSite(arg)
	if err != nil {
		return ui.Errorf("%v", err)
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
		runner.Note("открыть https://" + host + "/, а если не вышло - один раз зайти по ssh на " + where + " и прочитать журналы")
		return nil
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	a, err := Why(ctx, host, server, func(s string) { ui.Aside(ui.Dim, s) })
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
