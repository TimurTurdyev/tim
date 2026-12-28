package sites

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"os/signal"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/charmbracelet/x/term"
	"github.com/spf13/cobra"

	"github.com/TimurTurdyev/tim/internal/app"
	"github.com/TimurTurdyev/tim/internal/config"
	"github.com/TimurTurdyev/tim/internal/health"
	"github.com/TimurTurdyev/tim/internal/history"
	"github.com/TimurTurdyev/tim/internal/oneoff"
	"github.com/TimurTurdyev/tim/internal/runner"
	"github.com/TimurTurdyev/tim/internal/ui"
	"github.com/TimurTurdyev/tim/internal/view"
	"github.com/TimurTurdyev/tim/report"
)

const (
	webHistory = "history"
	webReport  = "report"
	webAll     = "all"
	webWidth   = 100

	webAsks = "8 вопросов публичному DNS (Cloudflare или Google) и не больше одного запроса к самому сайту"
)

type webOptions struct {
	out  string
	html bool
}

// webLook: ответ tim web в JSON. Разделы - все или один, о котором спросили.
type webLook struct {
	Host    string           `json:"host"`
	Show    string           `json:"show"`
	URL     string           `json:"url"`
	Trimmed bool             `json:"trimmed,omitempty"` // из ссылки взято только имя
	Started time.Time        `json:"started"`
	Ended   time.Time        `json:"ended"`
	Ask     *oneoff.Asked    `json:"ask,omitempty"` // чем запрос отличался от обычного
	Verdict oneoff.Verdict   `json:"verdict"`
	Notes   []oneoff.Finding `json:"notes,omitempty"`
	Tabs    []oneoff.Tab     `json:"tabs"`
}

type webLetter struct {
	Host  string       `json:"host"`
	Ended time.Time    `json:"ended"`
	Level report.Level `json:"level"`
	Text  string       `json:"text"`
	HTML  string       `json:"html,omitempty"`
	File  string       `json:"file,omitempty"`
}

type webPlan struct {
	DryRun  bool   `json:"dry_run"`
	Host    string `json:"host"`
	URL     string `json:"url"`
	Trimmed bool   `json:"trimmed,omitempty"`
	Asks    string `json:"asks"`
	File    string `json:"file,omitempty"`

	Ask *oneoff.Asked `json:"ask,omitempty"`
}

type webSite struct {
	Host   string         `json:"host"`
	Level  report.Level   `json:"level"`
	Text   string         `json:"text"`
	At     time.Time      `json:"at,omitzero"`
	From   string         `json:"from,omitempty"`
	Checks []health.Check `json:"checks"`
}

type webHome struct {
	Sites []webSite `json:"sites"`
	Odd   []Odd     `json:"odd"`
	Daily Daily     `json:"daily"`
}

func webSections() []string {
	var out []string
	for _, t := range oneoff.TabNames {
		out = append(out, t.ID)
	}
	return append(out, webAll, webHistory, webReport)
}

