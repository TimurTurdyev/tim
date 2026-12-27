package srvinfo

import (
	"net/netip"
	"regexp"
	"strings"
)

var (
	// Кадр трассы, а не "Argument #1 ($x)".
	traceTail = regexp.MustCompile(`\s*(?:Stack trace:|#\d+ (?:[/{\[]|[a-z]+://)).*$`)
	urls      = regexp.MustCompile(`[A-Za-z][A-Za-z0-9+.-]*://[^\s"'<>()]*`)
	callArgs  = regexp.MustCompile(`\w\((?:'[^']*(?:'|$)|[^()']|\([^()]*\))*(?:\)|$)`)
	secrets   = regexp.MustCompile(`(?i)([\w-]*(?:pass(?:word|wd)?|pwd|token|secret|(?:api|app|access|private|auth)[_-]?key)\w*["'\]\\]*\s*(?:=>|=|:)\s*)(\\?"[^"]*"?|'[^']*'?|[^\s)]+)`)
	bearer    = regexp.MustCompile(`(?i)(authorization["'\]]*\s*(?:=>|=|:)\s*(?:(?:bearer|basic|token)\s+)?|bearer\s+|basic\s+|\bbot\d+:)[^\s,;)]+(?:\s+[\w.=+/-]{16,})*`)
	// spoken: после двоеточия идет не пароль, а рассказ: "access token: Connection refused", "TokenException: ...".
	spoken    = regexp.MustCompile(`(?i)(?:exception|error)["'\]]*\s*:\s*$|^(?:connection|curl|sqlstate|failed|could|cannot|operation|the|no|not|invalid|expired|missing|unable|undefined)[.,;]?$`)
	word      = regexp.MustCompile(`^\w`)
	mails     = regexp.MustCompile(`[\w.+-]+@[\w-]+(?:\.[\w-]+)+`)
	numbers   = regexp.MustCompile(`(?:\+\d|\b8)[\d ()-]{8,}\d|\b\d{11,19}\b|\b\d{4}(?:[ -]\d{4}){3}\b`)
	addresses = regexp.MustCompile(`\b\d{1,3}(?:\.\d{1,3}){3}\b|\b[0-9A-Fa-f]{1,4}(?::[0-9A-Fa-f]{0,4}){2,7}`)
	// Куски чужих данных, которые PHP и базы пишут прямо в сообщение: место опечатки, строка .env, запрос, значение, имя.
	quoted = []struct {
		re   *regexp.Regexp
		with string
	}{
		{regexp.MustCompile(`(Undefined constant )"(?:[^":]*[a-z0-9][^":]*)"`), `$1"***"`},
		{regexp.MustCompile(`(Use of undefined constant ).*?( - ).*?(?:( in /.*)|$)`), "$1***$3"},
		{regexp.MustCompile(`(in "[^"]*" at line \d+\.).*?(?:( in /.*)|$)`), "$1$2"},
		{regexp.MustCompile(`(syntax error), .*?(?:( in /.*)|$)`), "$1$2"},
		{regexp.MustCompile(`(Encountered .* at) \[.*?(?:\](\. in /.*)|$)`), "$1 [***]$2"},
		{regexp.MustCompile(` for query .*$`), ""},
		{regexp.MustCompile(` \((?:Connection: [^)]*?)?SQL: .*$`), ""},
		{regexp.MustCompile(`Duplicate entry '.*?' for key`), "Duplicate entry for key"},
		{regexp.MustCompile(`user "[^"]*"`), `user "***"`},
		{regexp.MustCompile(`(missing "=" after|invalid connection option|invalid input syntax for type [\w ]+:) "[^"]*"?`), `$1 "***"`},
		{regexp.MustCompile(`(with params) \[.*?(?:\](:|$)|$)`), "$1 ***$2"},
		{regexp.MustCompile(`(syntax to use near) '.*?(?:'( at line \d+)|$)`), "$1 ***$2"},
		{regexp.MustCompile(`(\bnear) "[^"]*"?`), `$1 "***"`},
		{regexp.MustCompile(`(?i)(\b(?:password|passwd|token|secret)) "[^"]*"?`), `$1 "***"`},
		{regexp.MustCompile(`(?i)(\bcookie\s*:) .*?(?:( in /.*)|$)`), "$1 ***$2"},
		{regexp.MustCompile(`(Failing row contains) \(.*?(?:\)\.|\)$|$)`), "$1 ***"},
		{regexp.MustCompile(`(Key \([^)]*\))=\(.*?(?:\)( is | already )|$)`), "$1=***$2"},
		{regexp.MustCompile(`(Incorrect [\w ]+ value:) '[^']*'?`), "$1 ***"},
		{regexp.MustCompile(`(?i)(authorization\W+digest) .*?(?:( in /.*)|$)`), "$1 ***$2"},
		{regexp.MustCompile(`\[client [^\]]*\]\s*`), ""},
		{regexp.MustCompile(`(ModSecurity: Access denied with code \d+).*?(?:( \[id "\d+"\]).*|$)`), "$1$2"},
	}
)

// Redact убирает из строки журнала то, чего нельзя показывать: трассу и аргументы вызовов, путь и параметры адресов,
// пароли, запросы к базе и чужие значения.
func Redact(s string) string {
	s = traceTail.ReplaceAllString(s, "")
	for _, q := range quoted {
		s = q.re.ReplaceAllString(s, q.with)
	}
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
	s = bearer.ReplaceAllString(s, "$1***")
	return secrets.ReplaceAllStringFunc(s, func(m string) string {
		at := secrets.FindStringSubmatchIndex(m)
		if v := m[at[4]:at[5]]; v == "YES" || v == "NO" || v[0] == ':' || spoken.MatchString(v) || spoken.MatchString(m[:at[4]]) { // (using password: YES) и ApiToken::find()
			return m
		}
		return m[:at[4]] + "***"
	})
}

// masked: строка для показа. В сообщениях приложения бывают и приметы людей: почта, внешний адрес, телефон, номер карты.
func masked(s string, app bool) string {
	if s = mails.ReplaceAllString(Redact(s), "***"); !app {
		return s
	}
	s = numbers.ReplaceAllString(s, "***")
	var b strings.Builder
	end := 0
	for _, at := range addresses.FindAllStringIndex(s, -1) {
		// "DB::table()" тоже разбирается как адрес IPv6, но за адресом буква не стоит
		if a, err := netip.ParseAddr(s[at[0]:at[1]]); err != nil || a.IsPrivate() || a.IsLoopback() || a.IsUnspecified() || word.MatchString(s[at[1]:]) {
			continue
		}
		b.WriteString(s[end:at[0]] + "***")
		end = at[1]
	}
	return b.String() + s[end:]
}
