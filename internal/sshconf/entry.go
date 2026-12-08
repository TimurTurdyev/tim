package sshconf

import (
	"crypto/sha256"
	"fmt"
	"os"
	"os/user"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/TimurTurdyev/tim/internal/paths"
)

var (
	fields = []string{"hostname", "user", "port"}
	names  = map[string]string{"hostname": "HostName", "user": "User", "port": "Port"}

	plainHost = regexp.MustCompile(`^[A-Za-z0-9_\[:]([A-Za-z0-9._:%\]-]*)$`)
	plainUser = regexp.MustCompile(`^[A-Za-z0-9_][A-Za-z0-9._-]*$`)
)

// Entry: одно имя из ~/.ssh/config. Host, User и Port - что подставит ssh, насколько это видно без него; пусто - значение
// записано не просто.
type Entry struct {
	Alias string `json:"alias"`
	Line  int    `json:"line"`
	Host  string `json:"host,omitempty"`
	User  string `json:"user,omitempty"`
	Port  string `json:"port,omitempty"`
	// Unsure: на итог влияют Include или Match, которых tim не выполняет.
	Unsure bool `json:"unsure,omitempty"`

	// Own: значения, записанные прямо в этой записи, их и можно поправить.
	Own map[string]string `json:"own,omitempty"`
	// Hand: почему правят руками; пусто - можно отсюда. HandDrop - то же про удаление.
	Hand     string `json:"hand,omitempty"`
	HandDrop string `json:"handDrop,omitempty"`
	// Notes: от чего еще зависит итог.
	Notes []string `json:"notes,omitempty"`
}

// Address: адрес и порт, если они известны.
func (e Entry) Address() string {
	if e.Host == "" || e.Port == "" {
		return ""
	}
	return strings.ToLower(e.Host) + ":" + e.Port
}

// Path: основной файл настроек ssh.
func Path() string { return filepath.Join(paths.Home(), ".ssh", "config") }

// Mark: отпечаток содержимого, пусто - файла нет или он не читается.
func Mark() string {
	f, err := read()
	if err != nil {
		return ""
	}
	return fmt.Sprintf("%x", sha256.Sum256(f.data))
}

// Aliases: имена без масок по порядку, без повторов.
func Aliases() []string {
	f, err := read()
	if err != nil {
		return nil
	}
	var out []string
	for _, b := range parse(f.data) {
		for _, a := range b.aliases() {
			if !slices.Contains(out, a) {
				out = append(out, a)
			}
		}
	}
	return out
}

func (b block) aliases() []string {
	var out []string
	if b.head == nil || b.head.key != "host" {
		return nil
	}
	for _, a := range b.head.args {
		if a.alias() {
			out = append(out, a.text)
		}
	}
	return out
}

