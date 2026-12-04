// Package tools: мелкие утилиты разработчика - числа, base64, JWT, время, UUID, хеши, JSON, URL,
// QR, пароли, cron.
package tools

import (
	"strconv"

	"github.com/spf13/cobra"

	"github.com/TimurTurdyev/tim/internal/app"
	"github.com/TimurTurdyev/tim/internal/ui"
)

// Commands: команды раздела.
func Commands() []*cobra.Command {
	return []*cobra.Command{
		hexCommand(), decCommand(), b64Command(), jwtCommand(), tsCommand(), uuidCommand(),
		hashCommand(), jsonCommand(), qrCommand(), urlCommand(), passCommand(), cronCommand(),
		toolCommand(),
	}
}

func hexCommand() *cobra.Command {
	return &cobra.Command{
		Use:   "hex <число...>",
		Short: "Десятичное в шестнадцатеричное (и двоичное до 16 бит)",
		RunE:  func(cmd *cobra.Command, args []string) error { return printHex(args) },
	}
}

func decCommand() *cobra.Command {
	return &cobra.Command{
		Use:   "dec <число...>",
		Short: "Шестнадцатеричное (или 0b, 0o) в десятичное",
		RunE:  func(cmd *cobra.Command, args []string) error { return printDec(args) },
	}
}

func b64Command() *cobra.Command {
	var decode, urlSafe bool
	c := &cobra.Command{
		Use:   "b64 [-d] [--url] <текст>",
		Short: "base64: кодировать или с -d раскодировать (std и url сам)",
		RunE:  func(cmd *cobra.Command, args []string) error { return base64Text(args, decode, urlSafe) },
	}
	c.Flags().BoolVarP(&decode, "decode", "d", false, "раскодировать")
	c.Flags().BoolVar(&urlSafe, "url", false, "url-safe алфавит без паддинга")
	return c
}

func jwtCommand() *cobra.Command {
	return app.WithJSON(&cobra.Command{
		Use:   "jwt <токен>",
		Short: "Раскодировать JWT: header, payload, сроки (подпись не проверяется)",
		RunE:  func(cmd *cobra.Command, args []string) error { return printJWT(args) },
	})
}

func tsCommand() *cobra.Command {
	var zone string
	c := app.WithJSON(&cobra.Command{
		Use:   "ts [epoch|дата]",
		Short: "Время: epoch <-> дата; без аргумента сейчас",
		RunE:  func(cmd *cobra.Command, args []string) error { return printTime(args, zone) },
	})
	c.Flags().StringVar(&zone, "tz", "", "часовой пояс, например Europe/Moscow")
	return c
}

func uuidCommand() *cobra.Command {
	var v7 bool
	var count int
	c := &cobra.Command{
		Use:   "uuid [-7] [-n N]",
		Short: "Сгенерировать UUID v4 или v7",
		Args:  cobra.NoArgs,
		Run:   func(cmd *cobra.Command, args []string) { printUUIDs(count, v7) },
	}
	c.Flags().BoolVarP(&v7, "v7", "7", false, "UUID v7 (упорядочен по времени)")
	c.Flags().IntVarP(&count, "count", "n", 1, "сколько штук")
	return c
}

func hashCommand() *cobra.Command {
	var file string
	c := &cobra.Command{
		Use:       "hash [md5|sha1|sha256|sha512|crc32] [текст] [-f файл]",
		Short:     "Хеш текста, файла или stdin (по умолчанию sha256)",
		ValidArgs: hashNames,
		RunE:      func(cmd *cobra.Command, args []string) error { return printHash(args, file) },
	}
	c.Flags().StringVarP(&file, "file", "f", "", "файл")
	return c
}

func jsonCommand() *cobra.Command {
	var compact bool
	c := &cobra.Command{
		Use:   "json [-c]",
		Short: "JSON из stdin: красиво или с -c в одну строку",
		Args:  cobra.NoArgs,
		RunE:  func(cmd *cobra.Command, args []string) error { return formatJSON(compact) },
	}
	c.Flags().BoolVarP(&compact, "compact", "c", false, "в одну строку")
	return c
}

func qrCommand() *cobra.Command {
	var invert bool
	c := &cobra.Command{
		Use:   "qr <текст>",
		Short: "QR-код в терминале: ссылку или пароль от Wi-Fi на телефон",
		RunE:  func(cmd *cobra.Command, args []string) error { return printQR(args, invert) },
	}
	c.Flags().BoolVar(&invert, "invert", false, "для светлой темы терминала")
	return c
}

