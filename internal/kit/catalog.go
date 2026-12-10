package kit

import (
	"maps"
	"strings"
)

// order: заказ, на котором показаны JSON, YAML и выборка.
const order = `{"order":{"id":90071992547409931,"total":4310.50,"paid":true,"items":[{"sku":"A-17","name":"Чай зеленый","qty":2},{"sku":"B-04","name":"Кружка","qty":1}],"note":null}}`

// Groups: разделы каталога по порядку.
var Groups = []string{"Форматирование", "Преобразования", "Текст", "Кодирование", "Генераторы", "Проверки", "Графика"}

// Catalog: инструменты по порядку показа. Sample - выдуманный пример, у картинок его нет.
var Catalog = []Entry{
	{ID: "json", Group: 0, Title: "JSON", Hint: "разложить или сжать", Words: "джсон format pretty minify форматировать", Sample: Request{Text: order}},
	{ID: "sql", Group: 0, Title: "SQL", Hint: "разложить запрос по строкам", Words: "запрос mysql postgres format форматировать",
		Sample: Request{Text: "select o.id, c.name from orders o left join customers c on c.id = o.customer_id where o.total > 1000 order by o.id"}},
	{ID: "xml", Group: 0, Title: "XML", Hint: "разложить по строкам", Words: "format форматировать",
		Sample: Request{Text: `<order id="17"><customer>Анна</customer><items><item sku="A-17">Чай <b>зеленый</b></item></items></order>`}},

	{ID: "time", Group: 1, Title: "Время", Hint: "Unix, даты, пояса", Words: "дата unix timestamp epoch ts зона часы date", Line: true, Sample: Request{Text: "1797984000"}},
	{ID: "cron", Group: 1, Title: "Cron", Hint: "смысл и ближайшие запуски", Words: "крон расписание schedule", Line: true, Sample: Request{Text: "*/15 9-18 * * 1-5"}},
	{ID: "table", Group: 1, Title: "Таблица из JSON", Hint: "массив JSON в CSV", Words: "csv excel tsv table эксель", Sample: Request{Text: `[{"sku":"A-17","name":"Чай, зеленый","qty":2},{"sku":"B-04","name":"Кружка \"Утро\"","qty":1,"tags":["новое"]}]`}},
	{ID: "yaml", Group: 1, Title: "JSON и YAML", Hint: "в обе стороны", Words: "ямл yml конвертер", Sample: Request{Text: order}},
	{ID: "number", Group: 1, Title: "Системы счисления", Hint: "2, 8, 10 и 16", Words: "hex dec bin число base шестнадцатеричное двоичное", Line: true, Sample: Request{Text: "0xDEADBEEF"}},

	{ID: "diff", Group: 2, Title: "Сравнить тексты", Hint: "что изменилось", Words: "разница patch конфиг отличия", More: true,
		Sample: Request{Text: "host: api.example.com\nport: 8080\nstore: file\n", More: "host: api.example.com\nport: 9090\nstore: redis\n"}},
	{ID: "lists", Group: 2, Title: "Сравнить списки", Hint: "общее и лишнее", Words: "строки пересечение дубли list", More: true,
		Sample: Request{Text: "anna@example.com\nboris@example.com\nvera@example.com\n", More: "vera@example.com\ngleb@example.com\nanna@example.com\n"}},
	{ID: "text", Group: 2, Title: "Текст", Hint: "подсчет, регистр, строки", Words: "символы слова регистр upper lower camel snake wc", Sample: Request{Text: "Номер заказа клиента\n\nДата   доставки\n"}},
	{ID: "redact", Group: 2, Title: "Обезличить лог", Hint: "скрыть секреты, почту, IP", Words: "анонимизировать маскировать redact mask log журнал секреты ip email персональные", Sample: Request{Text: "2026-12-23 10:14:02 login anna@example.com from 192.0.2.17\nAuthorization: Bearer abc.def.ghi\nCookie: sid=SECRET; theme=dark\nDB_PASSWORD=\"two words\"\nconnect postgres://user:p%40ss@example.invalid/db\n{\"password\":\"abc\\\"def\",\"client\":\"2001:db8::17\"}\n2026-12-23 10:15:40 logout anna@example.com from 192.0.2.17"}},
	{ID: "steps", Group: 2, Title: "Цепочка", Hint: "несколько шагов подряд", Words: "рецепт pipeline шаги последовательность автоматизация recipe",
		Sample: Request{Text: "eyJ1c2VyIjoiYW5uYUBleGFtcGxlLmNvbSIsInRva2VuIjoiZGVtby0xNyIsImlwIjoiMTkyLjAuMi4xNyJ9", Opt: map[string]string{"steps": stepsSample}}},
	{ID: "escape", Group: 2, Title: "Экранирование", Hint: "кавычки, переносы и обратно", Words: "escape unescape слеш кавычки", Sample: Request{Text: "Путь: C:\\temp\nСказал: \"привет\""}},
	{ID: "markdown", Group: 2, Title: "Markdown", Hint: "в HTML без сырой разметки", Words: "маркдаун md html readme", Sample: Request{Text: "# Выпуск 2.4\n\n- **Инструменты** в консоли\n- [x] проверки\n"}},

	{ID: "base64", Group: 3, Title: "Base64", Hint: "байты в текст и обратно", Words: "b64 encode decode кодировать", Sample: Request{Text: "Привет, мир"}},
	{ID: "b64image", Group: 3, Title: "Base64 картинки", Hint: "для data: и обратно", Words: "картинка data uri изображение"},
	{ID: "jwt", Group: 3, Title: "JWT", Hint: "прочитать, проверить, собрать", Words: "токен token bearer авторизация", Sample: Request{More: sampleSecret}},
	{ID: "url", Group: 3, Title: "URL", Hint: "разобрать, кодировать", Words: "ссылка encode decode query адрес percent", Line: true, Sample: Request{Text: "https://shop.example.com:8443/search?q=%D1%87%D0%B0%D0%B9&page=2#top"}},
	{ID: "html", Group: 3, Title: "HTML-сущности", Hint: "и обратно", Words: "entities escape хтмл", Sample: Request{Text: `<a href="/cart">Корзина & скидки</a>`}},
	{ID: "gzip", Group: 3, Title: "GZIP", Hint: "сжать и распаковать", Words: "gz сжатие распаковать compress"},
	{ID: "qr", Group: 3, Title: "QR-код", Hint: "создать PNG и прочитать", Words: "куар qrcode"},
	{ID: "cert", Group: 3, Title: "Сертификат", Hint: "PEM и DER без сети", Words: "x509 pem crt der tls ssl certificate"},

	{ID: "hash", Group: 4, Title: "Хеши", Hint: "MD5, SHA, CRC32, HMAC", Words: "checksum контрольная сумма md5 sha hmac crc32", Sample: Request{Text: "hello"}},
	{ID: "password", Group: 4, Title: "Пароли", Hint: "случайные и из слогов", Words: "pass пароль generator", None: true},
	{ID: "uuid", Group: 4, Title: "UUID", Hint: "версии 4 и 7", Words: "guid идентификатор", None: true},
	{ID: "lorem", Group: 4, Title: "Текст-заполнитель", Hint: "абзацы, слова", Words: "lorem ipsum рыба", None: true},
	{ID: "fake", Group: 4, Title: "Вымышленные строки", Hint: "JSON, CSV, INSERT", Words: "тестовые данные генератор fake mock seed faker sql таблица фикстуры", None: true},

	{ID: "jsonpath", Group: 5, Title: "JSONPath", Hint: "выбрать данные из JSON", Words: "json path выборка query jq", Sample: Request{Text: order, More: "$.order.items[*].name"}},
	{ID: "regex", Group: 5, Title: "Регулярное выражение", Hint: "совпадения и группы", Words: "regexp регулярка regex grep", Sample: Request{Text: "Заказ 17 от 2026-12-23\nЗаказ 18 от 2026-12-24", More: `(?<year>\d{4})-(\d{2})-(\d{2})`}},
	{ID: "xsd", Group: 5, Title: "XML по схеме", Hint: "проверка по XSD 1.0", Words: "schema xsd валидация validate", More: true},

	{ID: "image", Group: 6, Title: "Сжать картинку", Hint: "формат, качество, размер", Words: "изображение фото webp jpeg png convert сжатие"},
	{ID: "vision", Group: 6, Title: "Цветовое зрение", Hint: "как видят с дальтонизмом", Words: "дальтонизм протанопия цвета доступность"},
}

// Entry: инструмент в каталоге. More - нужен второй вход, Line - хватает одной строки, None - ввода нет.
type Entry struct {
	ID, Title, Hint, Words string
	Group                  int
	More, Line, None       bool
	Sample                 Request
}

// Matches: все слова запроса есть в описании.
func (e Entry) Matches(query string) bool {
	text := strings.ToLower(e.ID + " " + e.Title + " " + e.Hint + " " + e.Words + " " + Groups[e.Group])
	for _, w := range strings.Fields(strings.ToLower(query)) {
		if !strings.Contains(text, w) {
			return false
		}
	}
	return true
}

// Example: готовый пример; токен и сертификат собираются на месте, чтобы сроки были живыми.
func (e Entry) Example() (Request, bool) {
	q := e.Sample
	q.Opt = maps.Clone(q.Opt)
	q.Tool = e.ID
	if e.ID == "jwt" || e.ID == "cert" {
		text, err := Sample(e.ID)
		if err != nil {
			return Request{}, false
		}
		q.Text = text
	}
	return q, e.None || q.Text != ""
}

// Find: инструмент по имени.
func Find(id string) (Entry, bool) {
	for _, e := range Catalog {
		if e.ID == id {
			return e, true
		}
	}
	return Entry{}, false
}
