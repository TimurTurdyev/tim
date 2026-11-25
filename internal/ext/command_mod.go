package ext

import (
	"github.com/spf13/cobra"

	"github.com/TimurTurdyev/tim/internal/app"
	"github.com/TimurTurdyev/tim/internal/view"
)

func modCommand() *cobra.Command {
	c := app.WithJSON(&cobra.Command{
		Use:   "mod",
		Short: "Моды: свои отчёты в окне tim и в терминале",
		Long: `Мод - исполняемый tim-<имя> на любом языке в ` + "`~/.config/tim/commands`" + `. В первых строках файла настройки:
  # tim: title="Бэкапы" every=10m icon=database
title - название, every - как часто обновлять (30s, 10m, 6h), icon - значок: box, database, disk, globe,
star, terminal, server.
В stdout мод печатает отчёт в JSON и больше ничего; формат блоков - tim render --help. Цветов, размеров и
отступов в отчёте нет: рисуют его окно и tim <имя>. Шаги next в окне становятся кнопками, перед запуском
окно показывает команду и спрашивает. На ответ у мода 20 секунд.`,
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error { return view.Show(modsReport(), view.AsJSON) },
	})
	c.AddCommand(
		&cobra.Command{Use: "new <имя>", Short: "Создать рабочий пример мода", Args: cobra.ExactArgs(1),
			RunE: func(cmd *cobra.Command, args []string) error { return newMod(args[0]) }},
		&cobra.Command{Use: "check <имя>", Short: "Запустить мод и сказать, что не так", Args: cobra.ExactArgs(1),
			RunE: func(cmd *cobra.Command, args []string) error { return checkMod(args[0]) }},
	)
	return c
}
