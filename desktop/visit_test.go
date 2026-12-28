package main

import (
	"strings"
	"testing"

	"github.com/TimurTurdyev/tim/internal/guard"
	"github.com/TimurTurdyev/tim/report"
)

func TestVisitJudge(t *testing.T) {
	whole := visitLine{Over: true, Text: 900, Images: 3}
	with := func(change func(*visitLine)) visitLine { m := whole; change(&m); return m }
	cases := []struct {
		name  string
		codes []int
		line  visitLine
		g     *guard.Seen
		level report.Level
		want  string
	}{
		{"обычный сайт", []int{200}, whole, nil, report.OK, "Открывается"},
		{"защита кодом 401", []int{401, 200}, whole, nil, report.OK, "защита проверила"},
		{"защита кодом 200", []int{200}, whole, &guard.Seen{Name: "Servicepipe"}, report.OK, "защита проверила"},
		{"сервер упал за защитой", []int{401, 502}, whole, nil, report.Bad, "502"},
		{"отказ", []int{403}, whole, nil, report.Warn, "тоже не пустили"},
		{"капча на странице отказа", []int{403}, with(func(m *visitLine) { m.Captcha = true }), nil, report.Info, "капчу"},
		{"капча у формы на обычной странице", []int{200}, with(func(m *visitLine) { m.Captcha = true }), nil, report.OK, "Открывается"},
		{"капча у формы за пройденной защитой", []int{401, 200}, with(func(m *visitLine) { m.Captcha = true }), &guard.Seen{Name: "Qrator"}, report.OK, "защита проверила"},
		{"капча защиты кодом 200", []int{200}, with(func(m *visitLine) { m.Captcha, m.Text = true, 90 }), &guard.Seen{Name: "Servicepipe"}, report.Info, "капчу"},
		{"нет главной", []int{404}, whole, nil, report.Warn, "страницы нет"},
		{"пустая страница", []int{200}, with(func(m *visitLine) { m.Text, m.Images = 3, 0 }), nil, report.Warn, "пустая"},
		{"одни картинки", []int{200}, with(func(m *visitLine) { m.Text = 0 }), nil, report.OK, "Открывается"},
		{"нет ответа", nil, visitLine{Over: true, Late: true}, nil, report.Warn, "не ответил"},
		{"сертификат", nil, visitLine{Over: true, Fail: -1202}, nil, report.Bad, "сертификат"},
	}
	for _, c := range cases {
		s := visitSide{Side: sideDesk, Codes: c.codes, line: c.line}
		if l, text := s.judge(c.g); l != c.level || !strings.Contains(text, c.want) {
			t.Errorf("%s: %v %q", c.name, l, text)
		}
	}
}

func TestJSONLines(t *testing.T) {
	var got []string
	l := &jsonLines[visitLine]{each: func(m visitLine) { got = append(got, m.Side) }}
	for _, part := range []string{"{\"side\":\"de", "sk\"}\nшум\n", strings.Repeat("x", lineLimit+1), "{\"side\":\"lost\"}\n{\"side\":\"phone\"}", "\n{\"side\":\"rest\""} {
		if n, err := l.Write([]byte(part)); n != len(part) || err != nil {
			t.Fatal(n, err)
		}
	}
	if strings.Join(got, " ") != "desk phone" {
		t.Error(got)
	}
}