func urlCommand() *cobra.Command {
	var path bool
	encode := &cobra.Command{
		Use:   "encode <текст> [--path]",
		Short: "Экранировать для query (или --path для сегмента пути)",
		RunE:  func(cmd *cobra.Command, args []string) error { return urlEncode(args, path) },
	}
	encode.Flags().BoolVar(&path, "path", false, "как сегмент пути")
	decode := &cobra.Command{
		Use:   "decode <текст>",
		Short: "Раскодировать %XX и + в пробел",
		RunE:  func(cmd *cobra.Command, args []string) error { return urlDecode(args) },
	}
	parse := app.WithJSON(&cobra.Command{
		Use:   "parse <url>",
		Short: "Разобрать URL: схема, хост, порт, путь, параметры, фрагмент",
		RunE:  func(cmd *cobra.Command, args []string) error { return urlParse(args) },
	})
	// С адресом без подкоманды - разбор: самое частое, зачем зовут tim url.
	c := app.WithJSON(&cobra.Command{Use: "url [адрес]", Short: "URL: разобрать, закодировать, раскодировать", Args: cobra.ArbitraryArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) == 0 {
				return cmd.Help()
			}
			return urlParse(args)
		}})
	c.AddCommand(encode, decode, parse)
	return c
}

func passCommand() *cobra.Command {
	var o passOptions
	c := &cobra.Command{
		Use:   "pass [длина] [-n 1] [--no-symbols] [--no-ambiguous] [--human [--short|--strong] [--sep -]] [--copy]",
		Short: "Сгенерировать пароль (криптослучайный, все классы символов); длина по умолчанию 20",
		Long: `Криптослучайный пароль: все классы символов, длина по умолчанию 20.
--human - пароль, который читается вслух и набирается без Shift на символах: слова из случайных слогов
(согласная и гласная) через дефис и две цифры, Kobira-tesuno-mapive-42, около 63 бит. Таких слов нет
в словарях перебора. --short - два слова (~44 бита, для сайтов с ограничением попыток входа),
--strong - четыре (~81 бит, для менеджера паролей и FileVault). Где символы запрещены - --sep "":
KobiraTesunoMapive42.`,
		Args: cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			o.human = o.human || o.short || o.strong || cmd.Flags().Changed("sep")
			if o.short && o.strong {
				return ui.Errorf("--short и --strong - разные длины, по одной за раз")
			}
			if o.human && (len(args) == 1 || o.noSymbols || o.noAmbiguous) {
				return ui.Errorf("у --human длина - --short или --strong, символов и похожих букв в нём нет")
			}
			if len(args) == 1 {
				n, err := strconv.Atoi(args[0])
				if err != nil || n < 4 {
					return ui.Errorf("длина - число от 4: tim pass 32")
				}
				o.length = n
			}
			return printPasswords(o)
		},
	}
	c.Flags().IntVarP(&o.count, "count", "n", 1, "сколько паролей")
	c.Flags().IntVar(&o.length, "length", 20, "")
	_ = c.Flags().MarkHidden("length")
	c.Flags().BoolVar(&o.noSymbols, "no-symbols", false, "только буквы и цифры")
	c.Flags().BoolVar(&o.noAmbiguous, "no-ambiguous", false, "без похожих 0 O o 1 l I")
	c.Flags().BoolVar(&o.human, "human", false, "читается вслух: слова из слогов через дефис и две цифры")
	c.Flags().BoolVar(&o.short, "short", false, "человеческий покороче: два слова, ~44 бита")
	c.Flags().BoolVar(&o.strong, "strong", false, "человеческий посильнее: четыре слова, ~81 бит")
	c.Flags().StringVar(&o.sep, "sep", "-", "разделитель слов у --human; пусто - слова с заглавной")
	c.Flags().BoolVar(&o.copy, "copy", false, "сразу в буфер обмена (его история тоже запомнит пароль)")
	return c
}

func cronCommand() *cobra.Command {
	var runs int
	c := &cobra.Command{
		Use:   `cron ["<выражение>"] [-n 5]`,
		Short: "Что значит cron-выражение и когда ближайшие запуски; без выражения - как его писать",
		Args:  cobra.ArbitraryArgs,
		RunE:  func(cmd *cobra.Command, args []string) error { return printCron(args, runs) },
	}
	c.Flags().IntVarP(&runs, "runs", "n", 5, "сколько ближайших запусков")
	return c
}
