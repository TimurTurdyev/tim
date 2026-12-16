package sites

import (
	"context"
	"os"
	"os/signal"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"github.com/TimurTurdyev/tim/internal/app"
	"github.com/TimurTurdyev/tim/internal/config"
	"github.com/TimurTurdyev/tim/internal/history"
	"github.com/TimurTurdyev/tim/internal/level"
	"github.com/TimurTurdyev/tim/internal/reach"
	"github.com/TimurTurdyev/tim/internal/runner"
	"github.com/TimurTurdyev/tim/internal/ui"
	"github.com/TimurTurdyev/tim/internal/view"
	"github.com/TimurTurdyev/tim/report"
)

var (
	kindNames = map[string]string{history.Check: "проверка", history.Steps: "по шагам", history.Watch: "наблюдение"}
	fromNames = map[string]string{history.App: "окно", history.CLI: "терминал", history.Daily: "расписание"}
)

func stepsCommand() *cobra.Command {
	return app.WithJSON(&cobra.Command{
		Use:   "steps <сайт>",
		Short: "Где обрывается открытие сайта с этой машины: DNS, маршрут, соединение, TLS, HTTP",
		Long: `Один запрос https://сайт/ и что ответил каждый шаг. Маршрут - по какому интерфейсу соединение ушло на деле, рядом -
настроен ли для адреса обход VPN; сами маршруты и VPN не меняются. По переадресации не ходит. Соединение через VPN
само по себе не доказывает, что ответил сайт: это видно только по TLS и HTTP. Если сайт открылся по адресу внутренней
сети, tim так и скажет: о доступе из интернета такая проверка не говорит. Если для адреса задан прокси, запрос не
отправляется: шаги за прокси отсюда не видны. Сайты из списка sites попадают в историю.`,
		Args:              cobra.ExactArgs(1),
		ValidArgsFunction: siteNames,
		RunE:              func(cmd *cobra.Command, args []string) error { return printSteps(args[0], view.AsJSON) },
	})
}

func historyCommand() *cobra.Command {
	return app.WithJSON(&cobra.Command{
		Use:               "history <сайт>",
		Short:             "Прошлые проверки сайта из списка и что между ними изменилось",
		Args:              cobra.ExactArgs(1),
		ValidArgsFunction: siteNames,
		RunE:              func(cmd *cobra.Command, args []string) error { return printHistory(args[0], view.AsJSON) },
	})
}

func dailyCommand() *cobra.Command {
	c := app.WithJSON(&cobra.Command{
		Use:   "daily [on [--at 09:30] | off]",
		Short: "Ежедневная проверка сайтов из списка с уведомлением на этой машине",
		Long: `Каждый день в местное время проверяет сайты из списка sites: ответ, сертификат, почту и срок домена. Если что-то стало
хуже, показывает уведомление. Серверов не касается, в чаты ничего не шлет. Без аргументов - стоит ли она сейчас.
Обход tim check install шире и ставится отдельно; вместе они не нужны.`,
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			d := DailyState()
			if view.AsJSON {
				return view.JSON(report.Report{Schema: "tim.site.daily/1", Data: d})
			}
			printDaily(d)
			return nil
		},
	})
	at := "09:30"
	on := &cobra.Command{
		Use:   "on [--at 09:30]",
		Short: "Включить или сменить время",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			program, err := SelfProgram()
			if err != nil {
				return err
			}
			d := DailyState()
			if d.Other != "" && !runner.Confirm("Задание сейчас живет не по этому конфигу: "+d.Other+". Перевести его на "+d.Config+"?") {
				return ui.Errorf("ничего не поменялось: задание стоит для другого конфига, перевести - с -y")
			}
			if !cmd.Flags().Changed("at") && d.At != "" {
				at = d.At
			}
			if err := DailyOn(program, at, d.Code); err != nil {
				return ui.Errorf("%v", err)
			}
			if runner.DryRun {
				return nil
			}
			printDaily(DailyState())
			return nil
		},
	}
	on.Flags().StringVar(&at, "at", at, "местное время; без него у стоящего задания время прежнее")
	c.AddCommand(on, &cobra.Command{
		Use:   "off",
		Short: "Выключить",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			d := DailyState()
			if d.Other != "" && !runner.Confirm("Задание живет не по этому конфигу: "+d.Other+". Все равно убрать?") {
				return ui.Errorf("ничего не поменялось: задание стоит для другого конфига, убрать - с -y")
			}
			if err := DailyOff(d.Code); err != nil {
				return ui.Errorf("%v", err)
			}
			if runner.DryRun {
				return nil
			}
			printDaily(DailyState())
			return nil
		},
	}, &cobra.Command{
		Use:    "run",
		Short:  "Проверить сейчас, как по расписанию",
		Args:   cobra.MaximumNArgs(1), // отпечаток задания, сама проверка его не читает
		Hidden: true,
		// Нечитаемый конфиг здесь повод для уведомления, а не для тихого выхода еще до команды.
		PersistentPreRunE: func(cmd *cobra.Command, args []string) error { return nil },
		RunE:              func(cmd *cobra.Command, args []string) error { return dailyRun() },
	})
	return c
}

