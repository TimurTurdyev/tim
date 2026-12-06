package servers

import (
	"github.com/spf13/cobra"

	"github.com/TimurTurdyev/tim/internal/app"
	"github.com/TimurTurdyev/tim/internal/sshx"
	"github.com/TimurTurdyev/tim/internal/view"
)

func loginsCommand(env *app.Env) *cobra.Command {
	names := func(cmd *cobra.Command, args []string, toComplete string) ([]string, cobra.ShellCompDirective) {
		return sshx.Aliases(), cobra.ShellCompDirectiveNoFileComp
	}
	c := app.WithJSON(&cobra.Command{
		Use:   "logins",
		Short: "Входы SSH: какие tim опрашивает, отключить, поправить, убрать",
		Long: `Записи Host из ~/.ssh/config по серверам: у одной машины бывает несколько входов, tim опрашивает один,
под root - если он есть. off отключает вход в tim: опрос, счетчики и замеры по расписанию берут другой вход
на ту же машину, а без него машина из них уходит. Сам ssh, tim ssh и туннели работают как раньше.
edit и rm меняют ~/.ssh/config: только простую запись с одним именем, сначала показывают разницу, перед
записью делают копию. Записи с Match, Include, масками и чужими параметрами правят руками: open.
Файл только разбирается, ssh для этого не запускается и никуда не подключается.`,
		Example: `  tim servers logins
  tim servers logins off shop-root
  tim servers logins edit shop --host 203.0.113.11 --port 2222
  tim servers logins rm shop-root
  tim servers -- record              сервер с именем подкоманды`,
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error { return runLogins(env, view.AsJSON) },
	})
	var host, user, port, code string
	edit := &cobra.Command{
		Use: "edit <алиас> [--host адрес] [--user имя] [--port N]", Short: "Поправить адрес, пользователя или порт записи",
		Args: cobra.ExactArgs(1), ValidArgsFunction: names,
		RunE: func(cmd *cobra.Command, args []string) error { return editLogin(args[0], host, user, port, code) },
	}
	edit.Flags().StringVar(&host, "host", "", "новый HostName")
	edit.Flags().StringVar(&user, "user", "", "новый User")
	edit.Flags().StringVar(&port, "port", "", "новый Port")
	rm := &cobra.Command{
		Use: "rm <алиас>", Short: "Убрать запись из ~/.ssh/config",
		Args: cobra.ExactArgs(1), ValidArgsFunction: names,
		RunE: func(cmd *cobra.Command, args []string) error { return removeLogin(args[0], code) },
	}
	for _, one := range []*cobra.Command{edit, rm} {
		one.Flags().StringVar(&code, "confirm", "", "код из показанной разницы: без терминала вместо вопроса")
	}
	c.AddCommand(&cobra.Command{
		Use: "off <алиас...>", Short: "Не опрашивать вход; ~/.ssh/config не меняется",
		Args: cobra.MinimumNArgs(1), ValidArgsFunction: names,
		RunE: func(cmd *cobra.Command, args []string) error { return switchLogins(args, true) },
	}, &cobra.Command{
		Use: "on <алиас...>", Short: "Вернуть вход в опрос",
		Args: cobra.MinimumNArgs(1), ValidArgsFunction: names,
		RunE: func(cmd *cobra.Command, args []string) error { return switchLogins(args, false) },
	}, edit, rm, &cobra.Command{
		Use: "open <алиас>", Short: "Открыть ~/.ssh/config в редакторе на строке записи",
		Args: cobra.ExactArgs(1), ValidArgsFunction: names,
		RunE: func(cmd *cobra.Command, args []string) error { return openLogin(args[0]) },
	})
	return c
}