// List: записи основного файла. Файла нет - записей нет.
func List() ([]Entry, error) {
	f, err := read()
	if os.IsNotExist(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return f.entries(), nil
}

func (f file) entries() []Entry {
	blocks := parse(f.data)
	me := ""
	if u, err := user.Current(); err == nil {
		me = u.Username
	}
	seen := map[string]int{}
	for _, b := range blocks {
		for _, a := range b.aliases() {
			seen[a]++
		}
	}
	var out []Entry
	done := map[string]bool{}
	for i, b := range blocks {
		for _, a := range b.aliases() {
			if done[a] {
				continue
			}
			done[a] = true
			e := resolve(blocks, a, me)
			e.Line, e.Own = b.head.n, b.own()
			e.Hand, e.HandDrop = b.hand(f, seen[a])
			e.Notes = notes(blocks, i, a)
			out = append(out, e)
		}
	}
	return out
}

// resolve: для каждого параметра действует первое найденное значение. Include и условия Match пропускаются, и тогда
// итог только вероятный.
func resolve(blocks []block, alias, me string) Entry {
	got := map[string]string{}
	e := Entry{Alias: alias}
	for _, b := range blocks {
		yes, sure := b.covers(alias)
		if !yes {
			continue
		}
		for _, l := range b.body {
			_, ok := got[l.key]
			mine := slices.Contains(fields, l.key)
			switch {
			case l.key == "include" || l.odd:
				e.Unsure = e.Unsure || len(got) < len(fields)
			case l.key == "canonicalizehostname":
				e.Unsure = e.Unsure || len(l.args) != 1 || !strings.EqualFold(l.args[0].text, "no")
			case ok || !mine:
			case !sure:
				e.Unsure = true
			case len(l.args) != 1:
				got[l.key] = ""
			case l.key == "hostname":
				got[l.key] = strings.ReplaceAll(l.args[0].text, "%h", alias)
			default:
				got[l.key] = l.args[0].text
			}
		}
	}
	for k, v := range map[string]string{"hostname": alias, "user": me, "port": "22"} {
		if _, ok := got[k]; !ok {
			got[k] = v
		}
	}
	for k, to := range map[string]*string{"hostname": &e.Host, "user": &e.User, "port": &e.Port} {
		if simple(k, got[k]) {
			*to = got[k]
		}
	}
	return e
}

func validPort(s string) bool {
	n, err := strconv.Atoi(s)
	return err == nil && n > 0 && n < 65536 && strconv.Itoa(n) == s
}

func simple(key, v string) bool {
	switch key {
	case "hostname":
		return plainHost.MatchString(v) && !strings.Contains(v, "%")
	case "user":
		return plainUser.MatchString(v)
	}
	return validPort(v)
}

func (b block) own() map[string]string {
	out := map[string]string{}
	for _, l := range b.body {
		if slices.Contains(fields, l.key) && len(l.args) == 1 && simple(l.key, l.args[0].text) {
			if _, ok := out[l.key]; !ok {
				out[l.key] = l.args[0].text
			}
		}
	}
	return out
}

// hand: почему запись нельзя поправить и удалить отсюда. Лучше отказать, чем задеть чужое.
func (b block) hand(f file, seen int) (edit, drop string) {
	both := func(why string) (string, string) { return why, why }
	switch {
	case f.hand != "":
		return both(f.hand)
	case len(b.head.args) > 1:
		return both("в строке Host несколько имен")
	case seen > 1:
		return both("это имя записано в файле не один раз")
	case b.head.odd || b.head.args[0].quoted:
		return both("имя записано в кавычках")
	}
	var other, seenKeys []string
	comments := b.head.comment
	last := b.last()
	for i, l := range b.body {
		switch {
		case l.key == "":
			if i < last && f.data[skip(f.data, l.from, l.to-1)] == '#' {
				comments = true
			}
			continue
		case l.odd:
			return both(fmt.Sprintf("строка %d записана необычно", l.n))
		case l.key == "include":
			return both(fmt.Sprintf("в записи есть Include, строка %d", l.n))
		case !slices.Contains(fields, l.key):
			if strings.Contains(known, " "+l.key+" ") {
				other = append(other, written(f.data, l))
			} else {
				other = append(other, fmt.Sprintf("неизвестный параметр в строке %d", l.n))
			}
			continue
		case slices.Contains(seenKeys, l.key):
			return both(names[l.key] + " в записи не один раз")
		case len(l.args) != 1 || l.args[0].quoted || !simple(l.key, l.args[0].text):
			return both(fmt.Sprintf("значение в строке %d записано не просто", l.n))
		}
		comments = comments || l.comment
		seenKeys = append(seenKeys, l.key)
	}
	if len(other) > 0 {
		slices.Sort(other)
		return both("в записи есть и другое: " + strings.Join(slices.Compact(other), ", "))
	}
	if len(seenKeys) == 0 {
		edit = "в записи нет ни адреса, ни пользователя, ни порта"
	}
	if comments {
		drop = "внутри записи есть комментарий, вместе с ней он бы пропал"
	}
	return edit, drop
}

// last: номер последней строки с параметром, -1 - их нет. Дальше комментарии и пустые строки соседей.
func (b block) last() int {
	for i := len(b.body) - 1; i >= 0; i-- {
		if b.body[i].key != "" {
			return i
		}
	}
	return -1
}

func written(data []byte, l line) string {
	from := skip(data, l.from, l.to)
	return string(data[from : from+len(l.key)])
}

// notes: что вне записи меняет итог. Без ssh его целиком не узнать, поэтому только места.
func notes(blocks []block, own int, alias string) []string {
	var out []string
	mine := blocks[own].own()
	for i, b := range blocks {
		yes, sure := b.covers(alias)
		if i == own || !yes {
			continue
		}
		where := "начало файла"
		if b.head != nil {
			where = fmt.Sprintf("%s в строке %d", map[string]string{"host": "Host", "match": "Match"}[b.head.key], b.head.n)
		}
		if !sure {
			out = append(out, where+" может изменить итог: условие проверяет только ssh")
			continue
		}
		for _, l := range b.body {
			_, set := mine[l.key]
			switch {
			case l.key == "include":
				out = append(out, fmt.Sprintf("Include в строке %d: что в нем, tim не читает", l.n))
			case i < own && set:
				out = append(out, fmt.Sprintf("%s из этой записи не действует: раньше его задает строка %d", names[l.key], l.n))
			}
		}
		if b.last() >= 0 && i > 0 {
			out = append(out, where+" тоже действует на это имя")
		}
	}
	return out
}
