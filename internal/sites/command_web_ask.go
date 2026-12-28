package sites

import (
	"io"
	"os"
	"strings"

	"github.com/spf13/cobra"

	"github.com/TimurTurdyev/tim/internal/oneoff"
	"github.com/TimurTurdyev/tim/internal/ui"
)

// headerFile: больше у заголовков не бывает, а вместо файла могли назвать что угодно.
const headerFile = 64 << 10

// askFlags: как спросить сайт, из ключей команды.
type askFlags struct {
	as      string
	headers []string
}

func (f *askFlags) bind(c *cobra.Command) {
	c.Flags().StringVar(&f.as, "as", "", "представиться: tim, safari, chrome или iphone")
	c.Flags().StringArrayVarP(&f.headers, "header", "H", nil, "свой заголовок \"Имя: значение\", можно несколько; @файл или @- - взять из файла или stdin")
	_ = c.RegisterFlagCompletionFunc("as", func(*cobra.Command, []string, string) ([]string, cobra.ShellCompDirective) {
		var out []string
		for _, g := range oneoff.Guises {
			out = append(out, g.ID)
		}
		return out, cobra.ShellCompDirectiveNoFileComp
	})
}

func (f *askFlags) set() bool { return f.as != "" || len(f.headers) > 0 }

func (f *askFlags) ask(host string) (oneoff.Ask, error) {
	var text []string
	for _, h := range f.headers {
		if path, ok := strings.CutPrefix(h, "@"); ok {
			part, err := readHeaders(path)
			if err != nil {
				return oneoff.Ask{}, err
			}
			h = part
		}
		text = append(text, h)
	}
	a, err := oneoff.NewAsk(host, f.as, strings.Join(text, "\n"))
	if err != nil {
		return a, ui.Errorf("%v", err)
	}
	return a, nil
}

func readHeaders(path string) (string, error) {
	in := io.Reader(os.Stdin)
	if path != "-" {
		f, err := os.Open(path)
		if err != nil {
			return "", ui.Errorf("заголовки не прочитаны: %v", err)
		}
		defer func() { _ = f.Close() }()
		in = f
	}
	data, err := io.ReadAll(io.LimitReader(in, headerFile))
	if err != nil {
		return "", ui.Errorf("заголовки не прочитаны: %v", err)
	}
	return string(data), nil
}
