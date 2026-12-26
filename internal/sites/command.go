package sites

import (
	"time"

	"github.com/spf13/cobra"

	"github.com/TimurTurdyev/tim/internal/app"
	"github.com/TimurTurdyev/tim/internal/config"
	"github.com/TimurTurdyev/tim/internal/ui"
	"github.com/TimurTurdyev/tim/internal/view"
)

// checkOptions: что проверять и как часто обходить по расписанию.
type checkOptions struct {
	servers, install, uninstall, notify, json, machine bool
	older                                              time.Duration
	at                                                 string
}

// domainOptions: сколько собирать о домене и куда выводить.
type domainOptions struct {
	fast, own, fresh, noNeighbors, json, openMap, all, twins bool
	scan, scanSet, direct                                    bool
	mapOut                                                   string
}

// corsOptions: что собирается сделать фронтенд.
type corsOptions struct {
	origin, method    string
	headers           []string
	credentials, json bool
}

// watchOptions: как часто опрашивать и ждать ли уведомлений.
type watchOptions struct {
	every, timeout time.Duration
	quiet          bool
}

// Commands: команды раздела.
func Commands(env *app.Env) []*cobra.Command {
	return []*cobra.Command{checkCommand(env), certCommand(env), dnsCommand(), siteCommand(), whyCommand(), auditCommand(env), domainCommand(env),
		mailCommand(env), webCommand(env), httpCommand(), ogCommand(), corsCommand(), watchCommand(), notifyCommand(env)}
}

// siteNames: сайты из списка sites - для дополнения в оболочке.
func siteNames(cmd *cobra.Command, args []string, toComplete string) ([]string, cobra.ShellCompDirective) {
	cfg, err := config.Load()
	if err != nil {
		return nil, cobra.ShellCompDirectiveError
	}
	return siteHosts(cfg, nil), cobra.ShellCompDirectiveNoFileComp
}

func notifyCommand(env *app.Env) *cobra.Command {
	c := app.WithJSON(&cobra.Command{
		Use:   "notify [test]",
		Short: "Куда обход шлёт итог: Telegram и ntfy из [notify] конфига; test - пробное сообщение",
		Long: `Обход по расписанию (tim check install) шлёт одно сообщение: только новое со степенью ✕ или ▲
с прошлого раза. Кроме уведомления системы - в Telegram и ntfy, если они есть в конфиге:
  [notify]
  telegram = "123456:ABC..."   # токен бота от @BotFather
  chat = "123456789"           # кому: свой id, его скажет @userinfobot
  ntfy = "https://ntfy.sh/моя-тема"`,
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error { return notifyStatus(env.Cfg) },
	})
	c.AddCommand(&cobra.Command{
		Use:   "test",
		Short: "Пробное сообщение во все настроенные места",
		Args:  cobra.NoArgs,
		RunE:  func(cmd *cobra.Command, args []string) error { return notifyTest(env.Cfg) },
	})
	return c
}