func printSteps(arg string, asJSON bool) error {
	host, err := CleanSite(arg)
	if err != nil {
		return ui.Errorf("%v", err)
	}
	if runner.DryRun && asJSON {
		return ui.Errorf("с --dry-run проверки нет, и показать в JSON нечего")
	}
	if runner.DryRun {
		runner.Note("проверить https://" + host + "/ по шагам: DNS, маршрут, соединение, TLS, HTTP; итог сайта из списка записать в историю")
		return nil
	}
	since := time.Now()
	cfg, err := config.Load()
	if err != nil {
		return err
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	r, lost := Steps(ctx, cfg, since, host, history.CLI, func(s reach.Step) {
		if !asJSON && s.State != reach.Asking {
			printStep(s)
		}
	})
	if lost != nil {
		ui.Aside(ui.Warn, "история не записана: "+lost.Error())
	}
	if asJSON {
		if err := view.JSON(report.Report{Schema: "tim.site.steps/1", Data: r}); err != nil {
			return err
		}
	} else {
		ui.Println("")
		ui.Println(paint(r.Level, r.Text))
		for _, c := range r.Caveats() {
			ui.Println(c)
		}
		if r.Fix != "" {
			ui.Println(ui.Dim(r.Fix))
		}
	}
	if r.Level == level.Bad {
		return ui.Verdictf("%s: %s", host, r.Text)
	}
	return nil
}

func printStep(s reach.Step) {
	l := s.Level
	if s.State != reach.Done && s.State != reach.Skipped {
		l = level.Bad
	}
	ui.Println(ui.Pad(s.Name, 12) + paint(l, s.Text))
	for _, more := range []string{s.Rule, s.Note} {
		if more != "" {
			ui.Println(ui.Pad("", 12) + ui.Dim(more))
		}
	}
}

func printHistory(arg string, asJSON bool) error {
	cfg, err := config.Load()
	if err != nil {
		return err
	}
	host := arg
	for _, h := range Hosts(cfg) {
		if sameSite(h, arg) {
			host = h
		}
	}
	list, err := history.List(host)
	if err != nil {
		return ui.Errorf("%v", err)
	}
	if asJSON {
		return view.JSON(report.Report{Schema: "tim.site.history/1", Data: struct {
			Host   string          `json:"host"`
			Events []history.Event `json:"events"`
		}{host, append([]history.Event{}, list...)}})
	}
	if len(list) == 0 {
		ui.Println("истории у " + host + " нет: в нее попадают новые проверки сайтов из списка sites")
		return nil
	}
	for _, e := range list {
		var items []string
		for _, it := range e.Items {
			if it.Level != level.Skip {
				items = append(items, strings.TrimPrefix(it.Name+" ", kindNames[e.Kind]+" ")+paint(it.Level, it.Text)+got(it))
			}
		}
		ui.Println(ui.Dim(e.Asked.Local().Format("2006-01-02 15:04")+"  ") + ui.Pad(kindNames[e.Kind], 12) + ui.Dim(ui.Pad(fromNames[e.From], 12)) + strings.Join(items, ", "))
		for _, c := range e.Changes {
			ui.Println(ui.Pad("", 18) + c)
		}
	}
	return nil
}

func got(it history.Item) string {
	if it.Got == nil {
		return ""
	}
	return ui.Dim(" (ответ от " + it.Got.Local().Format("2006-01-02 15:04") + ")")
}
