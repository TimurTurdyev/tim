// Package sshconf: записи Host из ~/.ssh/config без запуска ssh - что где записано и точная правка простых записей.
// Файл только разбирается: Match, Include и команды из него не выполняются.
package sshconf

import (
	"bytes"
	"strings"
)

// known: параметры, чьи имена можно назвать. Остальное может оказаться чем угодно, даже куском секрета.
const known = " addkeystoagent addressfamily batchmode bindaddress bindinterface canonicaldomains canonicalizehostname certificatefile " +
	"checkhostip ciphers compression connectionattempts connecttimeout controlmaster controlpath controlpersist dynamicforward " +
	"enableescapecommandline escapechar exitonforwardfailure fingerprinthash forkafterauthentication forwardagent forwardx11 " +
	"forwardx11trusted gatewayports globalknownhostsfile gssapiauthentication hashknownhosts hostkeyalgorithms hostkeyalias " +
	"hostbasedauthentication identitiesonly identityagent identityfile ignoreunknown include ipqos kbdinteractiveauthentication " +
	"kexalgorithms knownhostscommand localcommand localforward loglevel logverbose macs nohostauthenticationforlocalhost " +
	"numberofpasswordprompts passwordauthentication permitlocalcommand permitremoteopen pkcs11provider preferredauthentications " +
	"proxycommand proxyjump proxyusefdpass pubkeyauthentication rekeylimit remotecommand remoteforward requesttty requiredrsasize " +
	"revokedhostkeys securitykeyprovider sendenv serveralivecountmax serveraliveinterval sessiontype setenv stdinnull " +
	"streamlocalbindunlink stricthostkeychecking syslogfacility tag tcpkeepalive tunnel tunneldevice updatehostkeys usekeychain " +
	"userknownhostsfile verifyhostkeydns visualhostkey xauthlocation "

// word: значение параметра и где оно лежит в файле.
type word struct {
	text     string
	from, to int
	quoted   bool
}

// line: строка файла. from и to - вместе с переводом строки.
type line struct {
	n, from, to int
	key         string // имя параметра строчными, пусто - комментарий или пустая строка
	args        []word
	comment     bool // после параметра есть комментарий
	odd         bool // кавычка не закрыта или имя записано не буквами
}

// block: строки от Host или Match до следующего такого же; у первого заголовка нет - он действует на всех.
type block struct {
	head *line
	body []line
}

func parse(data []byte) []block {
	blocks := []block{{}}
	for n, at := 1, 0; at < len(data); n++ {
		end := len(data)
		if i := bytes.IndexByte(data[at:], '\n'); i >= 0 {
			end = at + i + 1
		}
		l := split(data, n, at, end)
		if l.key == "host" || l.key == "match" {
			blocks = append(blocks, block{head: &l})
		} else {
			b := &blocks[len(blocks)-1]
			b.body = append(b.body, l)
		}
		at = end
	}
	return blocks
}

// split разбирает строку так же, как ssh: имя, пробелы или один знак равенства, значения с кавычками, комментарий.
func split(data []byte, n, from, to int) line {
	l := line{n: n, from: from, to: to}
	end := from + len(bytes.TrimRight(data[from:to], " \t\r\n\f"))
	i := skip(data, from, end)
	if i == end || data[i] == '#' {
		return l
	}
	start := i
	for i < end && !blank(data[i]) && data[i] != '=' {
		i++
	}
	l.key = strings.ToLower(string(data[start:i]))
	l.odd = strings.Trim(l.key, "abcdefghijklmnopqrstuvwxyz0123456789") != ""
	i = skip(data, i, end)
	if i < end && data[i] == '=' {
		i = skip(data, i+1, end)
	}
	for i < end {
		if data[i] == '#' {
			l.comment = true
			return l
		}
		w := word{from: i}
		var text []byte
		quote := byte(0)
		for ; i < end && (quote != 0 || !blank(data[i])); i++ {
			switch c := data[i]; {
			case c == '\\' && i+1 < end && (data[i+1] == '"' || data[i+1] == '\'' || data[i+1] == '\\' || quote == 0 && data[i+1] == ' '):
				w.quoted = true
				i++
				text = append(text, data[i])
			case quote == 0 && (c == '"' || c == '\''):
				w.quoted, quote = true, c
			case quote != 0 && c == quote:
				quote = 0
			default:
				text = append(text, c)
			}
		}
		l.odd = l.odd || quote != 0
		w.text, w.to = string(text), i
		l.args = append(l.args, w)
		i = skip(data, i, end)
	}
	return l
}

func skip(data []byte, i, end int) int {
	for i < end && blank(data[i]) {
		i++
	}
	return i
}

func blank(c byte) bool { return c == ' ' || c == '\t' || c == '\r' || c == '\f' }

// covers: действует ли блок на это имя; sure=false - решает ssh по условию, которого здесь не видно.
func (b block) covers(alias string) (yes, sure bool) {
	switch {
	case b.head == nil:
		return true, true
	case b.head.odd:
		return true, false
	case b.head.key == "match":
		all := len(b.head.args) == 1 && strings.EqualFold(b.head.args[0].text, "all")
		return true, all
	}
	for _, a := range b.head.args {
		pattern, not := strings.CutPrefix(a.text, "!")
		if match(pattern, alias) {
			if not {
				return false, true
			}
			yes = true
		}
	}
	return yes, true
}

// match: маска ssh, где * - сколько угодно знаков, ? - один.
func match(pattern, s string) bool {
	star, mark, p, i := -1, 0, 0, 0
	for i < len(s) {
		switch {
		case p < len(pattern) && pattern[p] == '*':
			star, mark = p, i
			p++
		case p < len(pattern) && (pattern[p] == '?' || pattern[p] == s[i]):
			p++
			i++
		case star >= 0:
			mark++
			p, i = star+1, mark
		default:
			return false
		}
	}
	return strings.Trim(pattern[p:], "*") == ""
}

// alias: имя, по которому заходят, а не маска. С дефиса ssh читал бы его как свой флаг.
func (w word) alias() bool {
	return w.text != "" && !strings.ContainsAny(w.text, "*?! \t") && w.text[0] != '-'
}