func webCommand(env *app.Env) *cobra.Command {
	var o webOptions
	var how askFlags
	c := &cobra.Command{
		Use:   "web [домен|url] [" + strings.Join(webSections(), "|") + "]",
		Short: "Веб: проверить свой или чужой сайт, понять причину, сравнить и дать отчет",
		Long: `Без аргументов в терминале открывает раздел "Веб", а в трубе, с --json или --dry-run печатает, что уже известно о
сайтах из списка. В сеть при этом не ходит.

С именем - одна разовая проверка: ` + webAsks + `:
GET https://имя/ без переходов по перенаправлениям, не больше 1 МБ главной. Из ссылки берется только имя: путь, параметры и
порт не отправляются, ссылка с логином не принимается. Каждый запуск, и с разделом, и с report, - новая проверка.
Разделы только выбирают, что показать:
  dns     записи и сколько их можно помнить    mail    MX, SPF и DMARC этого имени
  http    соединение и ответ                   seo     заголовок, описание, canonical, robots, h1
  ssl     сертификат и его срок                speed   DNS, TCP, TLS и первый байт
  report  отчет для клиента: текст, --html - страница для печати, --out - сохранить ее в новый файл
  all     все сразу: эта же проверка, домен целиком и безопасность, коротко на одном экране; около минуты
  history прошлые проверки сайта из списка; только с диска, в сеть не ходит

Чем отличается от соседей: tim check обходит весь список sites и записывает итог, tim site daily делает это каждый день.
tim web ничего не записывает и в список не добавляет.
Раздел all делает то же, что tim domain и tim audit: имя домена узнают crt.sh, Shodan и другие сервисы, а tim запоминает
ответы о домене, чтобы в следующий раз показать, что изменилось. Чужой сайт, которого нет в sites, спрашивают осторожно:
без забытых файлов и портов баз. Саму команду вместе с аргументами может помнить история оболочки.

Сайт за защитой от роботов (Qrator, Servicepipe, Cloudflare и другие) вместо страницы присылает проверку браузера, и tim
говорит об этом прямо. Можно спросить иначе: --as chrome представится браузером, -H добавит свой заголовок, а в @файл
годится и целая команда из "Скопировать как cURL" браузера. С ключами вроде Cookie лучше так: в истории оболочки и в
списке процессов останется только имя файла. В итог попадают имена своих заголовков, значения - никуда. Настройки
действуют только на запрос к главной, домен и безопасность в all идут как обычно.

--json: у проверки schema tim.web/1 - host, verdict (level, text, why, fix), notes и tabs со строками rows; у строки
state ok, none (записи нет), fail (не узнали) или skip (не дошло). У report - tim.web.report/1, у history -
tim.web.history/1, у all - tim.web.all/1, без имени - tim.web.sites/1, с --dry-run - tim.web.plan/1.
Код выхода 0, если проверка дошла до конца, даже когда с сайтом беда: она в verdict. Неверное имя, занятый файл
или прерванная проверка - код 1.`,
		Args: cobra.MaximumNArgs(2),
		ValidArgsFunction: func(cmd *cobra.Command, args []string, toComplete string) ([]string, cobra.ShellCompDirective) {
			switch len(args) {
			case 0:
				return siteNames(cmd, args, toComplete)
			case 1:
				return webSections(), cobra.ShellCompDirectiveNoFileComp
			}
			return nil, cobra.ShellCompDirectiveNoFileComp
		},
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) == 0 {
				if o != (webOptions{}) {
					return ui.Errorf("--html и --out - для отчета: tim web <домен> report")
				}
				if how.set() {
					return ui.Errorf("--as и -H - для проверки сайта: tim web <домен> --as chrome")
				}
				if app.Interactive() && term.IsTerminal(os.Stdout.Fd()) && !ui.Captured() && !view.AsJSON && !runner.DryRun {
					return env.Open(WebScreen(env))
				}
				return printWeb(env.Cfg, view.AsJSON)
			}
			section := ""
			if len(args) > 1 {
				section = args[1]
			}
			return webOne(cmd.Context(), env, args[0], section, o, how, view.AsJSON)
		},
	}
	c.Flags().BoolVar(&o.html, "html", false, "отчет страницей: без скриптов и внешних файлов, для печати в PDF")
	how.bind(c)
	c.Flags().StringVar(&o.out, "out", "", "сохранить страницу отчета: новый файл или папка; существующий файл не меняется")
	return app.WithJSON(c)
}

func webOne(parent context.Context, env *app.Env, arg, section string, o webOptions, how askFlags, asJSON bool) error {
	if section != "" && !slices.Contains(webSections(), section) {
		return ui.Errorf("такого раздела нет, есть %s", strings.Join(webSections(), ", "))
	}
	if section != webReport && o != (webOptions{}) {
		return ui.Errorf("--html и --out - для отчета: tim web <домен> report")
	}
	host, trimmed, err := OneName(arg)
	if err != nil {
		return ui.Errorf("%v", err)
	}
	if section == webHistory && how.set() {
		return ui.Errorf("--as и -H - для новой проверки, а history в сеть не ходит")
	}
	if section == webHistory {
		return printPast(host, "tim.web.history/1", "истории у "+oneoff.Show(host)+" нет: в нее попадают проверки сайтов из списка sites, разовые не записываются", asJSON)
	}
	ask, err := how.ask(host)
	if err != nil {
		return err
	}
	if o.out != "" {
		if o.out, err = freeFile(o.out, host); err != nil {
			return err
		}
	}
	if section == webAll {
		return webEverything(parent, env, host, trimmed, ask, asJSON)
	}
	url := "https://" + host + "/"
	if runner.DryRun {
		if asJSON {
			return view.JSON(report.Report{Schema: "tim.web.plan/1", Data: webPlan{true, host, url, trimmed, webAsks, o.out, ask.Asked()}})
		}
		runner.Note("проверить " + url + ": " + webAsks + "; ничего не записывать")
		if a := ask.Asked(); a != nil {
			runner.Note(a.Words())
		}
		if o.out != "" {
			runner.Note("сохранить отчет в " + o.out)
		}
		return nil
	}
	if !asJSON {
		said := "проверяю " + url
		if trimmed {
			said += ", из ссылки взято только имя"
		}
		if a := ask.Asked(); a != nil {
			said += ", " + a.Words()
		}
		ui.Aside(ui.Dim, said)
	}
	ctx, stop := signal.NotifyContext(parent, os.Interrupt)
	defer stop()
	look, whole := oneoff.Run(ctx, host, ask, func(oneoff.Look) {})
	if !whole || ctx.Err() != nil {
		return ui.Errorf("проверка прервана, итога нет")
	}
	if section == webReport {
		return giveReport(ctx, look, o, asJSON)
	}
	tabs := slices.DeleteFunc(slices.Clone(look.Tabs), func(t oneoff.Tab) bool { return section != "" && t.ID != section })
	if asJSON {
		return view.JSON(report.Report{Schema: "tim.web/1", Data: webLook{look.Host, look.Show, url, trimmed, look.Started, look.Ended, look.Ask, look.Verdict, look.Notes, tabs}})
	}
	w := webCols()
	ui.Println(ui.Strong(look.Show) + ui.Dim(" \u00b7 разовая проверка, "+webDate(look.Ended)))
	if section == "" {
		printLines(lookLines(look, nil, w))
		ui.Println("")
		ui.Println(ui.Dim("подробно: tim web " + look.Show + " " + strings.Join(webSections(), "|")))
		return nil
	}
	printLines(verdictLines(look.Verdict, w))
	ui.Println("")
	ui.Println(ui.Strong(tabs[0].Title))
	printLines(tabLines(tabs[0], w))
	return nil
}

