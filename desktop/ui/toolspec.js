// Каталог раздела "Инструменты": чем инструменты отличаются друг от друга. Сами преобразования - в Go, пакет kit.

import { fields, steps } from "./rows.js";

/** @import { Rows } from "./rows.js" */
/** Настройка: of - выбор, on - флажок, min и max - число, hold - строка с подсказкой. flip - флажок наоборот: стоит, когда значение пустое. when - видна при таком значении другой настройки. */
/** @typedef {{ id: string, label: string, of?: [string, string][], on?: boolean, flip?: boolean, min?: number, max?: number, range?: boolean, hold?: string, def?: string, when?: [string, ...string[]], secret?: boolean }} Knob */
/** view: edit - ввод и результат, diff - два ввода над результатом, image - картинка, make - только результат.
 * secret - второе поле или настройка скрыты, пока их не попросят показать. more - второе поле: line - строка, иначе область. swap - значения mode туда и обратно. file - что принимает выбор файла. about - строка под настройками. rows - слева список, а не поле ввода. later - файл готовит программа по кнопке, настройки на показ не влияют. */
/** @typedef {{ id: string, group: number, title: string, hint: string, words: string, view: "edit" | "diff" | "image" | "make",
 *  input?: string, hold?: string, more?: string, moreHold?: string, line?: boolean, secret?: boolean, file?: string, lang?: string, about?: string, rows?: Rows, later?: boolean, knobs: Knob[],
 *  needs?: Record<string, "text" | "file" | "both">, noMore?: string[], swap?: [string, string],
 *  sample: { text?: string, more?: string, opts?: Record<string, string>, picture?: boolean, made?: boolean, rows?: Record<string, string>[] } }} Tool */

/** Название и значок. @type {[string, string][]} */
export const groups = [["Форматирование", "indent"], ["Преобразования", "swap"], ["Текст", "report"], ["Кодирование", "code"], ["Генераторы", "spark"], ["Проверки", "check"], ["Графика", "image"]];

const pictures = "image/png,image/jpeg,image/webp,image/gif,image/bmp,image/tiff";
/** @type {Knob} */
const indent = { id: "indent", label: "Отступ", of: [["2", "2 пробела"], ["4", "4 пробела"], ["tab", "Табуляция"], ["none", "В одну строку"]] };
/** @param {[string, string][]} of @returns {Knob} */
const mode = (...of) => ({ id: "mode", label: "Действие", of });

const order = '{"order":{"id":90071992547409931,"total":4310.50,"paid":true,"items":[{"sku":"A-17","name":"Чай зеленый","qty":2},{"sku":"B-04","name":"Кружка","qty":1}],"note":null}}';
const xml = '<?xml version="1.0" encoding="UTF-8"?><order id="17"><customer>Анна</customer><items><item sku="A-17" qty="2">Чай <b>зеленый</b></item></items></order>';

