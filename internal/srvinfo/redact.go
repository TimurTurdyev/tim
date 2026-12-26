package srvinfo

import (
	"regexp"
	"strings"
)

var (
	traceTail = regexp.MustCompile(`\s*(?:Stack trace:|#\d+ ).*$`)
	urls      = regexp.MustCompile(`[A-Za-z][A-Za-z0-9+.-]*://[^\s"'<>()]*`)
	callArgs  = regexp.MustCompile(`\w\((?:'[^']*(?:'|$)|[^()']|\([^()]*\))*(?:\)|$)`)
	secrets   = regexp.MustCompile(`(?i)\b(pass(?:word|wd)?|pwd|token|secret|api_?key)\s*=\s*[^\s;,&'"]+`)
)

// Redact убирает из строки журнала то, чего нельзя показывать: трассу и аргументы вызовов, путь и параметры адресов, пароли.
func Redact(s string) string {
	s = traceTail.ReplaceAllString(s, "")
	s = urls.ReplaceAllStringFunc(s, func(u string) string {
		scheme, rest, _ := strings.Cut(u, "://")
		host := rest[:strings.IndexFunc(rest+"/", func(r rune) bool { return strings.ContainsRune("/?#", r) })]
		host = host[strings.LastIndexByte(host, '@')+1:]
		if name, port, ok := strings.Cut(host, ":"); ok && strings.Trim(port, "0123456789") != "" {
			host = name // обрезано посреди "имя:пароль"
		}
		return scheme + "://" + host
	})
	s = callArgs.ReplaceAllStringFunc(s, func(c string) string {
		name, args, _ := strings.Cut(c, "(")
		if args = strings.TrimSuffix(args, ")"); strings.Trim(args, "0123456789") == "" || urls.FindString(args) == args {
			return c // "file()", "a.php(12)" и адрес, от которого осталось только имя
		}
		return name + "(...)"
	})
	return secrets.ReplaceAllString(s, "$1=***")
}
