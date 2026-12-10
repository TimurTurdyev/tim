package tools

import (
	"encoding/json"
	"errors"
	"slices"
	"strconv"
	"strings"

	"github.com/spf13/cobra"

	"github.com/TimurTurdyev/tim/internal/app"
	"github.com/TimurTurdyev/tim/internal/kit"
	"github.com/TimurTurdyev/tim/internal/runner"
	"github.com/TimurTurdyev/tim/internal/shellq"
	"github.com/TimurTurdyev/tim/internal/stepbook"
	"github.com/TimurTurdyev/tim/internal/ui"
	"github.com/TimurTurdyev/tim/internal/view"
)

// stepsFlags: откуда взять шаги и что с ними сделать.
type stepsFlags struct {
	list         []string
	recipe, save string
	rev          string
	replace      bool
	until        int
}

func (s *stepsFlags) bind(c *cobra.Command) {
	f := c.Flags()
	f.StringArrayVar(&s.list, "step", nil, `шаг, например "base64 decode"; флаг повторяется, порядок важен`)
	f.StringVar(&s.recipe, "recipe", "", "взять шаги из сохраненного рецепта")
	f.StringVar(&s.save, "save", "", "сохранить шаги рецептом с этим именем и ничего не выполнять")
	f.BoolVar(&s.replace, "replace", false, "с --save: заменить рецепт, который уже есть; нужна --rev")
	f.StringVar(&s.rev, "rev", "", "с --replace: какую версию заменить, ее печатает recipes show")
	f.IntVar(&s.until, "until", 0, "остановиться после шага с этим номером и показать его результат")
	_ = c.RegisterFlagCompletionFunc("recipe", func(*cobra.Command, []string, string) ([]string, cobra.ShellCompDirective) {
		return recipeNames(), cobra.ShellCompDirectiveNoFileComp
	})
}

func recipeNames() []string {
	list, _ := stepbook.List()
	names := make([]string, len(list))
	for i, r := range list {
		names[i] = r.Name
	}
	return names
}

// steps: шаги из флагов или рецепта.
func (s *stepsFlags) steps() ([]kit.Step, error) {
	if (s.recipe != "") == (len(s.list) > 0) {
		return nil, errors.New("шаги - флагами --step или одним рецептом --recipe")
	}
	if s.recipe != "" {
		r, err := stepbook.Find(s.recipe)
		if err == nil && r.Broken != "" {
			err = errors.New(r.Broken)
		}
		return r.Steps, err
	}
	var out []kit.Step
	for i, words := range s.list {
		step, err := parseStep(words)
		if err != nil {
			return nil, ui.Errorf("шаг %d: %s", i+1, err)
		}
		out = append(out, step)
	}
	return kit.CheckSteps(out)
}

// use готовит задание: шаги, предел и правила для крайних переносов строки, как у крайних инструментов.
func (s *stepsFlags) use(j *job) error {
	if s.replace || s.rev != "" {
		return errors.New("--replace и --rev нужны только вместе с --save")
	}
	steps, err := s.steps()
	if err != nil {
		return err
	}
	last := len(steps)
	if s.until != 0 {
		if s.until < 1 || s.until > last {
			return ui.Errorf("--until: число от 1 до %d", last)
		}
		last = s.until
		j.opt["until"] = strconv.Itoa(last)
	}
	data, err := json.Marshal(steps)
	if err != nil {
		return err
	}
	j.opt["steps"] = string(data)
	j.exactIn, j.exactOut = toolSpecs[steps[0].Tool].exact, toolSpecs[steps[last-1].Tool].exact
	return nil
}

