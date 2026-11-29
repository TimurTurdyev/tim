// Package level: общая шкала "насколько всё плохо" и её цвета в терминале. Сама шкала живёт в report,
// чтобы её видели и другие модули; здесь - псевдонимы для разделов и раскраска.
package level

import (
	"strconv"
	"strings"

	"github.com/TimurTurdyev/tim/internal/ui"
	"github.com/TimurTurdyev/tim/report"
)

const (
	Skip = report.Skip
	Info = report.Info
	OK   = report.OK
	Warn = report.Warn
	Bad  = report.Bad
)

// Level: то же, что report.Level.
type Level = report.Level

// Worst: худший из уровней, Skip без уровней.
func Worst(levels ...Level) Level { return report.Worst(levels...) }

// Lamp: строка со значком уровня - читается и без цвета.
func Lamp(l Level, text string) string {
	switch l {
	case Bad:
		return ui.Bad("\u2715 " + text)
	case Warn:
		return ui.Warn("\u25b2 " + text)
	case OK:
		return ui.OK("\u25cf " + text)
	}
	return ui.Dim("- " + text)
}

// Paint: текст цветом уровня, без значка - для ячеек таблиц и строк прогноза.
func Paint(l Level, text string) string {
	switch l {
	case Bad:
		return ui.Bad(text)
	case Warn:
		return ui.Warn(text)
	}
	return text
}

// Word: уровень словом - для подписи карточки.
func Word(l Level) string {
	switch l {
	case Bad:
		return "ошибка"
	case Warn:
		return "замечание"
	case OK:
		return "в порядке"
	case Info:
		return "к сведению"
	}
	return "не проверено"
}

// Summary: итог карточки - сколько ошибок, замечаний и непроверенного; "замечаний нет", только если бед нет.
func Summary(bad, warn, skip int) string {
	var parts []string
	if bad > 0 {
		parts = append(parts, Lamp(Bad, ui.Count(bad, "ошибка", "ошибки", "ошибок")))
	}
	if warn > 0 {
		parts = append(parts, Lamp(Warn, ui.Count(warn, "замечание", "замечания", "замечаний")))
	}
	if bad+warn == 0 && skip == 0 {
		parts = append(parts, Lamp(OK, "замечаний нет"))
	} else if bad+warn == 0 {
		parts = append(parts, Lamp(OK, "в проверенном замечаний нет"))
	}
	if skip > 0 {
		parts = append(parts, Lamp(Skip, "не проверено "+strconv.Itoa(skip)))
	}
	return strings.Join(parts, "   ")
}