/** @type {Tool[]} */
export const tools = [
  { id: "json", group: 0, title: "JSON", hint: "Разложить, сжать", words: "джсон format pretty minify форматировать", view: "edit", input: "JSON", hold: "Вставь JSON", lang: "json", knobs: [indent, { id: "sort", label: "Ключи по алфавиту" }], sample: { text: order } },
  { id: "sql", group: 0, title: "SQL", hint: "Разложить по строкам", words: "запрос mysql postgres format форматировать", view: "edit", input: "Запрос", hold: "Вставь SQL. Запрос не выполняется", lang: "sql",
    knobs: [{ id: "dialect", label: "Диалект", of: [["any", "Общий"], ["postgres", "PostgreSQL"], ["mysql", "MySQL"], ["mssql", "SQL Server"]] }, { id: "words", label: "Ключевые слова", of: [["upper", "ЗАГЛАВНЫЕ"], ["lower", "строчные"], ["keep", "Как есть"]] }, indent],
    sample: { text: "select o.id, o.total, c.name from orders o left join customers c on c.id = o.customer_id where o.status in ('paid','sent') and o.total > 1000 -- только крупные\ngroup by o.id, c.name having count(*) > 1 order by o.total desc limit 20" } },
  { id: "xml", group: 0, title: "XML", hint: "Разложить по строкам", words: "икс эм эль format форматировать", view: "edit", input: "XML", hold: "Вставь XML", lang: "xml", knobs: [indent], sample: { text: xml } },

  { id: "time", group: 1, title: "Время", hint: "Unix, даты, пояса", words: "дата unix timestamp epoch ts зона часы date", view: "edit", input: "Дата или Unix-время", hold: "1797984000 или 2026-12-23 14:30", line: false,
    knobs: [{ id: "zone", label: "Пояс", of: [["", "Этого Mac"], ["UTC", "UTC"], ["Europe/Kaliningrad", "Калининград"], ["Europe/Moscow", "Москва"], ["Europe/Samara", "Самара"], ["Asia/Yekaterinburg", "Екатеринбург"], ["Asia/Omsk", "Омск"], ["Asia/Novosibirsk", "Новосибирск"], ["Asia/Irkutsk", "Иркутск"], ["Asia/Yakutsk", "Якутск"], ["Asia/Vladivostok", "Владивосток"], ["Asia/Kamchatka", "Камчатка"], ["Asia/Almaty", "Алматы"], ["Asia/Tashkent", "Ташкент"], ["Asia/Tbilisi", "Тбилиси"], ["Asia/Dubai", "Дубай"], ["Asia/Kolkata", "Дели"], ["Asia/Shanghai", "Шанхай"], ["Asia/Tokyo", "Токио"], ["Europe/London", "Лондон"], ["Europe/Berlin", "Берлин"], ["America/New_York", "Нью-Йорк"], ["America/Los_Angeles", "Лос-Анджелес"], ["Australia/Sydney", "Сидней"]] },
      { id: "unit", label: "Число - это", of: [["auto", "По длине"], ["s", "Секунды"], ["ms", "Миллисекунды"], ["us", "Микросекунды"]] }], sample: { text: "1797984000" } },
  { id: "cron", group: 1, title: "Cron", hint: "Смысл и запуски", words: "крон расписание schedule", view: "edit", input: "Выражение", hold: "*/15 9-18 * * 1-5", knobs: [{ id: "n", label: "Запусков", min: 1, max: 50, def: "10" }], sample: { text: "*/15 9-18 * * 1-5" } },
  { id: "table", group: 1, title: "Таблица из JSON", hint: "И в CSV", words: "csv excel tsv table эксель", view: "edit", input: "Массив JSON", hold: "Вставь массив объектов",
    knobs: [{ id: "show", label: "Показать", of: [["table", "Таблицу"], ["csv", "CSV"]] }, { id: "sep", label: "Разделитель", of: [[",", "Запятая"], [";", "Точка с запятой"], ["tab", "Табуляция"]] }], sample: { text: '[{"sku":"A-17","name":"Чай, зеленый","qty":2},{"sku":"B-04","name":"Кружка \\"Утро\\"","qty":1,"tags":["новое"]}]' } },
  { id: "yaml", group: 1, title: "JSON и YAML", hint: "В обе стороны", words: "ямл yml конвертер", view: "edit", input: "Документ", hold: "Вставь документ", knobs: [mode(["yaml", "JSON в YAML"], ["json", "YAML в JSON"]), { ...indent, when: ["mode", "json"] }], swap: ["yaml", "json"], sample: { text: order } },
  { id: "number", group: 1, title: "Системы счисления", hint: "2, 8, 10 и 16", words: "hex dec bin число число base шестнадцатеричное двоичное", view: "edit", input: "Число", hold: "255, 0xff, 0b1010 или -42", knobs: [{ id: "base", label: "Основание", of: [["auto", "По приставке"], ["2", "2"], ["8", "8"], ["10", "10"], ["16", "16"]] }], sample: { text: "0xDEADBEEF" } },

  { id: "diff", group: 2, title: "Сравнить тексты", hint: "Что изменилось", words: "diff сравнение разница отличия compare", view: "diff", input: "Было", hold: "Прежний текст", more: "Стало", moreHold: "Новый текст", knobs: [{ id: "space", label: "Не учитывать пробелы" }, { id: "case", label: "Не учитывать регистр" }],
    sample: { text: "server:\n  host: api.example.com\n  port: 8080\n  timeout: 30\n\ncache:\n  ttl: 600\n  store: file\n\nlog: info\nworkers: 4", more: "server:\n  host: api.example.com\n  port: 9090\n  timeout: 45\n\ncache:\n  ttl: 600\n  store: redis\n  prefix: shop\n\nlog: info" } },
  { id: "lists", group: 2, title: "Сравнить списки", hint: "Общее и лишнее", words: "список compare пересечение уникальные", view: "edit", input: "Первый список", hold: "По одному значению в строке", more: "Второй список", moreHold: "По одному значению в строке",
    knobs: [{ id: "mode", label: "Показать", of: [["both", "Есть в обоих"], ["a", "Только в первом"], ["b", "Только во втором"], ["differ", "Все отличия"], ["any", "Все без повторов"]] }, { id: "case", label: "Не учитывать регистр" }], sample: { text: "anna@example.com\nboris@example.com\nvera@example.com", more: "vera@example.com\ngleb@example.com\nanna@example.com" } },
  { id: "text", group: 2, title: "Текст", hint: "Подсчет, регистр", words: "слова символы счетчик регистр upper lower camel snake сортировка", view: "edit", input: "Текст", hold: "Вставь текст",
    knobs: [{ id: "do", label: "Сделать", of: [["none", "Только посчитать"], ["upper", "ЗАГЛАВНЫЕ"], ["lower", "строчные"], ["title", "Каждое Слово"], ["sentence", "Как в предложении"], ["camel", "camelCase"], ["pascal", "PascalCase"], ["snake", "snake_case"], ["kebab", "kebab-case"], ["const", "CONST_CASE"], ["trim", "Убрать лишние пробелы"], ["blank", "Убрать пустые строки"], ["sort", "Строки по алфавиту"], ["back", "Строки с конца"], ["unique", "Строки без повторов"]] }], sample: { text: "Номер заказа клиента\n\nДата   доставки\nНомер заказа клиента" } },
  { id: "redact", group: 2, title: "Обезличить лог", hint: "Секреты, почта, IP", words: "анонимизировать маскировать redact mask log журнал секреты ip email персональные", view: "edit", input: "Лог", hold: "Вставь лог или настройки", about: "Одинаковые значения получают одну метку",
    knobs: [{ id: "keep-secrets", label: "Секреты", flip: true }, { id: "keep-mail", label: "Почта", flip: true }, { id: "keep-ip", label: "IP-адреса", flip: true }],
    sample: { text: "2026-12-23 10:14:02 login anna@example.com from 192.0.2.17\nAuthorization: Bearer abc.def.ghi\nCookie: sid=SECRET; theme=dark\nDB_PASSWORD=\"two words\"\nconnect postgres://user:p%40ss@example.invalid/db\n{\"password\":\"abc\\\"def\",\"client\":\"2001:db8::17\"}\n2026-12-23 10:15:40 logout anna@example.com from 192.0.2.17" } },
  { id: "steps", group: 2, title: "Цепочка", hint: "Несколько шагов подряд", words: "рецепт pipeline шаги последовательность автоматизация recipe", view: "edit", input: "Текст", hold: "Вставь данные для первого шага", rows: steps(() => tools), knobs: [],
    sample: { text: "eyJ1c2VyIjoiYW5uYUBleGFtcGxlLmNvbSIsInRva2VuIjoiZGVtby0xNyIsImlwIjoiMTkyLjAuMi4xNyJ9", rows: [{ tool: "base64", mode: "off" }, { tool: "json" }, { tool: "redact" }] } },
  { id: "escape", group: 2, title: "Экранирование", hint: "Кавычки, переносы", words: "escape unescape backslash слэш", view: "edit", input: "Текст", hold: "Вставь текст", knobs: [mode(["on", "Экранировать"], ["off", "Восстановить"]), { id: "ascii", label: "Не-ASCII как \\u", when: ["mode", "on"] }], swap: ["on", "off"], sample: { text: 'Путь: C:\\temp\nСказал: "привет"\tи ушел' } },
  { id: "markdown", group: 2, title: "Markdown", hint: "Превью и HTML", words: "маркдаун md preview превью readme", view: "edit", input: "Markdown", hold: "Вставь Markdown", knobs: [{ id: "show", label: "Показать", of: [["page", "Превью"], ["html", "HTML"]] }], lang: "xml",
    sample: { text: "# Выпуск 2.4\n\nЧто нового:\n\n- **Инструменты** прямо в окне\n- [ ] документация, [черновик](https://example.com/draft)\n- [x] проверки\n\n| Раздел | Готово |\n|---|---|\n| Текст | да |\n| Графика | почти |\n\n> Данные никуда не уходят.\n\n```\nmake check\n```" } },

  { id: "base64", group: 3, title: "Base64", hint: "Текст и обратно", words: "b64 encode decode кодировать", view: "edit", input: "Текст", hold: "Вставь текст", file: "*/*", needs: { on: "both", off: "both" }, knobs: [mode(["on", "Закодировать"], ["off", "Раскодировать"]), { id: "url", label: "Для URL", when: ["mode", "on"] }], swap: ["on", "off"], sample: { text: "Привет, мир" } },
  { id: "b64image", group: 3, title: "Base64 картинки", hint: "И обратно", words: "data uri image изображение", view: "edit", input: "Base64 или data:", hold: "Вставь Base64 картинки", file: pictures, knobs: [mode(["on", "Картинка в текст"], ["off", "Текст в картинку"]), { id: "uri", label: "С приставкой data:", on: true, when: ["mode", "on"] }], needs: { on: "file", off: "both" }, sample: { picture: true } },
  { id: "jwt", group: 3, title: "JWT", hint: "Прочитать, проверить", words: "токен token bearer авторизация", view: "edit", input: "Токен", hold: "Вставь JWT", more: "Ключ для проверки подписи", moreHold: "Секрет или PEM. Без ключа токен только читается", secret: true, lang: "json",
    knobs: [mode(["read", "Прочитать"], ["make", "Собрать"]), { id: "alg", label: "Алгоритм", of: [["HS256", "HS256"], ["HS384", "HS384"], ["HS512", "HS512"], ["RS256", "RS256"], ["PS256", "PS256"], ["ES256", "ES256"], ["EdDSA", "EdDSA"]], when: ["mode", "make"] }, { id: "b64", label: "Секрет в Base64" }],
    sample: { made: true, more: "primer-sekreta-dlya-proverki-hs256" } },
  { id: "url", group: 3, title: "URL", hint: "Разобрать, кодировать", words: "ссылка encode decode query адрес percent", view: "edit", input: "Адрес или текст", hold: "Вставь адрес. Он не открывается", knobs: [mode(["parse", "Разобрать"], ["on", "Закодировать"], ["off", "Раскодировать"]), { id: "plus", label: "Плюс - это пробел", when: ["mode", "off"] }], swap: ["on", "off"], sample: { text: "https://shop.example.com:8443/search?q=%D1%87%D0%B0%D0%B9&page=2&sort=price#top" } },
  { id: "html", group: 3, title: "HTML-сущности", hint: "И обратно", words: "entities escape хтмл", view: "edit", input: "Текст", hold: "Вставь текст", knobs: [mode(["on", "Закодировать"], ["off", "Раскодировать"]), { id: "all", label: "И все не-ASCII", when: ["mode", "on"] }], swap: ["on", "off"], sample: { text: '<a href="/cart">Корзина & скидки</a>' } },
  { id: "gzip", group: 3, title: "GZIP", hint: "Сжать и распаковать", words: "gz сжатие распаковать compress", view: "edit", input: "Текст или Base64", hold: "Вставь текст", file: "*/*", knobs: [mode(["on", "Сжать"], ["off", "Распаковать"])], swap: ["on", "off"], needs: { on: "both", off: "both" }, sample: { text: "повтор повтор повтор повтор повтор повтор повтор повтор" } },
  { id: "qr", group: 3, title: "QR-код", hint: "Создать и прочитать", words: "куар qrcode", view: "edit", input: "Текст", hold: "Текст или ссылка", file: pictures, knobs: [mode(["on", "Создать"], ["off", "Прочитать с картинки"]), { id: "level", label: "Запас на помехи", of: [["M", "Обычный"], ["L", "Меньше"], ["Q", "Больше"], ["H", "Наибольший"]], when: ["mode", "on"] }, { id: "size", label: "Размер, пикселей", min: 128, max: 2048, def: "512", when: ["mode", "on"] }], needs: { on: "text", off: "file" }, sample: { text: "https://example.com/menu", opts: { mode: "on" } } },
  { id: "cert", group: 3, title: "Сертификат", hint: "PEM и DER", words: "x509 pem crt der tls ssl certificate", view: "edit", input: "PEM", hold: "-----BEGIN CERTIFICATE-----", file: ".pem,.crt,.cer,.der", knobs: [], needs: { "": "both" }, sample: { made: true } },

  { id: "hash", group: 4, title: "Хеши", hint: "MD5, SHA1, SHA256, SHA512", words: "checksum контрольная сумма md5 sha hmac crc32", view: "edit", input: "Текст", hold: "Вставь текст или выбери файл", file: "*/*", needs: { "": "both" }, knobs: [{ id: "want", label: "Сверить с", hold: "ожидаемая сумма" }, { id: "key", label: "Ключ HMAC", hold: "не нужен", secret: true }], sample: { text: "hello" } },
  { id: "password", group: 4, title: "Пароли", hint: "Случайные, из слогов", words: "pass пароль generator", view: "make", knobs: [{ id: "kind", label: "Вид", of: [["random", "Случайный"], ["human", "Из слогов"]] }, { id: "size", label: "Длина", min: 8, max: 128, def: "20", when: ["kind", "random"] }, { id: "words", label: "Слов", min: 2, max: 8, def: "4", when: ["kind", "human"] }, { id: "n", label: "Сколько", min: 1, max: 100, def: "5" }, { id: "symbols", label: "Символы", on: true, when: ["kind", "random"] }, { id: "clear", label: "Без похожих 0O1lI", when: ["kind", "random"] }], sample: {} },
  { id: "uuid", group: 4, title: "UUID", hint: "Версии 4 и 7", words: "guid идентификатор", view: "make", knobs: [{ id: "v", label: "Версия", of: [["4", "4, случайный"], ["7", "7, по времени"]] }, { id: "n", label: "Сколько", min: 1, max: 1000, def: "5" }, { id: "upper", label: "Заглавные" }, { id: "plain", label: "Без дефисов" }], sample: {} },
  { id: "lorem", group: 4, title: "Текст-заполнитель", hint: "Абзацы, слова", words: "lorem ipsum рыба", view: "make", knobs: [{ id: "lang", label: "Язык", of: [["ru", "Русский"], ["la", "Lorem ipsum"]] }, { id: "of", label: "Что", of: [["p", "Абзацы"], ["s", "Предложения"], ["w", "Слова"]] }, { id: "n", label: "Сколько", min: 1, max: 200, def: "3" }], sample: {} },

  { id: "fake", group: 4, title: "Вымышленные строки", hint: "JSON, CSV, INSERT", words: "тестовые данные генератор fake mock seed faker sql таблица фикстуры", view: "make", rows: fields, about: "Одинаковые настройки дают те же строки. Почта только на example.com, INSERT никуда не отправляется",
    knobs: [{ id: "format", label: "Формат", of: [["json", "JSON"], ["csv", "CSV"], ["sql", "SQL INSERT"]] }, { id: "rows", label: "Строк", min: 1, max: 10000, def: "10" }, { id: "seed", label: "Seed", min: 0, max: 2147483647, def: "1" }, { id: "table", label: "Таблица", hold: "users", when: ["format", "sql"] }, { id: "dialect", label: "Диалект", of: [["postgres", "PostgreSQL"], ["mysql", "MySQL"]], when: ["format", "sql"] }], sample: {} },

  { id: "jsonpath", group: 5, title: "JSONPath", hint: "Выбрать данные", words: "json path выборка query", view: "edit", input: "JSON", hold: "Вставь JSON", more: "Выражение", moreHold: "$.order.items[?@.qty > 1].name", line: true, lang: "json", knobs: [indent], sample: { text: order, more: "$.order.items[*].name" } },
  { id: "regex", group: 5, title: "Регулярное выражение", hint: "Поиск", words: "regexp регулярка regex", view: "edit", input: "Текст", hold: "Где искать", more: "Выражение", moreHold: "(?<year>\\d{4})-(\\d{2})", line: true, about: "Движок regexp2, синтаксис близок к .NET. В PHP, JavaScript и Go выражение может сработать иначе",
    knobs: [{ id: "first", label: "g - все совпадения", flip: true, def: "on" }, { id: "i", label: "i - без учета регистра" }, { id: "m", label: "m - ^ и $ в каждой строке" }, { id: "s", label: "s - точка берет и перенос" }, { id: "x", label: "x - пробелы в выражении не значат" }], sample: { text: "3hello", more: "\\d\\D{0,1}" } },
  { id: "xsd", group: 5, title: "XML по схеме", hint: "XSD 1.0", words: "schema xsd валидация validate", view: "edit", input: "XML", hold: "Документ", more: "Схема XSD", moreHold: "Схема. Внешние схемы не загружаются", knobs: [],
    sample: { text: '<order id="17">\n  <customer>Анна</customer>\n  <total>дорого</total>\n</order>', more: '<xs:schema xmlns:xs="http://www.w3.org/2001/XMLSchema">\n  <xs:element name="order">\n    <xs:complexType>\n      <xs:sequence>\n        <xs:element name="customer" type="xs:string"/>\n        <xs:element name="total" type="xs:decimal"/>\n      </xs:sequence>\n      <xs:attribute name="id" type="xs:integer" use="required"/>\n    </xs:complexType>\n  </xs:element>\n</xs:schema>' } },

  { id: "image", group: 6, title: "Сжать картинку", hint: "Формат, качество", words: "изображение конвертер png jpg jpeg webp gif compress image формат фото", view: "image", file: pictures, knobs: [{ id: "to", label: "Формат", of: [["webp", "WebP"], ["jpeg", "JPEG"], ["png", "PNG"], ["gif", "GIF"], ["bmp", "BMP"], ["tiff", "TIFF"], ["same", "Как был"]] }, { id: "quality", label: "Качество", min: 1, max: 100, def: "80", range: true, when: ["to", "webp", "jpeg", "same"] }, { id: "side", label: "Длинная сторона", hold: "как есть" }, { id: "exact", label: "Без потерь", when: ["to", "webp"] }], sample: { picture: true } },
  { id: "vision", group: 6, title: "Цветовое зрение", hint: "Дальтонизм", words: "дальтонизм color blind доступность протанопия", view: "image", file: pictures, later: true, knobs: [{ id: "kind", label: "Сохранить вариант", of: [["protan", "Протанопия"], ["deutan", "Дейтеранопия"], ["tritan", "Тританопия"], ["gray", "Ахроматопсия"]] }, { id: "to", label: "Формат", of: [["png", "PNG"], ["jpeg", "JPEG"]] }, { id: "side", label: "Размер", of: [["", "Исходный"], ["1920", "До 1920"]] }], sample: { picture: true } },
];