func (s *stepsFlags) store(args []string) error {
	if len(args) > 0 || s.until != 0 {
		return errors.New("--save только сохраняет шаги: файл и --until здесь не нужны")
	}
	steps, err := s.steps()
	if err != nil {
		return err
	}
	name := shellq.Quote(strings.TrimSpace(s.save))
	done := "Сохранено"
	if !s.replace && s.rev != "" {
		return errors.New("--rev работает вместе с --replace")
	}
	if s.replace {
		if s.rev == "" {
			return errors.New("--replace заменяет только ту версию, которую ты видел: добавь --rev. Готовая команда: tim tool recipes show " + name)
		}
		done = "Заменено"
	}
	if runner.DryRun {
		if err := stepbook.Check(s.save, s.rev); err != nil {
			return err
		}
		ui.Aside(ui.Dim, "Рецепт был бы записан: "+stepsLine(steps))
		return nil
	}
	if _, err = stepbook.Save(s.save, steps, s.rev); errors.Is(err, stepbook.ErrBusy) {
		return errors.New("рецепт с таким именем уже есть. Посмотреть и заменить: tim tool recipes show " + name)
	}
	if err != nil {
		return err
	}
	ui.Aside(ui.Dim, done+". Выполнить: tim tool steps --recipe "+name+" файл")
	return nil
}

// parseStep: "инструмент настройка настройка=значение", имена - как у флагов самого инструмента.
func parseStep(words string) (kit.Step, error) {
	list := strings.Fields(words)
	if len(list) == 0 || !kit.CanStep(list[0]) {
		return kit.Step{}, errors.New("такого действия нет. Все действия: tim tool steps --help")
	}
	s := kit.Step{Tool: list[0], Opt: map[string]string{}}
	for _, w := range list[1:] {
		key, v, ok := stepWord(s.Tool, w)
		if !ok {
			return s, ui.Errorf("настройка не подошла. Для %s есть: %s", s.Tool, strings.Join(stepHints(s.Tool), ", "))
		}
		if _, was := s.Opt[key]; was {
			return s, errors.New("одно и то же сказано дважды")
		}
		s.Opt[key] = v
	}
	if s.Tool == "yaml" && s.Opt["mode"] == "" {
		s.Opt["mode"] = "yaml"
	}
	if twoWay(s.Tool) && s.Opt["mode"] == "" {
		return s, errors.New("добавь decode или encode")
	}
	return s, nil
}

func twoWay(tool string) bool {
	return kit.CanStep(tool) && slices.ContainsFunc(toolSpecs[tool].flags, func(f toolFlag) bool { return f.name == "decode" })
}

func stepWord(tool, w string) (key, v string, ok bool) {
	name, value, given := strings.Cut(w, "=")
	if name == "encode" && !given && twoWay(tool) {
		return "mode", "on", true
	}
	for _, f := range toolSpecs[tool].flags {
		if f.name != name || given == (f.on != "") {
			continue
		}
		if f.on != "" {
			key, v, _ = strings.Cut(f.on, "=")
			return key, v, true
		}
		if i := slices.Index(f.names(), value); i >= 0 {
			if _, mapped, ok := strings.Cut(f.of[i], "="); ok {
				value = mapped
			}
			return f.opt, value, value != "none" || tool != "text"
		}
	}
	return "", "", false
}

func stepHints(tool string) []string {
	var out []string
	if twoWay(tool) {
		out = append(out, "encode")
	}
	for _, f := range toolSpecs[tool].flags {
		switch {
		case f.on != "" && f.name != "encode":
			out = append(out, f.name)
		case len(f.of) > 0:
			names := f.names()
			if tool == "text" {
				names = names[1:] // none только считает символы
			}
			out = append(out, f.name+"="+strings.Join(names, "|"))
		}
	}
	return out
}

// stepWords: шаг теми же словами, какими его пишут в --step.
func stepWords(s kit.Step) string {
	words := []string{s.Tool}
	for _, w := range stepHints(s.Tool) {
		name, values, _ := strings.Cut(w, "=")
		for _, v := range strings.Split(values, "|") {
			word := name
			if v != "" {
				word += "=" + v
			}
			if key, value, ok := stepWord(s.Tool, word); ok && s.Opt[key] == value {
				words = append(words, word)
			}
		}
	}
	return strings.Join(words, " ")
}

func stepsLine(steps []kit.Step) string {
	out := make([]string, len(steps))
	for i, s := range steps {
		out[i] = stepWords(s)
	}
	return strings.Join(out, " -> ")
}

