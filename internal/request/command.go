// Package request: tim request - отправить один HTTP-запрос и разобрать ответ, хранить шаблоны и окружения.
package request

import (
	"context"
	"os"
	"os/signal"
	"strings"
	"syscall"

	"github.com/spf13/cobra"

	"github.com/TimurTurdyev/tim/internal/app"
	"github.com/TimurTurdyev/tim/internal/httpreq"
	"github.com/TimurTurdyev/tim/internal/reqbook"
	"github.com/TimurTurdyev/tim/internal/ui"
)

const long = `Один запрос по явной команде: без повторов, переходов по редиректам и общих cookies. Сертификат проверяется.

Метод можно не писать: без тела это GET, с телом - POST. Схема в адресе обязательна: http:// или https://.
{{имя}} - переменная из окружения (--env), --var или --secret. Переменные оболочки tim сам не читает.

Секреты в команде не пишутся, она остается в истории оболочки. Для них --secret, --secret-header и --auth-file:
файл, "-" (stdin) или без значения - тогда tim спросит скрытым вводом и покажет, куда уйдет запрос.

Тело ответа идет в stdout, остальное в stderr. В терминале JSON с отступами, в трубу - байты как пришли.
Сохраняется только запись в истории: когда, метод, итог и время. Адреса и данных в ней нет.

Коды: 0 ответ получен, и 4xx, и 5xx тоже; 1 не прочитались или не записались свои файлы; 2 ввод не принят, запрос
не уходил; 3 ответа нет или он оборвался; 4 - 4xx и 5xx с --fail; 5 - diff --exit-code нашел отличия; 6 ответ есть,
но он больше предела или файл не записан; 130 остановлено.`

// Commands: команды раздела.
func Commands() []*cobra.Command {
	in := &input{}
	c := app.WithJSON(&cobra.Command{
		Use:   "request [метод] <адрес>",
		Short: "HTTP-запрос: тело, заголовки, авторизация, шаблоны и окружения, сравнение ответов",
		Long:  long,
		Example: `tim request http://localhost:8080/orders
tim request PUT http://localhost:8080/orders/17 --json-body order.json
tim request https://api.example.com/me --auth bearer      # токен спросит скрытым вводом
tim request run shop/order --env dev                      # сохраненный шаблон
tim request http://localhost:8080/orders --snapshot old.json
tim request diff old.json new.json                        # без сети`,
		RunE: guard(func(ctx context.Context, args []string) error {
			if len(args) == 0 {
				return reject("нужен адрес: tim request http://localhost:8080/orders. Все команды: tim request --help")
			}
			return in.sendTyped(ctx, args)
		}),
	})
	c.SetFlagErrorFunc(func(cmd *cobra.Command, _ error) error {
		return reject("флаг не подошел: такого нет или у него не то значение. Все флаги: " + cmd.CommandPath() + " --help")
	})
	in.bindTemplate(c)
	in.bindValues(c)
	in.bindOutput(c)
	c.AddCommand(runCommand(), saveCommand(), listCommand(), showCommand(), removeCommand(),
		collectionCommand(), envCommand(), historyCommand(), diffCommand())
	return []*cobra.Command{c}
}

// guard: общее начало каждой команды раздела - не из экрана, с остановкой по Ctrl+C.
func guard(run func(ctx context.Context, args []string) error) func(*cobra.Command, []string) error {
	return func(cmd *cobra.Command, args []string) error {
		if ui.Captured() {
			return ui.Verdictf("tim request работает только своей командой в терминале")
		}
		parent := cmd.Context()
		if parent == nil {
			parent = context.Background()
		}
		ctx, stop := signal.NotifyContext(parent, os.Interrupt, syscall.SIGTERM)
		defer stop()
		return run(ctx, args)
	}
}

func (in *input) bindTemplate(c *cobra.Command) {
	f := c.Flags()
	f.StringArrayVarP(&in.query, "query", "q", nil, "параметр имя=значение, можно несколько раз")
	f.StringArrayVarP(&in.headers, "header", "H", nil, "заголовок \"Имя: значение\", можно несколько раз; секретный - только ссылкой {{имя}}")
	f.StringVar(&in.jsonBody, "json-body", "", "тело JSON из файла или - (stdin), {{имя}} подставляется")
	f.StringVar(&in.textBody, "text-body", "", "текстовое тело из файла или -, {{имя}} подставляется")
	f.StringVar(&in.auth, "auth", "", "авторизация: bearer, basic, key или key:Имя-Заголовка")
	f.StringVar(&in.user, "user", "", "имя для --auth basic")
	_ = c.RegisterFlagCompletionFunc("auth", cobra.FixedCompletions([]string{"bearer", "basic", "key"}, cobra.ShellCompDirectiveNoFileComp))
}

func (in *input) bindValues(c *cobra.Command) {
	f := c.Flags()
	f.StringVar(&in.body, "body", "", "тело из файла или -, байты уйдут как есть")
	f.StringVarP(&in.env, "env", "e", "", "окружение с переменными")
	f.StringArrayVar(&in.vars, "var", nil, "переменная имя=значение на этот запуск")
	f.StringArrayVar(&in.secrets, "secret", nil, "секретная переменная: имя=файл, имя=- или имя - спросить скрыто")
	f.StringArrayVar(&in.secretHeaders, "secret-header", nil, "секретный заголовок: Имя=файл, Имя=- или Имя - спросить скрыто")
	f.StringVar(&in.authFile, "auth-file", "", "токен, пароль или ключ из файла или -")
	f.DurationVar(&in.timeout, "timeout", httpreq.UsualTime, "сколько ждать ответ целиком, от 1s до 10m")
	_ = c.RegisterFlagCompletionFunc("env", func(*cobra.Command, []string, string) ([]string, cobra.ShellCompDirective) {
		return envNames(), cobra.ShellCompDirectiveNoFileComp
	})
}