func giveReport(ctx context.Context, l oneoff.Look, o webOptions, asJSON bool) error {
	out := webLetter{Host: l.Host, Ended: l.Ended, Level: l.Verdict.Level, Text: oneoff.Letter(l, nil)}
	page := oneoff.Report(l, nil)
	if o.out != "" {
		if err := writeNew(ctx, o.out, page); err != nil {
			return err
		}
		out.File = o.out
	}
	if o.html {
		out.HTML = page
	}
	switch {
	case asJSON:
		return view.JSON(report.Report{Schema: "tim.web.report/1", Data: out})
	case o.html:
		ui.Println(strings.TrimRight(page, "\n"))
	default:
		ui.Println(out.Text)
	}
	if out.File != "" {
		ui.Aside(ui.Dim, "отчет сохранен: "+out.File)
	}
	return nil
}

// freeFile: куда ляжет отчет. Занятое имя видно до проверки, а не после нее.
func freeFile(path, host string) (string, error) {
	st, err := os.Stat(path)
	if err == nil && st.IsDir() {
		path = filepath.Join(path, oneoff.FileName(host, time.Now()))
		_, err = os.Stat(path)
	}
	if err == nil {
		return "", ui.Errorf("файл уже есть, поверх не пишу: %s", path)
	}
	if up, err := os.Stat(filepath.Dir(path)); err != nil || !up.IsDir() {
		return "", ui.Errorf("папки %s нет", filepath.Dir(path))
	}
	return path, nil
}

// writeNew не трогает то, что уже лежит под этим именем, и ничего не создает, если отчета уже не ждут.
func writeNew(ctx context.Context, path, text string) error {
	if ctx.Err() != nil {
		return ui.Errorf("проверка прервана, отчет не сохранен")
	}
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if errors.Is(err, fs.ErrExist) {
		return ui.Errorf("файл уже есть, поверх не пишу: %s", path)
	} else if err != nil {
		return ui.Errorf("отчет не сохранен: %v", err)
	}
	_, err = f.WriteString(text)
	if err = errors.Join(err, f.Close()); err != nil {
		return ui.Errorf("отчет записан не весь, файл %s не годится: %v", path, err)
	}
	return nil
}

func printWeb(cfg *config.Config, asJSON bool) error {
	hosts, odd := readList(cfg)
	list := make([]siteState, 0, len(hosts))
	for _, h := range hosts {
		list = append(list, stateOf(h))
	}
	sortSites(list)
	d := DailyState()
	if asJSON {
		out := webHome{Sites: []webSite{}, Odd: append([]Odd{}, odd...), Daily: d}
		for i := range list {
			s := &list[i]
			one := webSite{Host: s.host, Checks: append([]health.Check{}, public([]health.Row{s.row})[0].Checks...)}
			one.Level, one.Text = s.headline()
			if s.open != nil {
				one.At, one.From = s.open.at, s.open.kind
			}
			out.Sites = append(out.Sites, one)
		}
		return view.JSON(report.Report{Schema: "tim.web.sites/1", Data: out})
	}
	if len(list) == 0 {
		ui.Println("Своих сайтов в списке нет. Проверить любой: tim web example.com")
	} else {
		b := sitesData(list)
		ui.Println(ui.Dim(b.Long))
		for _, r := range b.Rows {
			ui.Println(strings.TrimRight(r.Long, " "))
		}
		ui.Println(ui.Dim(b.Status + ", сейчас ничего не проверялось. Обновить: tim check"))
	}
	for _, o := range odd {
		ui.Println(oddLine(o))
	}
	switch {
	case d.Error != "":
		ui.Println(ui.Dim("ежедневная проверка: узнать не удалось"))
	case d.On:
		ui.Println(ui.Dim("ежедневная проверка: каждый день в " + d.At))
	default:
		ui.Println(ui.Dim("ежедневная проверка не включена: tim site daily on"))
	}
	return nil
}

func oddLine(o Odd) string { return ui.Warn("\u25b2 "+o.Host+" не проверяется: ") + o.Why }

func printLines(list []string) {
	for _, l := range list {
		ui.Println(l)
	}
}

// webCols: в трубе строки не переносятся.
func webCols() int {
	if w := ui.Cols(); w > 0 {
		return min(w, webWidth)
	}
	return 10000
}

// pastOf: журнал сайта так, как он назван в списке.
func pastOf(host string) (string, []history.Event, error) {
	cfg, err := config.Load()
	if err != nil {
		return host, nil, err
	}
	for _, h := range Hosts(cfg) {
		if sameSite(h, host) {
			host = h
		}
	}
	list, err := history.List(host)
	if err != nil {
		return host, nil, ui.Errorf("%v", err)
	}
	return host, list, nil
}