func stepsLong() string {
	var b strings.Builder
	b.WriteString(`Результат каждого шага идет на вход следующему, перенос строки между ними не добавляется.
При ошибке цепочка останавливается и называет номер шага, без самих данных.
Рецепт хранит только имена шагов и настройки из этого списка: ни данных, ни ключей, ни путей. Он виден и в окне tim.
Пределы: 12 шагов, 2 МБ между шагами, 32 МБ результатов вместе, 30 секунд (в окне 5) на всю цепочку.

Действия:`)
	for _, e := range kit.Catalog {
		if kit.CanStep(e.ID) {
			b.WriteString("\n  " + strings.TrimSpace(ui.Pad(e.ID, 8)+strings.Join(stepHints(e.ID), ", ")))
		}
	}
	return b.String()
}

func recipesCommand() *cobra.Command {
	c := app.WithJSON(&cobra.Command{
		Use:   "recipes",
		Short: "Сохраненные цепочки: список, шаги, удаление",
		Long:  "Рецепты общие у терминала и окна. Файл tool-recipes.json лежит рядом с config.toml, поэтому TIM_CONFIG и\nXDG_CONFIG_HOME меняют и его место: окно, открытое из Finder, этих переменных не видит.",
		Example: `tim tool recipes
tim tool recipes show 'Разбор ответа'
tim tool steps --recipe 'Разбор ответа' answer.txt`,
		Args: cobra.NoArgs,
		RunE: func(*cobra.Command, []string) error { return showRecipes() },
	})
	c.AddCommand(app.WithJSON(&cobra.Command{
		Use: "show <имя>", Short: "Шаги рецепта, по одному в строке", Args: oneName, ValidArgsFunction: completeRecipe,
		RunE: func(_ *cobra.Command, args []string) error {
			r, err := stepbook.Find(args[0])
			if err != nil {
				return err
			}
			if view.AsJSON {
				return recipesJSON([]stepbook.Recipe{r})
			}
			if r.Broken != "" {
				return errors.New(r.Broken)
			}
			line := "tim tool steps"
			for _, s := range r.Steps {
				ui.Println(stepWords(s))
				line += " --step " + shellq.Quote(stepWords(s))
			}
			ui.Aside(ui.Dim, "Изменить: "+line+" --save "+shellq.Quote(r.Name)+" --replace --rev "+shellq.Quote(r.Rev))
			return nil
		},
	}))
	c.AddCommand(&cobra.Command{
		Use: "rm <имя>", Short: "Удалить рецепт", Args: oneName, ValidArgsFunction: completeRecipe,
		RunE: func(_ *cobra.Command, args []string) error {
			r, err := stepbook.Find(args[0])
			if err != nil {
				return err
			}
			if !runner.Confirm("Удалить рецепт " + r.Name + "?") {
				return nil
			}
			if runner.DryRun {
				ui.Aside(ui.Dim, "Рецепт был бы удален")
				return nil
			}
			if err := stepbook.Delete(r.Name, r.Rev); err != nil {
				return err
			}
			ui.Aside(ui.Dim, "Удалено")
			return nil
		},
	})
	return c
}

func oneName(_ *cobra.Command, args []string) error {
	if len(args) != 1 {
		return errors.New("нужно одно имя рецепта, с пробелами - в кавычках")
	}
	return nil
}

func completeRecipe(*cobra.Command, []string, string) ([]string, cobra.ShellCompDirective) {
	return recipeNames(), cobra.ShellCompDirectiveNoFileComp
}

func showRecipes() error {
	list, err := stepbook.List()
	if err != nil {
		return err
	}
	if view.AsJSON {
		return recipesJSON(append([]stepbook.Recipe{}, list...))
	}
	if len(list) == 0 {
		ui.Aside(ui.Dim, "Рецептов нет. Сохранить: tim tool steps --step 'base64 decode' --step json --save имя")
		return nil
	}
	width := 0
	for _, r := range list {
		width = max(width, ui.Width(r.Name))
	}
	for _, r := range list {
		what := stepsLine(r.Steps)
		if r.Broken != "" {
			what = r.Broken
		}
		ui.Println(ui.Pad(r.Name, width+2) + ui.Dim(what))
	}
	return nil
}

func recipesJSON(list []stepbook.Recipe) error {
	b, err := json.MarshalIndent(struct {
		Schema  string            `json:"schema"`
		Recipes []stepbook.Recipe `json:"recipes"`
	}{"tim.tool-recipes/1", list}, "", "  ")
	if err == nil {
		ui.Println(string(b))
	}
	return err
}