/** Подходит ли запрос из Cmd+K или фильтра. @param {Tool} t @param {string[]} words */
export const fits = (t, words) => words.every((w) => `${t.title} ${t.id} ${t.hint} ${t.words}`.toLowerCase().includes(w));

/** На что похожа вставка: до четырех инструментов, самый вероятный первым. @param {string} text @returns {string[]} */
export function guess(text) {
  const t = text.trim(), head = t.slice(0, 4000), one = !t.includes("\n");
  if (!t) return [];
  if (/^(Bearer\s+)?eyJ[\w-]+\.[\w-]+\.[\w-]*$/.test(t)) return ["jwt"];
  if (/^-----BEGIN (TRUSTED )?CERTIFICATE-----/m.test(head)) return ["cert"];
  if (/^data:image\//.test(t)) return ["b64image"];
  if (/^H4sI[\w+/=\s]+$/.test(head)) return ["gzip", "base64"];
  if (/^[{[]/.test(t)) return t[0] === "[" ? ["json", "table", "yaml", "jsonpath"] : ["json", "yaml", "jsonpath", "diff"];
  if (/^<(\?xml|[a-z][\w:-]*[\s>/])/i.test(t)) return /^<(!doctype|html|div|p|a|span)\b/i.test(t) ? ["html", "xml"] : ["xml", "xsd"];
  if (one && /^[a-z][a-z\d+.-]*:\/\/\S+$/i.test(t)) return ["url", "qr"];
  if (/^\s*(select|insert|update|delete|with|create|alter)\s/i.test(t)) return ["sql"];
  if (one && (/^-?\d{9,17}$/.test(t) || /^\d{4}-\d\d-\d\d([T ]\d\d:\d\d.*)?$/.test(t) || /^\d\d\.\d\d\.\d{4}( \d\d:\d\d.*)?$/.test(t))) return ["time", "number"];
  if (one && /^(@\w+|([\d*/,\-A-Za-z]+\s+){4}[\d*/,\-A-Za-z]+)$/.test(t) && /[\d*@]/.test(t)) return ["cron", "text"];
  if (one && /^-?(0x[\da-f]+|0b[01]+|0o[0-7]+|\d+)$/i.test(t)) return ["number"];
  if (/%[\dA-F]{2}/i.test(head)) return ["url", "text"];
  if (/&(#\d+|#x[\da-f]+|\w+);/i.test(head)) return ["html", "text"];
  if (/^(#{1,6} |[-*] |\d+\. |```)/m.test(head)) return ["markdown", "text", "diff"];
  if (/^[\w-]+:(\s|$)/m.test(head) && !one) return ["yaml", "diff", "text"];
  if (one && t.length >= 16 && t.length % 4 === 0 && /^[\w+/-]+={0,2}$/.test(t)) return ["base64", "text"];
  return ["text", "diff", "base64", "hash"];
}
