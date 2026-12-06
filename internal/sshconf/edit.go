package sshconf

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"slices"
	"strings"
)

// ErrChanged: файл уже не тот, для которого показана разница.
var ErrChanged = errors.New("~/.ssh/config изменился после показа, посмотри разницу заново")

// Diff: строка разницы, знак - минус или плюс.
type Diff struct {
	Line int    `json:"line"`
	Sign string `json:"sign"`
	Text string `json:"text"`
}

// Plan: что станет с файлом. Code подходит только к этой правке этого файла и годится один раз.
type Plan struct {
	Alias string   `json:"alias"`
	Drop  bool     `json:"drop,omitempty"`
	Diff  []Diff   `json:"diff"`
	Code  string   `json:"code"`
	Notes []string `json:"notes,omitempty"`

	old  file
	next []byte
}

// Edit: новые значения HostName, User и Port. Меняются только те, что в записи уже есть; пустое - не менять.
func Edit(alias, host, user, port string) (Plan, error) {
	p, b, e, err := find(alias)
	if err != nil {
		return p, err
	}
	if e.Hand != "" {
		return p, hands(e, e.Hand)
	}
	want := map[string]string{"hostname": host, "user": user, "port": port}
	for _, k := range fields {
		if _, ok := e.Own[k]; want[k] != "" && !ok {
			return p, fmt.Errorf("в записи %s нет %s, такую строку добавь руками: %s", alias, names[k], Place(e.Line))
		}
		if want[k] != "" && !simple(k, want[k]) {
			return p, fmt.Errorf("%s не похоже на правду: только буквы, цифры, точки, дефисы, порт от 1 до 65535", names[k])
		}
	}
	at := 0
	for _, l := range b.body {
		v := want[l.key]
		if v == "" || v == l.args[0].text {
			continue
		}
		a := l.args[0]
		p.next = append(append(p.next, p.old.data[at:a.from]...), v...)
		at = a.to
		head := string(p.old.data[l.from:a.from])
		p.Diff = append(p.Diff, Diff{l.n, "-", head + a.text + tail(l)}, Diff{l.n, "+", head + v + tail(l)})
	}
	if len(p.Diff) == 0 {
		return p, errors.New("ничего не меняется")
	}
	p.next = append(p.next, p.old.data[at:]...)
	p.seal()
	return p, nil
}

// Remove: убрать запись от строки Host до последнего параметра. Комментарии и пустые строки вокруг остаются.
func Remove(alias string) (Plan, error) {
	p, b, e, err := find(alias)
	if err != nil {
		return p, err
	}
	if e.HandDrop != "" {
		return p, hands(e, e.HandDrop)
	}
	p.Drop = true
	lines := append([]line{*b.head}, b.body[:b.last()+1]...)
	for _, l := range lines {
		p.Diff = append(p.Diff, Diff{l.n, "-", strings.TrimRight(string(p.old.data[l.from:l.to]), "\r\n")})
	}
	p.next = append(append(p.next, p.old.data[:b.head.from]...), p.old.data[lines[len(lines)-1].to:]...)
	p.seal()
	return p, nil
}

// Place: файл и строка записи так, как их показывают человеку.
func Place(line int) string { return fmt.Sprintf("~/.ssh/config, строка %d", line) }

func find(alias string) (Plan, block, Entry, error) {
	p := Plan{Alias: alias}
	f, err := read()
	if err != nil {
		return p, block{}, Entry{}, err
	}
	p.old = f
	i := slices.IndexFunc(f.entries(), func(e Entry) bool { return e.Alias == alias })
	if i < 0 {
		return p, block{}, Entry{}, fmt.Errorf("в ~/.ssh/config нет записи %s", alias)
	}
	e := f.entries()[i]
	p.Notes = e.Notes
	for _, b := range parse(f.data) {
		if b.head != nil && b.head.n == e.Line {
			return p, b, e, nil
		}
	}
	return p, block{}, e, ErrChanged
}

func hands(e Entry, why string) error {
	return fmt.Errorf("%s правят руками: %s. Место: %s", e.Alias, why, Place(e.Line))
}

// tail: комментарий после значения остается, но в разницу не идет - там бывает и пароль.
func tail(l line) string {
	if l.comment {
		return " # комментарий остается"
	}
	return ""
}

func (p *Plan) seal() {
	h := sha256.New()
	s := p.old.stat
	_, _ = fmt.Fprintf(h, "%s\n%d %d %v %v\n%d\n", p.old.path, s.Dev, s.Ino, s.Mtim, s.Ctim, len(p.old.data))
	_, _ = h.Write(p.old.data)
	_, _ = h.Write(p.next)
	p.Code = hex.EncodeToString(h.Sum(nil))[:12]
}
