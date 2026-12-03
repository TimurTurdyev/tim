package kit

import "regexp"

// xsdWords: частые ответы проверки по схеме по-русски. Незнакомый ответ остается как есть.
var xsdWords = []struct {
	from *regexp.Regexp
	to   string
}{
	{regexp.MustCompile(`^attribute (\S+)="(.*)" (.+)$`), `атрибут $1="$2" $3`},
	{regexp.MustCompile(`^attribute (\S+) is not allowed on (\S+)$`), `атрибут $1 в элементе $2 не разрешен`},
	{regexp.MustCompile(`^required attribute (\S+) is missing$`), `нет обязательного атрибута $1`},
	{regexp.MustCompile(`^(\S+) is not expected in (\S+) \(expected (.+)\)$`), `элемента $1 в $2 быть не должно, ожидается $3`},
	{regexp.MustCompile(`^(\S+) is out of order in (\S+) \(expected (.+)\)$`), `элемент $1 в $2 не на своем месте, ожидается $3`},
	{regexp.MustCompile(`^(\S+) needs at least one more child element: (.+)$`), `в $1 не хватает элемента $2`},
	{regexp.MustCompile(`^(\S+) needs at least (\d+) (.+)$`), `в $1 нужно не меньше $2: $3`},
	{regexp.MustCompile(`^(\S+) has (\d+) (\S+) elements \(at most (\d+)\)$`), `в $1 элементов $3 $2, можно не больше $4`},
	{regexp.MustCompile(`^(\S+) may not contain character data$`), `в $1 текста быть не должно`},
	{regexp.MustCompile(`^(\S+) may not contain (.+)$`), `в $1 не должно быть $2`},
	{regexp.MustCompile(`^(\S+) has simple (?:content|type \S+) and may not contain elements$`), `в $1 может быть только текст, без вложенных элементов`},
	{regexp.MustCompile(`^the root element (\S+) is not a global element of the schema$`), `корневого элемента $1 нет в схеме`},
	{regexp.MustCompile(`^(\S+) refers to (.+) which is not defined.*$`), `$1 ссылается на $2, а такого описания нет`},
	{regexp.MustCompile(`^ID "(.*)" is already used \(line (\d+)\)$`), `ID "$1" уже занят в строке $2`},
	{regexp.MustCompile(`^IDREF "(.*)" does not name an ID in the document$`), `ссылка "$1" ведет на ID, которого нет`},
	{regexp.MustCompile(`^(\S+) duplicates (\S+) \(line (\d+)\) in .*$`), `$1 повторяет $2 из строки $3, а значение должно быть единственным`},
	{regexp.MustCompile(`is not a decimal number$`), `это не число`},
	{regexp.MustCompile(`is not an integer$`), `это не целое число`},
	{regexp.MustCompile(`is not a boolean \(true, false, 1, 0\)$`), `нужно true, false, 1 или 0`},
	{regexp.MustCompile(`is not one of (.+)$`), `нет в списке допустимых: $1`},
	{regexp.MustCompile(`does not match the pattern (.+)$`), `не подходит под шаблон $1`},
	{regexp.MustCompile(`has length (\d+), above the maximum (\d+)$`), `длина $1, можно не больше $2`},
	{regexp.MustCompile(`has length (\d+), below the minimum (\d+)$`), `длина $1, нужно не меньше $2`},
	{regexp.MustCompile(`has length (\d+), not (\d+)$`), `длина $1, нужна $2`},
	{regexp.MustCompile(`is out of range, above the maximum (.+) of .*$`), `больше предела $1`},
	{regexp.MustCompile(`is out of range, below the minimum (.+) of .*$`), `меньше предела $1`},
	{regexp.MustCompile(`has (\d+) fraction digits, more than (\d+)$`), `после запятой знаков $1, можно не больше $2`},
	{regexp.MustCompile(`has (\d+) digits, more than (\d+)$`), `цифр $1, можно не больше $2`},
	{regexp.MustCompile(`has a (day|month|time|time zone) out of range$`), `такой даты или времени не бывает`},
	{regexp.MustCompile(`must be (\S+)$`), `должно быть $1`},
	{regexp.MustCompile(`is not a (xs:\S+|date\S*|time)(?: .*)?$`), `не подходит виду $1`},
}

func inRussian(s string) string {
	for _, w := range xsdWords {
		s = w.from.ReplaceAllString(s, w.to)
	}
	return s
}
