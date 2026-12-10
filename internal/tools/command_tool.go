package tools

import (
	"errors"
	"slices"
	"strconv"
	"strings"

	"github.com/spf13/cobra"

	"github.com/TimurTurdyev/tim/internal/app"
	"github.com/TimurTurdyev/tim/internal/kit"
	"github.com/TimurTurdyev/tim/internal/ui"
)

const toolLong = `Локальные преобразования без сети и без записи истории: %d инструментов.

Данные - из stdin или из файла, который ты назвал. Строкой в команде их не передать: команды
остаются в истории оболочки и видны в списке процессов. Результат идет в stdout, пояснения и ошибки -
в stderr, при ошибке код не ноль. Файлы не меняются: --out создает только новый.
Ключ - файлом (--key-file), вторым потоком (--key-file /dev/fd/3 3<файл) или скрытым вводом (--ask-key).
Пределы: текст 2 МБ, файл 16 МБ, результат 32 МБ, 30 секунд.`

// toolCommand: tim tool - те же инструменты, что в окне.
func toolCommand() *cobra.Command {
	c := app.WithJSON(&cobra.Command{
		Use:   "tool",
		Short: "Инструменты для файлов и потоков: JSON, CSV, YAML, JWT, картинки и другие",
		Long:  strings.Replace(toolLong, "%d", strconv.Itoa(len(kit.Catalog)), 1),
		Example: `tim tool                                       # каталог
tim tool find csv                              # найти инструмент
curl -s localhost:8080/orders | tim tool jsonpath '$.items[*]' | tim tool table
tim tool diff old.conf new.conf                # сравнить две настройки
tim tool jwt --ask-key < token.txt             # проверить подпись, ключ не виден`,
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) > 0 {
				return errors.New("такого инструмента нет: весь список - tim tool, поиск - tim tool find csv")
			}
			return showCatalog("")
		},
	})
	c.SetFlagErrorFunc(func(cmd *cobra.Command, _ error) error {
		return ui.Errorf("флаг не подошел: такого нет или у него не то значение. Все флаги: %s --help", cmd.CommandPath())
	})
	c.AddCommand(app.WithJSON(&cobra.Command{
		Use:   "find <слово>",
		Short: "Найти инструмент по слову: csv, токен, картинка",
		RunE:  func(cmd *cobra.Command, args []string) error { return showCatalog(strings.Join(args, " ")) },
	}))
	c.AddCommand(recipesCommand())
	for i, title := range kit.Groups {
		c.AddGroup(&cobra.Group{ID: strconv.Itoa(i), Title: title})
	}
	for _, e := range kit.Catalog {
		c.AddCommand(oneTool(e, toolSpecs[e.ID]))
	}
	return c
}

func oneTool(e kit.Entry, s toolSpec) *cobra.Command {
	set := &job{entry: e, spec: s}
	c := &cobra.Command{
		Use:     e.ID + s.use(e),
		Short:   e.Title + ": " + e.Hint,
		Long:    s.long,
		Example: s.example,
		GroupID: strconv.Itoa(e.Group),
	}
	values := map[string]func() string{}
	for _, f := range s.flags {
		values[f.name] = f.bind(c)
	}
	f := c.Flags()
	f.StringVarP(&set.out, "out", "o", "", "записать в новый файл; существующий не трогается")
	if s.key {
		f.StringVar(&set.keyFile, "key-file", "", "файл с ключом; последний перенос строки не считается")
		f.BoolVar(&set.askKey, "ask-key", false, "спросить ключ скрытым вводом")
	}
	if s.expr {
		f.StringVar(&set.exprFile, "expr-file", "", "взять выражение из файла")
	}
	if e.ID == "xsd" {
		f.StringVar(&set.second, "schema", "", "файл со схемой XSD")
	}
	if e.ID == "image" {
		f.StringVar(&set.outDir, "out-dir", "", "папка для результатов; без нее - новая рядом с исходными")
		c.Use = "image [файл | папка | файлы...]"
	}
	if e.ID == "diff" {
		f.BoolVar(&set.exitCode, "exit-code", false, "код 1, если тексты отличаются")
	}
	var chain stepsFlags
	if e.ID == "steps" {
		chain.bind(c)
		c.Long = stepsLong()
	}
	if !s.data {
		app.WithJSON(c)
	}
	c.RunE = func(cmd *cobra.Command, args []string) error {
		j := *set // своя копия: в экране команда выполняется не раз
		j.opt = map[string]string{}
		for k, v := range s.fixed {
			j.opt[k] = v
		}
		for _, f := range s.flags {
			if err := f.apply(j.opt, values[f.name](), cmd.Flags().Changed(f.name)); err != nil {
				return err
			}
		}
		if j.many(args) {
			return j.runMany(cmd.Context(), args)
		}
		if e.ID == "steps" {
			if chain.save != "" {
				return chain.store(args)
			}
			if err := chain.use(&j); err != nil {
				return err
			}
		}
		if err := j.takeArgs(args); err != nil {
			return err
		}
		return j.runInTerminal(cmd.Context())
	}
	return c
}

// bind заводит флаг и возвращает чтение его значения строкой.
func (f toolFlag) bind(c *cobra.Command) func() string {
	switch {
	case f.on != "":
		v := c.Flags().BoolP(f.name, f.short, false, f.usage)
		return func() string { return strconv.FormatBool(*v) }
	case f.max > 0:
		v := c.Flags().IntP(f.name, f.short, f.num, f.usage+" ("+strconv.Itoa(f.min)+"-"+strconv.Itoa(f.max)+")")
		return func() string { return strconv.Itoa(*v) }
	}
	usage, def := f.usage, ""
	if len(f.of) > 0 {
		names := f.names()
		usage, def = usage+": "+strings.Join(names, ", "), names[0]
		_ = c.RegisterFlagCompletionFunc(f.name, cobra.FixedCompletions(names, cobra.ShellCompDirectiveNoFileComp))
	}
	v := c.Flags().StringP(f.name, f.short, def, usage)
	return func() string { return *v }
}

// apply переводит значение флага в настройку инструмента; само значение в ошибке не повторяется.
func (f toolFlag) apply(opt map[string]string, v string, set bool) error {
	switch {
	case f.on != "":
		if set && v == "true" {
			name, value, _ := strings.Cut(f.on, "=")
			opt[name] = value
		}
		return nil
	case f.max > 0:
		if n, _ := strconv.Atoi(v); set && (n < f.min || n > f.max) {
			return ui.Errorf("--%s: число от %d до %d", f.name, f.min, f.max)
		}
		if f.num == 0 && !set {
			return nil
		}
	case len(f.of) > 0:
		i := slices.Index(f.names(), v)
		if i < 0 {
			return ui.Errorf("--%s: %s", f.name, strings.Join(f.names(), ", "))
		}
		if _, value, ok := strings.Cut(f.of[i], "="); ok {
			v = value
		}
	}
	opt[f.opt] = v
	return nil
}

// preset: настройка, когда флаг не назван.
func (f toolFlag) preset(opt map[string]string) {
	switch {
	case f.num > 0:
		opt[f.opt] = strconv.Itoa(f.num)
	case len(f.of) > 0:
		_ = f.apply(opt, f.names()[0], false)
	}
}

func (f toolFlag) names() []string {
	out := make([]string, len(f.of))
	for i, v := range f.of {
		out[i], _, _ = strings.Cut(v, "=")
	}
	return out
}
