package machine

import (
	"time"

	"github.com/spf13/cobra"

	"github.com/TimurTurdyev/tim/internal/app"
	"github.com/TimurTurdyev/tim/internal/ui"
	"github.com/TimurTurdyev/tim/internal/view"
)

// foreignHelp: запрет касается только агентов, человека tim слушается всегда.
const foreignHelp = "для агентов: остановить и то, что подняла другая работающая сессия"

// Commands: команды раздела.
func Commands(env *app.Env) []*cobra.Command {
	return []*cobra.Command{
		hwCommand(env), topCommand(env), psCommand(env), killCommand(),
		portsCommand(env), portCommand(env), netCommand(), statsCommand(), ipCommand(env),
	}
}

func hwCommand(env *app.Env) *cobra.Command {
	var watch, asJSON bool
	c := &cobra.Command{
		Use:   "hw [--watch] [--json]",
		Short: "Железо и его загрузка: процессор, видеокарта, память, swap, диск, экраны, тепло",
		Long: `Паспорт машины и текущая загрузка. У видеокарты видно, насколько она занята и сколько видеопамяти
в работе, и какие твои процессы её держат (сколько каждый грузит - без root не узнать).
--watch обновляет процессор, видеокарту и память раз в секунду; выход - Ctrl-C.`,
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			asJSON = view.AsJSON
			if watch && app.Interactive() && !asJSON {
				return env.Open(HWScreen(env))
			}
			// Без терминала живому экрану негде жить - один снимок.
			return printSnapshot(asJSON)
		},
	}
	c.Flags().BoolVarP(&watch, "watch", "w", false, "обновлять раз в секунду")
	c.AddCommand(app.WithJSON(&cobra.Command{
		Use:   "battery",
		Short: "Износ батареи: циклы, ёмкость от заводской, состояние",
		Args:  cobra.NoArgs,
		RunE:  func(cmd *cobra.Command, args []string) error { return view.Show(batteryReport(), view.AsJSON) },
	}))
	return app.WithJSON(c)
}

func topCommand(env *app.Env) *cobra.Command {
	var o topOptions
	c := &cobra.Command{
		Use:   "top [--by app|project] [--cpu] [-n 10] [--json]",
		Short: "Кто занял память и CPU: по приложениям или по проектам",
		Long: `Складывает процессы по приложению (все помощники браузера - в одну строку) или по проекту -
git-корню рабочей папки процесса. Память - RSS: общие страницы считаются в каждом процессе,
поэтому у многопроцессных приложений сумма выше, чем в Мониторе системы.`,
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			o.json = view.AsJSON
			if app.Interactive() && o.by == "app" && !o.json {
				return env.Open(ProcsScreen(env, ""))
			}
			return printTop(env.Cfg, o)
		},
	}
	c.Flags().StringVar(&o.by, "by", "app", "app или project")
	c.Flags().IntVarP(&o.count, "count", "n", 10, "сколько строк")
	c.Flags().BoolVar(&o.cpu, "cpu", false, "сортировать по CPU, а не по памяти")
	return app.WithJSON(c)
}

func psCommand(env *app.Env) *cobra.Command {
	return app.WithJSON(&cobra.Command{
		Use:   "ps <имя>",
		Short: "Найти процессы по имени (с опечатками) и показать, как их закрыть",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			if app.Interactive() && !view.AsJSON {
				return env.Open(ProcsScreen(env, args[0]))
			}
			r, err := foundReport(args[0])
			if err != nil {
				return err
			}
			return view.Show(r, view.AsJSON)
		},
	})
}

