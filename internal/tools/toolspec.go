package tools

import "github.com/TimurTurdyev/tim/internal/kit"

var indentFlag = toolFlag{name: "indent", opt: "indent", usage: "отступ", of: []string{"2", "4", "tab", "none"}}

// toolSpecs: чем команды отличаются друг от друга. Сами преобразования - в пакете kit.
var toolSpecs = map[string]toolSpec{
	"json": {flags: []toolFlag{indentFlag, {name: "sort", on: "sort=on", usage: "ключи по алфавиту"}},
		example: "tim tool json answer.json\ncurl -s localhost:8080/health | tim tool json --indent none"},
	"sql": {flags: []toolFlag{{name: "dialect", opt: "dialect", usage: "диалект", of: []string{"any", "postgres", "mysql", "mssql"}},
		{name: "words", opt: "words", usage: "ключевые слова", of: []string{"upper", "lower", "keep"}}, indentFlag},
		long: "Запрос только раскладывается, он никуда не отправляется.", example: "tim tool sql query.sql --dialect postgres"},
	"xml": {flags: []toolFlag{indentFlag}, long: "Внешние файлы и сущности из документа не читаются.", example: "tim tool xml feed.xml"},

	"time": {facts: true, flags: []toolFlag{{name: "zone", opt: "zone", usage: "пояс, например Europe/Moscow; без него - этой машины"},
		{name: "unit", opt: "unit", usage: "что за число", of: []string{"auto", "s", "ms", "us"}}},
		example: "echo 1797984000 | tim tool time --zone UTC\ndate +%s | tim tool time --json"},
	"cron": {facts: true, flags: []toolFlag{{name: "count", short: "n", opt: "n", usage: "сколько запусков", num: 5, min: 1, max: 50}},
		example: "echo '*/15 9-18 * * 1-5' | tim tool cron -n 3"},
	"table": {fixed: map[string]string{"show": "csv"}, flags: []toolFlag{{name: "sep", opt: "sep", usage: "разделитель", of: []string{"comma=,", "semicolon=;", "tab"}}},
		long: `Колонки идут в том порядке, в каком ключи встретились. null и пропущенный ключ - пустая ячейка,
вложенное значение - JSON в ячейке. Простые значения попадают в колонку "значение", вложенные массивы -
в "колонка 1", "колонка 2". Пустой массив - ошибка: столбцов у него нет.`,
		example: "tim tool jsonpath '$.items[*]' data.json | tim tool table\ntim tool table rows.json --sep semicolon --out rows.csv"},
	"yaml": {flags: []toolFlag{{name: "to", opt: "mode", usage: "во что перевести", of: []string{"yaml", "json"}}, indentFlag},
		long: "По умолчанию JSON в YAML. Отступ действует на JSON.", example: "tim tool yaml config.json\ntim tool yaml --to json compose.yml | tim tool jsonpath '$.services'"},
	"number": {facts: true, flags: []toolFlag{{name: "base", opt: "base", usage: "основание", of: []string{"auto", "2", "8", "10", "16"}}},
		example: "echo 0xff | tim tool number"},

	"diff": {flags: []toolFlag{{name: "ignore-space", on: "space=on", usage: "не учитывать пробелы"}, {name: "ignore-case", on: "case=on", usage: "не учитывать регистр"}},
		long:    "Сначала прежний текст, потом новый. Вместо одного из файлов может быть - (stdin); один файл сравнивается со stdin.",
		example: "tim tool diff nginx.old nginx.conf\nssh web cat app.conf | tim tool diff app.conf --exit-code"},
	"lists": {flags: []toolFlag{{name: "show", opt: "mode", usage: "что показать", of: []string{"both", "first=a", "second=b", "differ", "all=any"}}, {name: "ignore-case", on: "case=on", usage: "не учитывать регистр"}},
		long: "По одному значению в строке.", example: "tim tool lists old.txt new.txt --show second"},
	"text": {flags: []toolFlag{{name: "do", opt: "do", usage: "что сделать; none - посчитать", of: []string{"none", "upper", "lower", "title", "sentence", "camel", "pascal", "snake", "kebab", "const", "trim", "blank", "sort", "back", "unique"}}},
		example: "tim tool text notes.txt\ntim tool text --do unique hosts.txt"},
	"redact": {flags: []toolFlag{{name: "keep-secrets", on: "keep-secrets=on", usage: "не трогать секреты"}, {name: "keep-mail", on: "keep-mail=on", usage: "не трогать почту"}, {name: "keep-ip", on: "keep-ip=on", usage: "не трогать IP-адреса"}},
		long: `Вместо найденного ставятся метки [SECRET-1], [EMAIL-1], [IP-1]: одинаковые значения за один запуск получают
одну метку, разные - разные. Скрываются заголовки Authorization и Cookie целиком, пароли, токены и ключи по имени поля
в JSON, YAML, env, XML, адресах и флагах команд, ключи PEM, известные виды токенов.
Полной защиты нет: секрет без имени или в незнакомом виде останется. Просмотри результат перед отправкой.`,
		example: "tim tool redact app.log --out clean.log\nkubectl logs web | tim tool redact --keep-ip"},
	"steps": {example: "tim tool steps --step 'base64 decode' --step json answer.txt\ntim tool steps --step 'base64 decode' --step json --step redact --save 'Разбор ответа'\ntim tool steps --recipe 'Разбор ответа' --until 1 answer.txt"},
	"escape": {exact: true, flags: []toolFlag{{name: "decode", short: "d", on: "mode=off", usage: "восстановить"}, {name: "ascii", on: "ascii=on", usage: "не-ASCII как \\uXXXX"}},
		example: "tim tool escape message.txt\ntim tool escape message.txt | tim tool escape -d"},
	"markdown": {fixed: map[string]string{"show": "html"}, long: "Сырая разметка HTML внутри Markdown пропускается.", example: "tim tool markdown README.md --out readme.html"},

	"base64": {raw: true, exact: true, flags: []toolFlag{{name: "decode", short: "d", on: "mode=off", usage: "раскодировать"}, {name: "url", on: "url=on", usage: "алфавит для URL, без ="}},
		long: "Кодируются все байты, и перенос строки в конце тоже. Кодировать можно до 12 МБ, иначе обратно не прочитать.", example: "printf %s 'текст' | tim tool base64\ntim tool base64 -d data.b64 --out data.bin"},
	"b64image": {raw: true, exact: true, fixed: map[string]string{"uri": "on"}, flags: []toolFlag{{name: "decode", short: "d", on: "mode=off", usage: "из текста в картинку"}, {name: "plain", on: "uri=", usage: "без приставки data:"}},
		example: "tim tool b64image logo.png > logo.txt\ntim tool b64image -d logo.txt --out copy.png"},
	"jwt": {key: true, flags: []toolFlag{{name: "sign", on: "mode=make", usage: "собрать токен из JSON"}, {name: "alg", opt: "alg", usage: "алгоритм для --sign", of: []string{"HS256", "HS384", "HS512", "RS256", "PS256", "ES256", "EdDSA"}},
		{name: "key-base64", on: "b64=on", usage: "секрет записан в Base64"}},
		long: `Без ключа токен только читается, подпись не проверяется. С ключом неверная подпись - ошибка, и содержимое
не выводится. Ключи по ссылкам из токена не загружаются. Сроки показываются, но на код не влияют.`,
		example: "tim tool jwt token.txt\ntim tool jwt --key-file public.pem < token.txt\ntim tool jwt --sign --ask-key claims.json"},
	"url": {exact: true, flags: []toolFlag{{name: "encode", on: "mode=on", usage: "закодировать"}, {name: "decode", short: "d", on: "mode=off", usage: "раскодировать"}, {name: "plus", on: "plus=on", usage: "плюс - это пробел, для --decode"}},
		long: "Без флагов адрес разбирается на части. Он никуда не открывается.", example: "printf %s 'чай и кофе' | tim tool url --encode\ntim tool url < link.txt"},
	"html": {exact: true, flags: []toolFlag{{name: "decode", short: "d", on: "mode=off", usage: "раскодировать"}, {name: "all", on: "all=on", usage: "и все не-ASCII"}},
		example: "tim tool html snippet.html"},
	"gzip": {raw: true, exact: true, data: true, flags: []toolFlag{{name: "decode", short: "d", on: "mode=off", usage: "распаковать"}},
		long: "На входе и выходе сами байты, не Base64.", example: "tim tool gzip dump.json > dump.json.gz\ntim tool gzip -d access.log.gz | tail"},
	"qr": {exact: true, flags: []toolFlag{{name: "decode", short: "d", on: "mode=off", usage: "прочитать с картинки"}, {name: "level", opt: "level", usage: "запас на помехи", of: []string{"M", "L", "Q", "H"}}, {name: "size", opt: "size", usage: "размер в пикселях", num: 512, min: 128, max: 2048}},
		long: "Показать код прямо в терминале: tim qr.", example: "printf %s 'https://example.com' | tim tool qr --out menu.png\ntim tool qr -d photo.jpg"},
	"cert": {raw: true, facts: true, long: "Доверие и отзыв не проверяются: для этого нужна сеть.", example: "tim tool cert /etc/ssl/site.pem\ntim tool cert --json fullchain.pem"},

	"hash": {raw: true, facts: true, key: true, flags: []toolFlag{{name: "algo", opt: "algo", usage: "только эта сумма", of: []string{"all", "md5", "sha1", "sha256", "sha512", "crc32"}}, {name: "check", opt: "want", usage: "сверить с этой суммой: код 1, если не сошлась"}},
		long: "С ключом считается HMAC.", example: "tim tool hash release.tar.gz --algo sha256\ntim tool hash body.json --key-file secret.txt --algo sha256"},
	"password": {fixed: map[string]string{"symbols": "on"}, flags: []toolFlag{{name: "count", short: "n", opt: "n", usage: "сколько", num: 1, min: 1, max: 100}, {name: "length", opt: "size", usage: "длина", num: 20, min: 8, max: 128},
		{name: "human", on: "kind=human", usage: "из слогов, читается вслух"}, {name: "words", opt: "words", usage: "слов у --human", num: 4, min: 2, max: 8}, {name: "no-symbols", on: "symbols=", usage: "только буквы и цифры"}, {name: "clear", on: "clear=on", usage: "без похожих 0O1lI"}},
		example: "tim tool password --length 32\ntim tool password --human -n 3"},
	"uuid": {flags: []toolFlag{{name: "count", short: "n", opt: "n", usage: "сколько", num: 1, min: 1, max: 1000}, {name: "v7", short: "7", on: "v=7", usage: "версия 7, по времени"}, {name: "upper", on: "upper=on", usage: "заглавные"}, {name: "plain", on: "plain=on", usage: "без дефисов"}},
		example: "tim tool uuid -7 -n 3"},
	"lorem": {flags: []toolFlag{{name: "lang", opt: "lang", usage: "язык", of: []string{"ru", "la"}}, {name: "of", opt: "of", usage: "что", of: []string{"paragraphs=p", "sentences=s", "words=w"}}, {name: "count", short: "n", opt: "n", usage: "сколько", num: 3, min: 1, max: 200}},
		example: "tim tool lorem --of words -n 20"},
	"fake": {exact: true, flags: []toolFlag{{name: "fields", opt: "fields", usage: "поля по порядку, \"имя:вид, имя:вид\""}, {name: "rows", short: "n", opt: "rows", usage: "сколько строк", num: 10, min: 1, max: 10000},
		{name: "seed", opt: "seed", usage: "одинаковый seed дает те же строки", num: 1, min: 0, max: 1<<31 - 1}, {name: "format", opt: "format", usage: "формат", of: []string{"json", "csv", "sql"}},
		{name: "table", opt: "table", usage: "таблица для --format sql, без него users"}, {name: "dialect", opt: "dialect", usage: "кавычки у имен для --format sql", of: []string{"postgres", "mysql"}}},
		long: `Виды полей: id (номер строки), name, email (только на example.com), date (2020-2025), number (1-10000), bool, uuid.
Полей до 32, имена из букв, цифр и _. Порядок полей и число строк на сами значения не влияют.
INSERT только печатается, ни к какой базе tim не подключается. В одном INSERT до 500 строк.`,
		example: "tim tool fake --fields 'id:id, name:name, email:email' -n 100 --seed 7 --out users.json\ntim tool fake --format sql --table users --dialect mysql"},

	"jsonpath": {expr: true, flags: []toolFlag{indentFlag},
		long: `Ответ - всегда массив совпадений: [] - ничего, [одно] - одно. Чтобы взять элементы вложенного массива, а не
его целиком, добавь [*]. Секрет в выражении не пиши: оно видно в истории, для этого есть --expr-file.`,
		example: "tim tool jsonpath '$.items[*].name' data.json\ntim tool jsonpath '$.items[?@.qty > 1]' data.json | tim tool table"},
	"regex": {expr: true, flags: []toolFlag{{name: "ignore-case", short: "i", on: "i=on", usage: "без учета регистра"}, {name: "multiline", short: "m", on: "m=on", usage: "^ и $ в каждой строке"}, {name: "dotall", short: "s", on: "s=on", usage: "точка и для переноса"},
		{name: "extended", short: "x", on: "x=on", usage: "пробелы в выражении не значат"}, {name: "first", on: "first=on", usage: "только первое совпадение"}, {name: "groups", on: "groups=on", usage: "таблица CSV: место, совпадение и группы"}},
		long: "Ищутся все совпадения, пустые тоже: выражение подошло, не взяв ни одного символа. Без --groups они идут по одному в строке.\n\nДвижок - regexp2, его синтаксис близок к .NET. В PHP, JavaScript и Go то же выражение может сработать иначе.", example: `printf %s 3hello | tim tool regex '\d\D{0,1}'` + "\n" + `tim tool regex '\d{4}-\d{2}-\d{2}' app.log` + "\n" + `tim tool regex '(?<ip>\S+) - (\S+)' access.log --groups`},
	"xsd": {flags: []toolFlag{{name: "details", on: "details=on", usage: "имена, пути и значения из документа"}},
		long: "Документ не по схеме - код 1 и список ошибок. Без --details в нем только строка и вид ошибки. Внешние схемы не загружаются.", example: "tim tool xsd order.xml --schema order.xsd"},

	"image": {raw: true, exact: true, data: true, flags: []toolFlag{{name: "to", opt: "to", usage: "формат", of: []string{"webp", "jpeg", "png", "gif", "bmp", "tiff", "same"}}, {name: "quality", opt: "quality", usage: "качество WebP и JPEG", num: 80, min: 1, max: 100},
		{name: "side", opt: "side", usage: "уменьшить до этой длинной стороны", min: 1, max: 20000}, {name: "lossless", on: "exact=on", usage: "WebP без потерь"}},
		long: "JPEG до 64 мегапикселей и 32 МБ, другие форматы до 20. В исходном размере больше 20 мегапикселей сохраняются только в JPEG,\nв другие форматы - с --side. GIF до 10 мегапикселей. Размер сам не меняется, исходный файл тоже.\n\nПапка или несколько файлов - очередь до 500 картинок по одной. Результат ложится в новую папку с \"-сжато\" в имени\nили в --out-dir, занятое имя получает номер, ссылки внутри папки\nпропускаются, а ссылка в названном пути - отказ. Код 0 - готово все, 1 - не все, 130 - остановлено:\nготовые файлы остаются. Список и имена заранее - с --dry-run. Для сайта обычно хватает --side 1920 на всю ширину,\n1280 в статье, 800 в карточке, 400 в превью.", example: "tim tool image photo.jpg --to webp --quality 80 --out photo.webp\ntim tool image photo.png --side 1600 --to jpeg > small.jpg\ntim tool image ~/Pictures/site --side 1280 --dry-run\ntim tool image *.jpg --side 800 --out-dir cards"},
	"vision": {raw: true, exact: true, data: true, flags: []toolFlag{{name: "kind", opt: "kind", usage: "вариант", of: []string{"protan", "deutan", "tritan", "gray"}}, {name: "to", opt: "to", usage: "формат", of: []string{"png", "jpeg"}},
		{name: "side", opt: "side", usage: "уменьшить до этой длинной стороны", min: 1, max: 20000}},
		long: "Снимок JPEG - до 64 мегапикселей и 32 МБ, другие форматы до 20 мегапикселей и 16 МБ. Результат - PNG в исходном размере,\nповернутый как в EXIF. PNG большого снимка бывает больше 32 МБ: тогда нужен --side 1920 или --to jpeg, сам tim размер\nи формат не меняет.", example: "tim tool vision screen.png --kind deutan --out seen.png\ntim tool vision photo.jpg --kind protan --to jpeg --out seen.jpg\ntim tool vision photo.jpg --kind gray --side 1920 --out seen.png"},
}

// toolSpec: raw - вход байтами; exact - к результату не добавлять перенос строки; data - результат всегда
// байты; facts - результат это пары ключ и значение.
type toolSpec struct {
	raw, exact, data, facts bool
	key, expr               bool
	fixed                   map[string]string
	flags                   []toolFlag
	long, example           string
}

// toolFlag: on - "настройка=значение" для переключателя; of - варианты, "имя=значение", если они расходятся;
// min и max - число.
type toolFlag struct {
	name, short, opt, on, usage string
	of                          []string
	num, min, max               int
}

func (s toolSpec) use(e kit.Entry) string {
	switch {
	case e.None:
		return ""
	case e.ID == "steps":
		return " --step <действие>... | --recipe <имя> [файл]"
	case s.expr:
		return " <выражение> [файл]"
	case e.ID == "xsd":
		return " [документ] --schema <файл>"
	case e.More:
		return " <было> [стало]"
	}
	return " [файл]"
}
