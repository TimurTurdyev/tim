package srvinfo

import (
	"regexp"
	"strings"
)

// Что в словах Apache и PHP можно показывать. Вокруг них бывает любой текст приложения, посетителя и чужих настроек, поэтому
// здесь перечислено известное, а остальное закрывает "***".
const (
	system = `(?i:connection (?:refused|timed out|reset by peer)|operation (?:timed out|not permitted)|no such file or directory|permission denied|no space left on device|` +
		`disk quota exceeded|read-only file system|too many open files|name or service not known|temporary failure in name resolution|no address associated with hostname|` +
		`no route to host|network is unreachable|cannot allocate memory|broken pipe)`
	database = `(?:Too many connections|MySQL server has gone away|Lost connection to (?:MySQL )?server(?: during query)?|Unknown MySQL server host|Access denied for user|` +
		`Can't connect to (?:local )?(?:MySQL )?server)`
	function = `[\w\\]+(?:::\w+)?\((?:\.\.\.)?\)`
	source   = `/[\w./+-]+`
)

var (
	// spoke: чьи это слова и какого вида ошибка, дальше идет само сообщение.
	spoke = regexp.MustCompile(`^(?:\[\w*:?\w+\] )?(?:PHP (?:Fatal error|Parse error|Recoverable fatal error|Catchable fatal error|Core Error|Compile Error|Core Warning|Compile Warning|Warning|Notice|Deprecated|Strict Standards):\s+)?(?:Uncaught [\w\\]+(?:: |\b))?`)
	where = regexp.MustCompile(` in (?:/\S+|Unknown)(?: on line \d+|:\d+)$`)
	line  = regexp.MustCompile(`^\S+(?: on line \d+|:\d+)$`)
	known = regexp.MustCompile(strings.Join([]string{
		`Allowed memory size of \d+ bytes exhausted(?: \(tried to allocate \d+ bytes\))?`,
		`Maximum execution time of \d+ seconds? exceeded`,
		`Call to undefined (?:function|method) ` + function,
		`Call to (?:private|protected) method ` + function,
		`Call to a member function \w+\(\) on \w+`,
		`Undefined (?:constant|variable|property|array key|index|offset)`,
		`(?:Class|Interface|Trait) ["'][\w\\]+["'] not found`,
		`syntax error`,
		`Cannot redeclare ` + function,
		`Cannot declare class [\w\\]+`,
		`(?:Division|Modulo) by zero`,
		`Unsupported operand types: \w+ \S{1,2} \w+`,
		function + `: Argument #\d+(?: \(\$\w+\))? must be of type [\w\\|?]+, [\w\\]+ (?:given|returned)`,
		`(?:` + function + `: )?\([0-9A-Z]{5}/\d{4}\)(?:: (?:` + system + `|` + database + `))?`,
		`(?:` + function + `: )?[Ff]ailed to open stream: ` + system,
		`(?:` + function + `: )?Write of \d+ bytes failed with errno=\d+ ` + system,
		`Failed opening(?: required)?(?: '` + source + `\.(?:php|inc|phtml)')?`,
		`Write failed: No space left on device \(28\)`,
		`SQLSTATE\[[0-9A-Z]{5}\](?: \[\d{1,5}\])?(?::? (?:` + system + `|` + database + `|General error(?:: \d+)?|Base table or view not found(?:: \d+)?|Column not found(?:: \d+)?|Syntax error or access violation(?:: \d+)?|Integrity constraint violation(?:: \d+)?))*`,
		`cURL error \d+(?:: (?:Could not resolve host:? [\w.-]+|Failed to connect to [\w.-]+ port \d+|(?:Connection|Operation) timed out))?`,
		`Could not resolve host:? [\w.-]+`,
		`Failed to connect to [\w.-]+ port \d+`,
		`(?:php_network_getaddresses: )?getaddrinfo(?: for [\w.-]+)? failed: ` + system,
		`Redis server(?: [\w.:-]+)? went away|read error on connection(?: to [\w.:-]+)?|NOAUTH Authentication required|WRONGPASS|LOADING Redis is loading the dataset in memory|MISCONF|OOM command not allowed|max number of clients reached`,
		`No suitable servers found|marked as crashed|password authentication failed|could not connect to server`,
		`The stream or file "` + source + `" could not be opened(?: in append mode)?`,
		`\(using password: (?:YES|NO)\)`,
		system, database,
	}, "|"))

	// entry: начало записи самого Apache - модуль, ошибка системы, номер.
	entry = regexp.MustCompile(`^(?:\[[\w-]*:?\w+\] )?(?:\((?:EAI )?-?\d+\)[^:\[]*: )?(AH\d{5}: )?`)
	// lucid: в этих записях только настройка сервера и наша же страница.
	lucid = regexp.MustCompile(`^AH0(?:0052|0124|0128|0130|0161|0288|0484|0485|0898: DNS lookup|0940|0957|1067|1070|1075|1102|1110|1167|1170|1276|1264|1620|1630|1797|2454|2811|3490|003[257]|0132|0529)\b` +
		`|^(?:End of script output before headers: [\w.-]+|script '/[^']*' not found or unable to stat|Primary script unknown|Unable to open primary script: /.*\(Permission denied\)|ModSecurity: Access denied with (?:code \d+|connection close)(?: \(phase \d\))?(?: \[id "\d+"\])?)$`)
	badHeader = regexp.MustCompile(`^(AH0(?:2429|2430): Response header )'.*'( .*contains invalid characters, aborting request)$`)
	accessOf  = regexp.MustCompile(`^/[^:]*: `)

	// amiss: в каком файле настроек ошибка. broken: что о ней сказал Apache.
	amiss  = regexp.MustCompile(`^(?:(?:httpd|apache2|` + source + `): )?(?:(?:AH00526: )?Syntax error on line \d+ of [^:]+:\s*)+`)
	broken = regexp.MustCompile(`^(?:` + strings.Join([]string{
		`Invalid command '(?:</?)?(?:[A-Za-z][A-Za-z_]{0,39}|\*\*\*)>?', perhaps misspelled or defined by a module not included in the server configuration`,
		`[A-Z]\w+: file '` + source + `' does not exist or is empty`,
		`[A-Z]\w+ (?:not allowed (?:here|in \.htaccess files|in <\w+> context)|takes [a-z ]+ arguments?)`,
		`<\/?[A-Z]\w+> (?:not allowed here|was not closed\.?|directive requires additional arguments|cannot occur within <\w+> section)`,
		`Expected </\w+> (?:but saw </\w+>|before end of configuration)`,
		`ProxyPass URL must be absolute`,
		`DocumentRoot '` + source + `' is not a directory, or is not readable`,
		`Cannot load ` + source + ` into server(?:: ` + source + `)?(?:: cannot open shared object file)?(?:: No such file or directory)?`,
		`Cannot define multiple Listeners on the same IP:port`,
		`(?:Include/IncludeOptional: )?Could not open (?:configuration file|directory|config directory) ` + source + `: (?:` + system + `)`,
		// Имя директивы Apache ставит в начало сам, а дальше идет то, что ему не понравилось.
		`(?:Proxy|Rewrite|SSL|Auth|Require|Header|RequestHeader|Redirect|Alias|Script|CustomLog|LogFormat|LogLevel|ErrorLog|ErrorDocument|Directory|Server|Document|Listen|VirtualHost|SetEnv|SetHandler|Allow|Options|Include|LoadModule|Illegal option)[A-Za-z]*:?`,
	}, "|") + `)`)
	starting = regexp.MustCompile(`^AH0(?:0072|0023|2291|2297|2561|2562|2564|2565|2568|2572)\b`)
)