func checkCommand(env *app.Env) *cobra.Command {
	var o checkOptions
	var older string
	var hours float64
	c := &cobra.Command{
		Use:   "check [сайт...] [--servers] | check install [--at 09:30] | uninstall",
		Short: "Обход: ответ, сертификат, почта и срок домена у сайтов, с --servers - ещё серверы",
		Long: `Обходит сайты из конфига или из аргументов: ответ, сертификат, почта, срок домена. Записи DNS сравниваются
с прошлым разом. Обычная проверка не обращается к Cert Spotter: сертификат она берет с самого сайта. Записи DNS и срок
домена спрашивает у резолвера и реестра, при отказе реестра - у rdap.org и whois.
Обход по расписанию (tim check install) и tim check --notify идут дальше: сверяют выпуски сертификатов по
api.certspotter.com (без обхода их показывает tim domain, кроме --own и --fast) и смотрят, что видно снаружи:
новые имена домена и новые порты своих серверов, порты проверяет сам. Имена ищет сам - словарём у серверов зоны (за
VPN через DoH), по записям домена и в архиве tim data - и спрашивает api.certspotter.com, ip.thc.org и
api.subdomain.center; адреса уходят в internetdb.shodan.io, а без таблиц tim data и в whois.cymru.com. Новым имя
называет только источник, который прошёл всё: словарь через DoH за свой срок проходит не весь, и имя, которое знает
один он, в сравнение не идёт - с [domain] direct = true словарь проходит весь. Новое держится, пока не отметишь своим:
space на экране tim domain.`,
		RunE: func(cmd *cobra.Command, args []string) error {
			o.json = view.AsJSON
			var err error
			if o.older, err = olderFlag(cmd, older, hours); err != nil {
				return err
			}
			return check(env, args, o)
		},
	}
	f := c.Flags()
	f.BoolVar(&o.servers, "servers", false, "и серверы из ~/.ssh/config: место, юниты, обновления, sshd - только чтение")
	f.BoolVar(&o.machine, "machine", false, "защита этой машины: FileVault, файрвол, ключи ssh без пароля, автозапуск, что видно в сети")
	f.StringVar(&older, "older", "8h", "с какого возраста процесс на порту считается забытым: 8h, 2d")
	f.BoolVar(&o.notify, "notify", false, "обход как по расписанию, со сторонними сервисами, и уведомление системы, если есть плохие строки")
	// Прежние флаги остаются скрытыми: их знают поставленные задания и чужие скрипты.
	f.Float64Var(&hours, "hours", 0, "")
	f.BoolVar(&o.install, "install", false, "")
	f.BoolVar(&o.uninstall, "uninstall", false, "")
	f.StringVar(&o.at, "at", "09:30", "")
	f.Bool("local", false, "")
	f.Bool("net", false, "")
	for _, name := range []string{"hours", "install", "uninstall", "at", "local", "net"} {
		_ = f.MarkHidden(name)
	}
	install := &cobra.Command{
		Use:   "install [--at 09:30] [--servers]",
		Short: "Обходить каждый день и присылать уведомление, если что-то плохо",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			return check(env, nil, checkOptions{install: true, at: o.at, servers: o.servers})
		},
	}
	install.Flags().StringVar(&o.at, "at", "09:30", "во сколько обходить")
	install.Flags().BoolVar(&o.servers, "servers", false, "и серверы из ~/.ssh/config")
	c.AddCommand(install, &cobra.Command{
		Use:   "uninstall",
		Short: "Убрать ежедневный обход",
		Args:  cobra.NoArgs,
		RunE:  func(cmd *cobra.Command, args []string) error { return check(env, nil, checkOptions{uninstall: true}) },
	})
	return app.WithJSON(c)
}

// olderFlag: срок из --older; прежний --hours ещё понимается.
func olderFlag(cmd *cobra.Command, older string, hours float64) (time.Duration, error) {
	if cmd.Flags().Changed("hours") {
		return time.Duration(hours * float64(time.Hour)), nil
	}
	return ui.ParseSpan(older)
}

func certCommand(env *app.Env) *cobra.Command {
	var asJSON bool
	c := &cobra.Command{
		Use:   "cert [host[:port]...] [--json]",
		Short: "TLS-сертификат: один домен - подробно, несколько или без аргументов - сроки списком",
		RunE: func(cmd *cobra.Command, args []string) error {
			asJSON = view.AsJSON
			if len(args) != 1 {
				return printExpiries(env.Cfg, args, asJSON)
			}
			return printCert(args[0], asJSON)
		},
	}
	return app.WithJSON(c)
}

func dnsCommand() *cobra.Command {
	var server string
	var asJSON bool
	c := &cobra.Command{
		Use:   "dns <host> [--server 1.1.1.1] [--json]",
		Short: "Записи A, AAAA, CNAME, MX, NS, TXT, CAA и подписана ли зона (DNSSEC)",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			asJSON = view.AsJSON
			return printDNS(args[0], server, asJSON)
		},
	}
	c.Flags().StringVar(&server, "server", "", "резолвер, например 1.1.1.1")
	c.AddCommand(&cobra.Command{
		Use:   "flush",
		Short: "Сбросить DNS-кэш системы (sudo)",
		Args:  cobra.NoArgs,
		RunE:  func(cmd *cobra.Command, args []string) error { return flushDNS() },
	}, app.WithJSON(&cobra.Command{
		Use:   "servers",
		Short: "DNS-серверы основного резолвера",
		Args:  cobra.NoArgs,
		RunE:  func(cmd *cobra.Command, args []string) error { return printDNSServers() },
	}))
	return app.WithJSON(c)
}