func (in *input) bindOutput(c *cobra.Command) {
	f := c.Flags()
	f.StringVarP(&in.out, "out", "o", "", "записать тело в новый файл; неполное не записывается")
	f.StringVar(&in.snapshot, "snapshot", "", "записать ответ целиком в новый файл для tim request diff; в нем и заголовки, и cookies")
	f.BoolVar(&in.raw, "raw", false, "не расставлять отступы в JSON")
	f.BoolVarP(&in.showHeaders, "include", "i", false, "показать заголовки ответа")
	f.BoolVar(&in.fail, "fail", false, "код выхода 4, если ответ 4xx или 5xx")
}

func runCommand() *cobra.Command {
	in := &input{}
	c := app.WithJSON(&cobra.Command{
		Use:   "run <коллекция/имя>",
		Short: "Отправить сохраненный запрос",
		Long:  "Собирает запрос из шаблона и отправляет. Метод, который может что-то изменить, сначала спросит; для скриптов есть -y.",
		Example: `tim request run shop/order --env dev
tim request run shop/order --env dev --dry-run     # что уйдет, без отправки
tim request run shop/create --env dev --secret token=token.txt -y`,
		ValidArgsFunction: completeRequests,
		RunE: guard(func(ctx context.Context, args []string) error {
			r, _, err := pickRequest(args)
			if err != nil {
				return err
			}
			return in.send(ctx, r.Template, &r.Mark)
		}),
	})
	in.bindValues(c)
	in.bindOutput(c)
	return c
}

func saveCommand() *cobra.Command {
	in, replace := &input{}, false
	c := app.WithJSON(&cobra.Command{
		Use:   "save <коллекция/имя> [метод] <адрес>",
		Short: "Сохранить шаблон запроса, ничего не отправляя",
		Long: `Показывает, что окажется на диске, и спрашивает. Секретные значения не сохраняются, вместо них ссылка {{имя}} или
пусто. Все остальное, что написано в адресе, параметрах, заголовках и теле, сохраняется как есть.`,
		Example: `tim request save shop/order '{{base}}/orders/{{id}}' --auth bearer
tim request save shop/create POST '{{base}}/orders' --json-body order.json
tim request save shop/order '{{base}}/v2/orders/{{id}}' --replace`,
		RunE: guard(func(ctx context.Context, args []string) error { return in.save(ctx, args, replace) }),
	})
	in.bindTemplate(c)
	c.Flags().BoolVar(&replace, "replace", false, "заменить шаблон с этим именем")
	return c
}

func listCommand() *cobra.Command {
	return app.WithJSON(&cobra.Command{
		Use:     "list [слово]",
		Short:   "Сохраненные запросы",
		Example: "tim request list\ntim request list shop --json",
		RunE:    guard(func(_ context.Context, args []string) error { return showList(strings.Join(args, " ")) }),
	})
}

func showCommand() *cobra.Command {
	return app.WithJSON(&cobra.Command{
		Use:               "show <коллекция/имя>",
		Short:             "Показать шаблон",
		Example:           "tim request show shop/order",
		ValidArgsFunction: completeRequests,
		RunE:              guard(func(_ context.Context, args []string) error { return showRequest(args) }),
	})
}

func removeCommand() *cobra.Command {
	return &cobra.Command{
		Use:               "rm <коллекция/имя>",
		Short:             "Удалить шаблон",
		Example:           "tim request rm shop/order",
		ValidArgsFunction: completeRequests,
		RunE:              guard(removeRequest),
	}
}

func historyCommand() *cobra.Command {
	c := app.WithJSON(&cobra.Command{
		Use:     "history",
		Short:   "Последние запуски из окна и терминала, без адресов и данных",
		Example: "tim request history\ntim request history clear",
		RunE: guard(func(_ context.Context, args []string) error {
			if len(args) > 0 {
				return reject("такого действия нет: tim request history или tim request history clear")
			}
			return showHistory()
		}),
	})
	c.AddCommand(&cobra.Command{
		Use:   "clear",
		Short: "Стереть историю запусков",
		RunE: guard(func(ctx context.Context, _ []string) error {
			if err := agree(ctx, "Стереть всю историю запросов?"); err != nil {
				return err
			}
			return done(reqbook.ClearHistory(), "История стерта")
		}),
	})
	return c
}

func diffCommand() *cobra.Command {
	raw, code := false, false
	c := app.WithJSON(&cobra.Command{
		Use:   "diff <старый> <новый>",
		Short: "Сравнить два сохраненных ответа без сети",
		Long:  "Сравнивает код, заголовки и тело двух файлов из --snapshot. JSON сравнивается с отступами, --raw - как пришел.",
		Example: `tim request diff old.json new.json
tim request diff old.json new.json --exit-code     # код 5, если ответы разные`,
		RunE: guard(func(ctx context.Context, args []string) error { return compare(ctx, args, raw, code) }),
	})
	c.Flags().BoolVar(&raw, "raw", false, "сравнивать тело как пришло")
	c.Flags().BoolVar(&code, "exit-code", false, "код выхода 5, если ответы отличаются")
	return c
}

func completeRequests(_ *cobra.Command, args []string, _ string) ([]string, cobra.ShellCompDirective) {
	if len(args) > 0 {
		return nil, cobra.ShellCompDirectiveNoFileComp
	}
	return requestNames(), cobra.ShellCompDirectiveNoFileComp
}
