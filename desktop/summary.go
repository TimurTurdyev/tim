package main

import (
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/TimurTurdyev/tim/internal/brand"
	"github.com/TimurTurdyev/tim/report"
)

const staleAfter = 24 * time.Hour

// summary: итог словами и настроение Слэша, одни и те же в окне, в меню и у значка.
type summary struct {
	Mood  string `json:"mood"`
	Text  string `json:"text"`
	Note  string `json:"note"`
	Slash string `json:"slash"` // контур 28x20
	Blink string `json:"blink"` // он же моргнул, пусто - не моргает

	label string // рядом со значком: система дает только короткий текст, без цвета
}

// summaryOf не обещает спокойствия, пока что-то не прочитано или не проверено.
func summaryOf(v *view, at time.Time) summary {
	var urgent, bad, notes, muted int
	for _, t := range v.Troubles {
		switch t.Group {
		case troubleNow:
			urgent++
			if t.Level == report.Bad {
				bad++
			}
		case troubleNote:
			notes++
		case troubleMuted:
			muted++
		}
	}
	oldest := at.UnixMilli()
	var sites, servers, silent, partly int
	for _, s := range v.Sites {
		if s.At == 0 {
			sites++
		} else {
			oldest = min(oldest, s.At)
			if slices.ContainsFunc(s.Checks, check.unsure) {
				partly++
			}
		}
	}
	for _, s := range v.Servers {
		if s.Group == serverSilent {
			silent++
		}
		switch {
		case s.At > 0:
			oldest = min(oldest, s.At)
		case s.Group != serverSilent:
			servers++
		}
	}
	age := at.Sub(time.UnixMilli(oldest))

	var note []string
	add := func(text string, n int) {
		if n > 0 {
			note = append(note, fmt.Sprintf(text, n))
		}
	}
	add("не проверено %d", sites+servers+partly)
	add("не отвечает %d", silent)
	if v.PortsError != "" {
		note = append(note, "порты не прочитаны")
	}
	if v.Machine.At > 0 && v.Machine.DiskFree == 0 {
		note = append(note, "диск не прочитан")
	}
	if age > staleAfter {
		what := "самая давняя проверка"
		if sites+servers+partly+silent > 0 { // рядом уже сказано про проверки, а места в одну строку
			what = "самая давняя"
		}
		note = append(note, fmt.Sprintf("%s %d дн назад", what, int(age.Hours()/24)))
	}
	add("скрыто %d", muted)
	// Число замечаний стоит в списке рядом, здесь только сам факт.
	if len(note) == 0 && notes > 0 {
		note = append(note, "есть замечания")
	}
	s := summary{Note: strings.Join(note, ", ")}
	set := func(mood string, pose brand.Mood, label, text string) summary {
		s.Mood, s.label, s.Text, s.Slash = mood, label, text, brand.MascotPath(pose)
		return s
	}

	waiting := v.Machine.At == 0 || (v.PortsAt == 0 && v.PortsError == "") || !v.SitesKnown || !v.ServersKnown ||
		slices.ContainsFunc(v.Mods, func(m *mod) bool { return m.At == 0 && m.Error == "" })
	switch {
	case waiting && urgent == 0:
		s.Note = "что не так, пока неизвестно"
		return set("asleep", brand.Asleep, "...", "Собираю данные")
	case waiting:
		s.Note = "остальное еще собираю"
		return set("asleep", brand.Asleep, strconv.Itoa(urgent), fmt.Sprintf("Уже видно: %d", urgent))
	case urgent > 0:
		if s.Note == "" {
			s.Note = "остальное в порядке"
		}
		text := fmt.Sprintf("%d требуют внимания", urgent)
		if urgent%10 == 1 && urgent%100 != 11 {
			text = fmt.Sprintf("%d требует внимания", urgent)
		}
		if bad > 0 {
			return set("upset", brand.Upset, strconv.Itoa(urgent), text)
		}
		return set("worried", brand.Worried, strconv.Itoa(urgent), text)
	case v.PortsError != "" || v.Machine.DiskFree == 0:
		return set("worried", brand.Worried, "!", "Не все прочитано")
	case sites+servers+partly > 0:
		return set("blank", brand.Calm, "?", "Проверено не все")
	case len(note) > 0:
		s.Blink = brand.MascotPath(brand.Calm | brand.Blink)
		return set("calm", brand.Calm, "", "Срочного нет")
	}
	s.Note = "замечаний нет"
	return set("happy", brand.Happy, "", "Все спокойно")
}