func siteCommand() *cobra.Command {
	var asJSON bool
	c := &cobra.Command{
		Use:   "site <домен|url>",
		Short: "Что за сайт: IP и где он, регистрация домена, сертификат, HTTP, CMS",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			asJSON = view.AsJSON
			return printSite(args[0], asJSON)
		},
	}
	c.AddCommand(stepsCommand(), historyCommand(), dailyCommand())
	return app.WithJSON(c)
}

func auditCommand(env *app.Env) *cobra.Command {
	var o auditOptions
	c := &cobra.Command{
		Use:   "audit [домен|url] [--gentle] [--json] [--md|--html [--out файл]]",
		Short: "Аудит сайта снаружи: открытые файлы, заголовки, куки, переход на https",
		Long: `Смотрит сайт так, как его видит любой бот: главную, переход с http на https, заголовки безопасности,
флаги кук, страницу ошибки и пути, которые не должны открываться (.env, .git, дампы базы, журналы, phpinfo,
Telescope, панели баз). Ещё - версии TLS и цепочку сертификата, версии nginx, PHP и CMS без поддержки
(endoflife.date, кэш на сутки), порты баз наружу, robots и sitemap, мягкую 404, www и без www, разметку
главной (title, description, lang, h1, favicon, смешанное содержимое), битые ссылки с главной, сжатие,
HTTP/2 и кэш статики, скорость первого байта, CAA, DNSSEC и разнесённость NS, поддомены с CNAME на чужой
сервис, где имя никто не занял, отдают ли серверы имён всю зону любому (AXFR). Находка - по содержимому
ответа, а не по коду 200: заглушки отдают главную на любой путь. --md и --html пишут отчёт для клиента:
у каждой находки почему это важно и что сделать. Проверяй свои сайты и те, что попросили проверить.
--gentle - только то, что видит обычный посетитель: без путей вроде /.env, портов баз и передачи зоны.
Если сайт ответил 429 (просит спрашивать реже), tim перестает обходить ссылки и говорит, сколько проверил.`,
		Args:              cobra.MaximumNArgs(1),
		ValidArgsFunction: siteNames,
		RunE: func(cmd *cobra.Command, args []string) error {
			o.json = view.AsJSON
			return runAudit(app.First(args), o)
		},
	}
	c.Flags().BoolVar(&o.gentle, "gentle", false, "мягко, для чужого сайта: без путей вроде /.env, портов баз и передачи зоны")
	c.Flags().BoolVar(&o.md, "md", false, "отчёт для клиента в Markdown: audit-<сайт>-<дата>.md")
	c.Flags().BoolVar(&o.html, "html", false, "отчёт для клиента одной HTML-страницей")
	c.Flags().StringVar(&o.out, "out", "", "куда записать отчёт")
	return app.WithJSON(c)
}

