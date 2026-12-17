package request

import (
	"context"

	"github.com/spf13/cobra"

	"github.com/TimurTurdyev/tim/internal/app"
)

func collectionCommand() *cobra.Command {
	list := guard(func(_ context.Context, args []string) error {
		if len(args) > 0 {
			return reject("такого действия нет: list, add, rename или rm")
		}
		return showCollections()
	})
	c := app.WithJSON(&cobra.Command{
		Use:     "collection",
		Short:   "Коллекции запросов: список, создать, переименовать, удалить",
		Example: "tim request collection\ntim request collection add shop\ntim request collection rename shop store",
		RunE:    list,
	})
	c.AddCommand(
		app.WithJSON(&cobra.Command{Use: "list", Short: "Все коллекции", RunE: list}),
		&cobra.Command{Use: "add <имя>", Short: "Создать коллекцию", RunE: guard(addCollection)},
		&cobra.Command{Use: "rename <имя> <новое>", Short: "Переименовать", RunE: guard(renameCollection)},
		&cobra.Command{Use: "rm <имя>", Short: "Удалить вместе с запросами в ней", RunE: guard(removeCollection)},
	)
	return c
}

func envCommand() *cobra.Command {
	list := guard(func(_ context.Context, args []string) error {
		if len(args) > 0 {
			return reject("такого действия нет: list, show, add, set, secret, unset, rename или rm")
		}
		return showEnvs()
	})
	names := func(_ *cobra.Command, args []string, _ string) ([]string, cobra.ShellCompDirective) {
		if len(args) > 0 {
			return nil, cobra.ShellCompDirectiveNoFileComp
		}
		return envNames(), cobra.ShellCompDirectiveNoFileComp
	}
	c := app.WithJSON(&cobra.Command{
		Use:   "env",
		Short: "Окружения: переменные {{имя}} для dev, test и других",
		Long: `Обычные переменные хранятся вместе со значением. У секретной хранится только имя, значение tim спросит перед
отправкой или возьмет из --secret.`,
		Example: `tim request env add dev
tim request env set dev base=http://localhost:8080 id=17
tim request env secret dev token                 # только имя, без значения
tim request env show dev`,
		RunE: list,
	})
	c.AddCommand(
		app.WithJSON(&cobra.Command{Use: "list", Short: "Все окружения", RunE: list}),
		app.WithJSON(&cobra.Command{Use: "show <окружение>", Short: "Переменные окружения", ValidArgsFunction: names, RunE: guard(showEnv)}),
		&cobra.Command{Use: "add <имя>", Short: "Создать окружение", RunE: guard(addEnv)},
		&cobra.Command{Use: "set <окружение> <имя=значение>...", Short: "Задать обычные переменные", ValidArgsFunction: names, RunE: guard(setVars)},
		&cobra.Command{Use: "secret <окружение> <имя>...", Short: "Сделать переменные секретными: прежнее значение стирается", ValidArgsFunction: names, RunE: guard(secretVars)},
		&cobra.Command{Use: "unset <окружение> <имя>...", Short: "Убрать переменные", ValidArgsFunction: names, RunE: guard(unsetVars)},
		&cobra.Command{Use: "rename <окружение> <новое>", Short: "Переименовать", ValidArgsFunction: names, RunE: guard(renameEnv)},
		&cobra.Command{Use: "rm <окружение>", Short: "Удалить окружение", ValidArgsFunction: names, RunE: guard(removeEnv)},
	)
	return c
}