func killCommand() *cobra.Command {
	var o killOptions
	c := &cobra.Command{
		Use:   "kill <имя|pid> [--force]",
		Short: "Закрыть зависшее приложение или процесс: сначала бережно, потом принудительно",
		Long: `Ищет по имени с опечатками ("goglehrome" найдёт Google Chrome) и закрывает все процессы
приложения разом. Приложение сначала закрывается как Cmd+Q - оно успеет спросить про несохранённое.
Не закрылось за несколько секунд - tim спросит, убить ли принудительно. Обычная программа сначала
получает SIGTERM, потом SIGKILL. Системные процессы (launchd, WindowServer и т.п.) не трогаются.`,
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error { return kill(args[0], o) },
	}
	c.Flags().BoolVar(&o.force, "force", false, "сразу принудительно (SIGKILL)")
	c.Flags().BoolVar(&o.foreign, "foreign", false, foreignHelp)
	return c
}

func portsCommand(env *app.Env) *cobra.Command {
	var o portsOptions
	var older string
	var hours float64
	c := &cobra.Command{
		Use:   "ports [--all] [--old [--older 8h] [--kill]]",
		Short: "Кто слушает TCP-порты: процесс, папка, кто запустил, сколько работает",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			o.json = view.AsJSON
			var err error
			if o.older, err = olderFlag(cmd, older, hours); err != nil {
				return err
			}
			return printPorts(env.Cfg, o)
		},
	}
	c.Flags().BoolVarP(&o.all, "all", "a", false, "показать и системные процессы")
	c.Flags().BoolVar(&o.old, "old", false, "забытое: процессы закрытых или молчащих сессий агента, запущенное вручную дольше --older")
	c.Flags().StringVar(&older, "older", "8h", "с какого возраста процесс считается забытым: 8h, 2d")
	c.Flags().Float64Var(&hours, "hours", 0, "")
	_ = c.Flags().MarkHidden("hours")
	c.Flags().BoolVar(&o.kill, "kill", false, "с --old: предложить остановить каждый")
	c.Flags().BoolVar(&o.force, "force", false, "SIGKILL вместо SIGTERM")
	c.Flags().BoolVar(&o.foreign, "foreign", false, foreignHelp)
	return app.WithJSON(c)
}

func portCommand(env *app.Env) *cobra.Command {
	var o portsOptions
	c := &cobra.Command{
		Use:   "port <n> [kill] [--json] | port check <host:port...>",
		Short: "Кто держит порт, остановить его; проверка чужих портов",
		RunE: func(cmd *cobra.Command, args []string) error {
			o.json = view.AsJSON
			if len(args) == 0 {
				return cmd.Help()
			}
			return portOwner(env.Cfg, args, o)
		},
	}
	c.Flags().BoolVar(&o.force, "force", false, "SIGKILL вместо SIGTERM")
	c.Flags().BoolVar(&o.foreign, "foreign", false, foreignHelp)
	c.AddCommand(app.WithJSON(&cobra.Command{
		Use:   "check <host:port...>",
		Short: "Открыт ли TCP-порт и за сколько",
		Args:  cobra.MinimumNArgs(1),
		RunE:  func(cmd *cobra.Command, args []string) error { return checkPorts(args) },
	}))
	return app.WithJSON(c)
}

func netCommand() *cobra.Command {
	// Без подкоманды - сама проверка: команда так и называется.
	c := &cobra.Command{Use: "net", Short: "Сеть: проверка по шагам", Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error { return checkNet() }}
	check := &cobra.Command{
		Use:   "check",
		Short: "Шлюз, интернет, DNS, внешний IP, VPN: что именно не работает",
		Args:  cobra.NoArgs,
		RunE:  func(cmd *cobra.Command, args []string) error { return checkNet() },
	}
	var seconds, count int
	top := &cobra.Command{
		Use:   "top [--seconds 2] [-n 10]",
		Short: "Кто сейчас качает и отдаёт: процессы по трафику за пару секунд",
		Args:  cobra.NoArgs,
		RunE:  func(cmd *cobra.Command, args []string) error { return printNetTop(seconds, count) },
	}
	top.Flags().IntVar(&seconds, "seconds", 2, "сколько секунд мерить")
	top.Flags().IntVarP(&count, "count", "n", 10, "сколько строк")
	wifi := &cobra.Command{
		Use:   "wifi",
		Short: "Wi-Fi: сеть, канал, стандарт, скорость, сигнал и шум",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			r, err := wifiReport()
			if err != nil {
				return err
			}
			return view.Show(r, view.AsJSON)
		},
	}
	c.AddCommand(app.WithJSON(check), top, app.WithJSON(wifi))
	return app.WithJSON(c)
}