func domainCommand(env *app.Env) *cobra.Command {
	var o domainOptions
	c := &cobra.Command{
		Use:   "domain [домен] [--own|--fast] [--direct] [--scan] [--map [--out файл]] [--twins] [--json]",
		Short: "Проверить домен целиком: записи, поддомены, адреса, сети, порты, живость, сертификаты",
		Long: `Собирает по домену всё, что видно снаружи: регистрацию, MX, NS и TXT, поддомены, адреса с сетью и страной, что
отвечает каждое имя, порты и продукты серверов сайта, почты и DNS, соседей по адресу, имена под захват, защиту зоны и
писем (CAA, DNSSEC, MTA-STS, TLS-RPT, BIMI) и почтовые адреса в черных списках. Ответы помнит: раздел "История" говорит,
что изменилось с прошлых раз и на каких адресах имена стояли раньше.
Имена ищет сам: словарь на 100 тысяч частых поддоменов проверяет прямо у серверов зоны, читает записи домена (SPF,
SRV, SOA) и обратные имена его сетей, имена из сертификатов и страниц найденных сайтов, соседей по времени выпуска в
журналах сертификатов, локальный архив имён (tim data). Находки помнит до следующего раза. Сторонние сервисы идут
добавкой: отчёт говорит, что нашёл сам, что добавили они и кто из них не ответил.
  без флагов  своё в полную силу и сторонние сервисы
  --own       только своё в полную силу: сторонним сервисам домен не уходит
  --fast      только своё и быстро: короткий словарь, без журналов сертификатов и размножения имён
За VPN, который перехватывает порт 53, словарь идёт через DoH (dns.google) и за свой срок успевает меньше. --direct или
[domain] direct = true в конфиге пускают запросы DNS с физического интерфейса мимо VPN: быстрее и до конца словаря, но
серверы зоны видят адрес твоей сети (только macOS).
Порты чужих доменов - из готовых данных Shodan. У доменов из sites и с --scan tim проверяет порты серверов сам:
полсотни частых, по приветствию сервиса, без входа и подбора. Голому соединению не верит: VPN принимает любое.
Чужой сервер проверяй с согласия владельца.
Куда уходит домен в --own и --fast: серверы зоны или DoH, публичный DNS (Cloudflare или Google), сам сайт, реестр зоны (RDAP или whois); в --own еще
журналы сертификатов (список - www.gstatic.com). Чьи адреса и где они стоят - только по таблицам tim data: без них
сети в этих режимах не подписаны.
Без флагов ещё: crt.sh, api.certspotter.com, ip.thc.org, api.subdomain.center, api.hackertarget.com, запасной для
реестра - rdap.org; адреса серверов - internetdb.shodan.io, а своих и ip.thc.org, адреса почты - черные списки DNS, сети -
stat.ripe.net (город), без таблиц tim data еще whois.cymru.com. Внутренние адреса никуда не уходят.
Пределы: HTTP у 300 имён, порты по Shodan у 100 адресов, своя проверка портов и соседи у 20; что осталось за ними,
сказано внизу. Сторонние списки имён кешируются на 20 часов, --fresh спрашивает заново.
--map - страница с картой и таблицами, --out сохраняет её в файл, а с .xlsx - таблицу.
--twins ищет двойники: опечатки, похожие буквы и та же метка в других зонах, и какие из них
зарегистрированы и принимают почту - так готовят фишинг под сайт и письма.`,
		Args:              cobra.MaximumNArgs(1),
		ValidArgsFunction: siteNames,
		RunE: func(cmd *cobra.Command, args []string) error {
			o.json, o.scanSet = view.AsJSON, cmd.Flags().Changed("scan")
			return domain(env, app.First(args), o)
		},
	}
	f := c.Flags()
	f.BoolVar(&o.fast, "fast", false, "быстро и только своими силами: DNS, короткий перебор словаря и сам сайт")
	f.BoolVar(&o.own, "own", false, "только своими силами, но в полную силу: без сторонних сервисов")
	f.BoolVar(&o.direct, "direct", false, "запросы DNS с физического интерфейса мимо VPN: серверы зоны увидят твой адрес")
	f.BoolVar(&o.fresh, "fresh", false, "спросить источники имён заново, не брать из кэша")
	f.BoolVar(&o.scan, "scan", false, "проверить порты своих серверов самим; у доменов из sites - и без флага, выключить: --scan=false")
	f.BoolVar(&o.noNeighbors, "no-neighbors", false, "не спрашивать соседей по IP")
	f.BoolVar(&o.openMap, "map", false, "собрать страницу с картой и таблицами и открыть")
	f.StringVar(&o.mapOut, "out", "", "сохранить в файл, не открывая: .xlsx - таблицей, иначе страницей")
	f.StringVar(&o.mapOut, "map-out", "", "")
	_ = f.MarkHidden("map-out")
	f.BoolVarP(&o.all, "all", "a", false, "кратко по всем доменам из списка sites")
	f.BoolVar(&o.twins, "twins", false, "двойники домена: опечатки и другие зоны, которые зарегистрированы")
	return app.WithJSON(c)
}