// hushed оставляет от слов приложения вид ошибки, известные сообщения PHP и баз, файл и строку. root - папка сайта.
func hushed(s, root string) string {
	head := spoke.FindString(s)
	said, at := s[len(head):], ""
	if i := strings.LastIndex(said, " in "+root+"/"); root != "" && i >= 0 && line.MatchString(said[i+len(" in "+root+"/"):]) {
		said, at = said[:i], said[i:] // в пути к сайту бывает и пробел
	} else if loc := where.FindStringIndex(said); loc != nil {
		said, at = said[:loc[0]], said[loc[0]:]
	}
	return head + sieve(said, known) + at
}

// sieve: от текста остаются только куски, которые узнал re.
func sieve(s string, re *regexp.Regexp) string {
	var b strings.Builder
	gap := func(g string) {
		if strings.Trim(g, " :;,.()") == "" {
			b.WriteString(g)
			return
		}
		if b.Len() > 0 {
			b.WriteString(" ")
		}
		b.WriteString("*** ")
	}
	end := 0
	for _, at := range re.FindAllStringIndex(s, -1) {
		gap(s[end:at[0]])
		b.WriteString(s[at[0]:at[1]])
		end = at[1]
	}
	gap(s[end:])
	return strings.TrimRight(b.String(), " ")
}

// official: запись самого Apache. Целиком - только та, где нет ничего от посетителя: имя, cookie и адрес Apache пишет как есть.
func official(s string) string {
	m := entry.FindStringSubmatchIndex(s)
	head, said := s[:m[1]], s[m[1]:]
	coded := said
	if m[2] >= 0 {
		head, coded = s[:m[2]], s[m[2]:]
	}
	switch {
	case lucid.MatchString(coded):
		return s
	case badHeader.MatchString(coded):
		return head + badHeader.ReplaceAllString(coded, "$1***$2")
	case strings.HasPrefix(head, "[core:alert]"):
		file := accessOf.FindString(said)
		return head + file + directive(said[len(file):])
	}
	return strings.TrimRight(s[:m[1]]+"***", " ")
}

// refused: почему Apache не запустился. Недовольный настройкой, он повторяет ее, а там бывают и пароли.
func refused(s string) string {
	if s == "" {
		return ""
	}
	if at := amiss.FindString(s); at != "" {
		return at + directive(s[len(at):])
	}
	if m := entry.FindStringSubmatchIndex(s); m[2] >= 0 {
		if starting.MatchString(s[m[2]:]) {
			return s
		}
		return official(s)
	}
	return directive(s)
}

// directive: сообщение о плохой строке настроек без самой строки.
func directive(s string) string {
	said := broken.FindString(s)
	if rest := strings.Trim(s[len(said):], " .!:"); rest == "" {
		return s
	}
	return strings.TrimLeft(said+" ***", " ")
}