func statsCommand() *cobra.Command {
	var o statsOptions
	c := &cobra.Command{
		Use:   "stats [--month] | stats record | install | uninstall",
		Short: "История машины: место, память, нагрузка, батарея и когда кончится диск",
		Long: `Показывает графики за неделю (--month - за месяц) по журналу замеров и прогноз свободного места.
Замеры пишет tim stats record; tim stats install ставит его каждый час (launchd, на Linux - systemd).`,
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error { return runStats(o) },
	}
	c.Flags().BoolVar(&o.month, "month", false, "за месяц, а не за неделю")
	// Прежние флаги остаются скрытыми: их уже знают поставленные задания launchd.
	c.Flags().BoolVar(&o.record, "record", false, "")
	c.Flags().BoolVar(&o.install, "install", false, "")
	c.Flags().BoolVar(&o.uninstall, "uninstall", false, "")
	for _, name := range []string{"record", "install", "uninstall"} {
		_ = c.Flags().MarkHidden(name)
	}
	c.AddCommand(&cobra.Command{
		Use:   "record",
		Short: "Сделать замер и дописать в журнал",
		Args:  cobra.NoArgs,
		RunE:  func(cmd *cobra.Command, args []string) error { return runStats(statsOptions{record: true}) },
	}, &cobra.Command{
		Use:   "install",
		Short: "Замер каждый час по расписанию (launchd, на Linux - systemd)",
		Args:  cobra.NoArgs,
		RunE:  func(cmd *cobra.Command, args []string) error { return runStats(statsOptions{install: true}) },
	}, &cobra.Command{
		Use:   "uninstall",
		Short: "Убрать ежечасный замер",
		Args:  cobra.NoArgs,
		RunE:  func(cmd *cobra.Command, args []string) error { return runStats(statsOptions{uninstall: true}) },
	})
	return c
}

// olderFlag: срок из --older; прежний --hours ещё понимается.
func olderFlag(cmd *cobra.Command, older string, hours float64) (time.Duration, error) {
	if cmd.Flags().Changed("hours") {
		return time.Duration(hours * float64(time.Hour)), nil
	}
	return ui.ParseSpan(older)
}

func ipCommand(env *app.Env) *cobra.Command {
	var scan bool
	c := &cobra.Command{
		Use:   "ip [адрес|имя] [--scan]",
		Short: "Внешний IP: страна, город, провайдер; с адресом - чей он, что на нём видно и в каких он списках",
		Long: `Без аргумента - свой внешний адрес: страна, город, провайдер, напрямую и через SOCKS tim.
С адресом или именем - карточка чужого адреса: сеть и её владелец, место, обратное имя, порты и что на них
отвечает, какие сайты на нём сейчас, чёрные списки почты, списки массовых сканеров. К самому адресу запросов
нет: он уходит в whois.cymru.com, ipwho.is, internetdb.shodan.io, ip.thc.org (запасной - hackertarget.com),
api.greynoise.io и DNS чёрных списков. Внутренний адрес никуда не уходит.
--scan проверяет порты сам, без Shodan: полсотни частых, по приветствию сервиса, без входа и подбора; работает и с
внутренним адресом. Чужой сервер проверяй с согласия владельца.`,
		Args: cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) == 1 {
				r, err := ipCardReport(args[0], scan)
				if err != nil {
					return err
				}
				return view.Show(r, view.AsJSON)
			}
			r, err := ipReport(env.Cfg.Tunnel.Port)
			if err != nil {
				return err
			}
			return view.Show(r, view.AsJSON)
		},
	}
	c.Flags().BoolVar(&scan, "scan", false, "проверить порты самим, а не по данным Shodan")
	return app.WithJSON(c)
}