func mailCommand(env *app.Env) *cobra.Command {
	var all, asJSON bool
	var selectors []string
	c := &cobra.Command{
		Use:   "mail [домен] [--all] [--selector s] [--json]",
		Short: "Почта домена: MX, SPF, DKIM, DMARC и что с ними не так",
		Args:  cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			asJSON = view.AsJSON
			switch {
			case all:
				return printMailSummary(env.Cfg)
			case len(args) == 0:
				return ui.Errorf("укажи домен: tim mail example.com (или --all по списку sites)")
			}
			return printMail(args[0], selectors, asJSON)
		},
	}
	c.Flags().BoolVarP(&all, "all", "a", false, "сводка по доменам из списка sites")
	c.Flags().StringSliceVar(&selectors, "selector", nil, "свой DKIM-селектор (можно несколько)")
	return app.WithJSON(c)
}

func httpCommand() *cobra.Command {
	var follow, allHeaders, asJSON bool
	c := &cobra.Command{
		Use:   "http <url> [-L] [--all-headers] [--json]",
		Short: "Сколько отвечает сайт по фазам: DNS, TCP, TLS, первый байт, загрузка",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			asJSON = view.AsJSON
			return printTimings(args[0], follow, allHeaders, asJSON)
		},
	}
	c.Flags().BoolVarP(&follow, "location", "L", false, "идти по редиректам")
	c.Flags().BoolVar(&allHeaders, "all-headers", false, "все заголовки ответа")
	return app.WithJSON(c)
}

func ogCommand() *cobra.Command {
	var asJSON bool
	c := &cobra.Command{
		Use:   "og <url> [--json]",
		Short: "Как ссылка будет выглядеть в Telegram и соцсетях: заголовок, описание, картинка",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			asJSON = view.AsJSON
			return printPreview(args[0], asJSON)
		},
	}
	return app.WithJSON(c)
}

func corsCommand() *cobra.Command {
	var o corsOptions
	c := &cobra.Command{
		Use:   "cors <url> --origin https://app.example.com [--method POST] [--header Authorization] [--credentials]",
		Short: "Пустит ли браузер запрос с этого origin, а если нет - чего именно не хватает",
		Long: `Делает то же, что браузер: preflight OPTIONS, если он нужен, и сам запрос с заголовком Origin.
Сравнивает ответы с тем, что собирается сделать фронтенд, и говорит, какой заголовок мешает.
Тело запроса не отправляется: для разбора CORS хватает заголовков.`,
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			o.json = view.AsJSON
			return checkCORS(args[0], o)
		},
	}
	c.Flags().StringVar(&o.origin, "origin", "", "откуда запрос, например https://app.example.com")
	c.Flags().StringVar(&o.method, "method", "GET", "метод запроса фронтенда")
	c.Flags().StringSliceVar(&o.headers, "header", nil, "свои заголовки запроса (можно несколько)")
	c.Flags().BoolVar(&o.credentials, "credentials", false, "запрос с куками (credentials: include)")
	return app.WithJSON(c)
}

func watchCommand() *cobra.Command {
	var o watchOptions
	c := &cobra.Command{
		Use:   "watch <url> [--every 10s] [--timeout 10s]",
		Short: "Следить за сайтом и сообщить, когда он упал и когда поднялся",
		Long: `Опрашивает адрес раз в --every. Падение - две неудачи подряд (ошибка соединения или код 5xx),
чтобы одно моргание сети не будило зря. На каждой смене состояния - строка и уведомление системы.
Удобно во время деплоя или переезда. Ctrl-C останавливает и печатает итог.`,
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error { return watchSite(args[0], o) },
	}
	c.Flags().DurationVar(&o.every, "every", 10*time.Second, "как часто опрашивать")
	c.Flags().DurationVar(&o.timeout, "timeout", 10*time.Second, "сколько ждать ответа")
	c.Flags().BoolVar(&o.quiet, "quiet", false, "без уведомлений системы")
	return c
}
