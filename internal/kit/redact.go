package kit

import (
	"context"
	"errors"
	"net/netip"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

const (
	keyChars   = `[\p{L}\p{N}_.\-]*`
	secretLong = `(?:password|passwd|passphrase|pwd|secret|token|credentials?|api[_\-]?key|access[_\-]?key(?:[_\-]?id)?|private[_\-]?key|signing[_\-]?key|encryption[_\-]?key|sess(?:ion)?[_\-]?id|signature|jwt|пароль|токен|секрет)`
	secretTail = `(?:[_\-]?(?:key|hash|value|old|new|base64|confirm(?:ation|ed)?|repeat|again|current|plain|encrypted|[0-9]+))?`
	// Короткие слова - только целой частью имени: DB_PASS, но не bypass.
	secretName = `(?:` + keyChars + secretLong + secretTail + `|(?:` + keyChars + `[_.\-])?(?:pass|pw|auth|sid|session)|` + keyChars + `(?-i:[a-z0-9](?:Pass|Pw|Auth|Sid|Session)))`
	headerName = `(?:` + keyChars + `[_.\-])?(?:authorization|cookie2?)`
	nameStart  = `(?im)(?:^|[^\p{L}\p{N}_.\-])`
	closing    = "(?:\\\\*[\"'`])?\\]?"
)

var (
	reKey     = regexp.MustCompile(nameStart + `(` + secretName + `|` + headerName + `)(` + closing + `)[ \t]*(=>|:=|==|=|:)`)
	reFlag    = regexp.MustCompile(nameStart + `--?` + secretName + `[ \t]+`)
	reNamed   = regexp.MustCompile(`(?i)["']?\b(?:name|key)["']?\s*:\s*["']?(` + secretName + `|` + headerName + `)["']?\s*,?\s*["']?\bvalue["']?\s*:[ \t]*`)
	reTag     = regexp.MustCompile(`(?i)<(?:[\w.\-]+:)?` + secretName + `(?:\s[^<>]*)?>\s*(?:<!\[CDATA\[([^\]]+)|([^<]+))`)
	reSQL     = regexp.MustCompile(`(?i)\b(?:identified\s+by|password)\s+(')`)
	rePEM     = regexp.MustCompile(`-----BEGIN [A-Z0-9 ]*PRIVATE KEY(?: BLOCK)?-----(?s:.*?)(?:-----END [A-Z0-9 ]*PRIVATE KEY(?: BLOCK)?-----|\z)`)
	reScheme  = regexp.MustCompile(`(?i)\b(bearer|basic)[ \t]+([\w.~+/=\-]{6,})`)
	reCurl    = regexp.MustCompile(`\bcurl\b[^\n]*?\s(?:-u|--user)[ =]*(["']?)[^\s:"']+:`)
	reURL     = regexp.MustCompile("(?i)\\b([a-z][a-z0-9+.\\-]*)://([^\\s\"'`<>\\\\]+)")
	reDSN     = regexp.MustCompile(`[\w.\-]+:([^\s"']+)@(?:tcp|unix)\(`)
	reKnown   = regexp.MustCompile(`\beyJ[\w\-]{5,}\.[\w\-]+(?:\.[\w\-]*){1,3}|\bgh[a-z]_\w{20,}|\bgithub_pat_\w{20,}|\bglpat-[\w\-]{16,}|\bxox[a-z]-[\w\-]{10,}|\b(?:AKIA|ASIA)[0-9A-Z]{16}\b|\b[srp]k[_\-][\w\-]{16,}|\bAIza[\w\-]{30,}|\bnpm_\w{30,}|\bhf_\w{30,}|\bSG\.[\w\-]{16,}\.[\w\-]{16,}|\b[0-9]{8,10}:[\w\-]{35}\b`)
	reMail    = regexp.MustCompile(`[\p{L}\p{N}._%+\-]*[\p{L}\p{N}_+\-](?:@|%40)(?:[\p{L}\p{N}][\p{L}\p{N}\-]*\.)+\p{L}[\p{L}\p{N}\-]*\p{L}`)
	reAsset   = regexp.MustCompile(`(?i)@[0-9]+x\.\p{L}+$`)
	reV6      = regexp.MustCompile(`[0-9A-Fa-f]*:[0-9A-Fa-f:.]*[0-9A-Fa-f:](?:%[\w.\-]+)?`)
	reV4      = regexp.MustCompile(`[0-9]+(?:\.[0-9]+)+`)
	reProduct = regexp.MustCompile(`(?:\bv|[A-Z][A-Za-z]+/)$`)
	reMasked  = regexp.MustCompile(`\[(SECRET|EMAIL|IP)-([0-9]{1,6})\]`)

	coverKinds = []struct{ opt, tag, title string }{{"keep-secrets", "SECRET", "Секреты"}, {"keep-mail", "EMAIL", "Почта"}, {"keep-ip", "IP", "IP-адреса"}}
)

// cover: кусок текста, который надо скрыть. key - по чему узнаются повторы, wrap - кавычки, которые нужны вокруг метки.
type cover struct {
	from, to, kind int
	key, wrap      string
}

func redactText(ctx context.Context, q Request) (Result, error) {
	s := q.Text
	var list []cover
	var kept []string
	for kind, k := range coverKinds {
		if q.on(k.opt) {
			kept = append(kept, strings.Replace(strings.ToLower(k.title), "ip-", "IP-", 1))
			continue
		}
		var found []cover
		switch kind {
		case 0:
			found = findSecrets(s)
		case 1:
			found = findMail(s)
		case 2:
			found = findAddresses(s)
		}
		list = join(list, found)
		if ctx.Err() != nil {
			return Result{}, stopped(ctx)
		}
	}
	if len(kept) == len(coverKinds) {
		return Result{}, errors.New("выбери, что скрывать")
	}
	next := make([]int, len(coverKinds)) // метки, которые уже есть в тексте, заново не выдаются
	for _, m := range reMasked.FindAllStringSubmatch(s, -1) {
		n, _ := strconv.Atoi(m[2])
		for i, k := range coverKinds {
			if k.tag == m[1] {
				next[i] = max(next[i], n)
			}
		}
	}
	type name struct {
		kind int
		key  string
	}
	names := map[name]string{}
	total, unique := make([]int, len(coverKinds)), make([]int, len(coverKinds))
	var b strings.Builder
	at := 0
	for _, c := range list {
		id := name{c.kind, c.key}
		if names[id] == "" {
			next[c.kind]++
			unique[c.kind]++
			names[id] = "[" + coverKinds[c.kind].tag + "-" + itoa(next[c.kind]) + "]"
		}
		total[c.kind]++
		b.WriteString(s[at:c.from])
		b.WriteString(c.wrap + names[id] + c.wrap)
		at = c.to
	}
	b.WriteString(s[at:])
	r := Result{Text: b.String(), File: &File{Name: "clean.txt"}}
	for i, k := range coverKinds {
		if !q.on(k.opt) {
			r.Facts = append(r.Facts, Fact{Key: k.title, Value: plural(total[i], "замена", "замены", "замен") + ", разных " + itoa(unique[i])})
		}
	}
	if len(list) == 0 {
		r.Notes = append(r.Notes, note("warn", "Ничего не найдено. Это не значит, что скрывать нечего: просмотри текст сам"))
	} else {
		r.Notes = append(r.Notes, note("warn", "Просмотри результат перед отправкой: секрет без имени или в незнакомом виде программа не узнает"))
	}
	if len(kept) > 0 {
		r.Notes = append(r.Notes, note("warn", "Не проверялись и остались как есть: %s", strings.Join(kept, ", ")))
	}
	return r, nil
}

// join добавляет найденное, если место еще не занято более важным видом.
func join(list, more []cover) []cover {
	out := make([]cover, 0, len(list)+len(more))
	i := 0
	for _, c := range more {
		for i < len(list) && list[i].to <= c.from {
			out = append(out, list[i])
			i++
		}
		if i == len(list) || c.to <= list[i].from {
			out = append(out, c)
		}
	}
	return append(out, list[i:]...)
}

func findSecrets(s string) []cover {
	var list []cover
	add := func(from, to int, wrap string) {
		if from < 0 || to <= from {
			return
		}
		v := s[from:to]
		if wrap != "" { // в кавычках или в env это может быть и пароль
			switch strings.ToLower(v) {
			case "null", "none", "nil", "true", "false", "undefined":
				return
			}
		}
		if m := reMasked.FindStringIndex(v); m != nil && m[0] == 0 && m[1] == len(v) {
			return
		}
		list = append(list, cover{from: from, to: to, wrap: wrap})
	}
	each := func(re *regexp.Regexp, do func(m []int)) {
		for _, m := range re.FindAllStringSubmatchIndex(s, -1) {
			do(m)
		}
	}
	around, spare := &quotes{s: s}, 16*MaxText
	done := 0 // внутри уже закрытого значения без кавычек второй раз до его конца не идем
	each(reKey, func(m []int) {
		name, wrap := strings.ToLower(s[m[2]:m[3]]), s[m[4]:m[5]]
		if s[m[6]:m[7]] == ":" && m[1] < len(s) && s[m[1]] == ':' {
			return // Token::new
		}
		header := strings.HasSuffix(name, "authorization") || strings.HasSuffix(name, "cookie") || strings.HasSuffix(name, "cookie2")
		if m[1] < done && !opens(s, m[1]) {
			return
		}
		q, depth := around.near(m[2])
		whole := header || s[m[6]:m[7]] == ":" && leads(s, m[2])
		field := m[2] > 0 && (s[m[2]-1] == '?' || s[m[2]-1] == '&')
		from, to, bare := secretValue(s, m[1], valueKind{whole: whole, fold: header, field: field, json: strings.ContainsAny(wrap, `"'`) && !strings.HasSuffix(wrap, "]"), quote: q, depth: depth, line: m[2], apart: m[1] < done, spare: &spare})
		if bare {
			wrap = strings.Repeat(`\`, depth) + wrap[len(wrap)-1:]
		} else {
			wrap = ""
		}
		add(from, to, wrap)
		done = max(done, to)
	})
	around = &quotes{s: s}
	each(reFlag, func(m []int) {
		if m[1] < len(s) && s[m[1]] != '-' {
			q, depth := around.near(m[1])
			from, to, _ := secretValue(s, m[1], valueKind{quote: q, depth: depth, line: m[1], spare: &spare})
			add(from, to, "")
		}
	})
	done = 0
	each(reNamed, func(m []int) {
		if m[1] < done {
			return
		}
		wrap := strings.Trim(s[m[0]:m[0]+1], "nNkK")
		from, to, bare := secretValue(s, m[1], valueKind{whole: wrap == "", json: wrap != "", line: m[0] + strings.LastIndex(strings.ToLower(s[m[0]:m[1]]), "value"), spare: &spare})
		if !bare {
			wrap = ""
		}
		add(from, to, wrap)
		done = max(done, to)
	})
	each(reTag, func(m []int) {
		if m[2] >= 0 {
			add(m[2], m[3], "")
		} else {
			v := strings.TrimSpace(s[m[4]:m[5]])
			from := m[4] + strings.Index(s[m[4]:m[5]], v)
			add(from, from+len(v), "")
		}
	})
	each(reSQL, func(m []int) {
		from, to, _ := secretValue(s, m[2], valueKind{line: m[2], spare: &spare})
		add(from, to, "")
	})
	each(rePEM, func(m []int) { add(m[0], m[1], "") })
	each(reScheme, func(m []int) {
		v := s[m[4]:m[5]]
		if strings.EqualFold(s[m[2]:m[3]], "basic") {
			if b, err := decode64(v); err != nil || !strings.Contains(string(b), ":") {
				return
			}
		} else if !strings.ContainsAny(v, "0123456789.") {
			return
		}
		add(m[4], m[5], "")
	})
	around = &quotes{s: s}
	each(reCurl, func(m []int) {
		q, depth := around.near(m[1])
		from, to, _ := secretValue(s, m[1], valueKind{quote: q, depth: depth, line: m[1], spare: &spare})
		if q := s[m[2]:m[3]]; q != "" {
			from, to = m[1], until(s, m[1], q)
		}
		add(from, to, "")
	})
	each(reURL, func(m []int) {
		from, to := userinfo(strings.ToLower(s[m[2]:m[3]]), s[m[4]:m[5]])
		add(m[4]+from, m[4]+to, "")
	})
	each(reDSN, func(m []int) { add(m[2], m[3], "") })
	each(reKnown, func(m []int) { add(m[0], m[1], "") })

	slices.SortStableFunc(list, func(a, b cover) int { return a.from - b.from })
	out := list[:0]
	for _, c := range list {
		if n := len(out); n > 0 && c.from < out[n-1].to {
			out[n-1].to = max(out[n-1].to, c.to)
			continue
		}
		out = append(out, c)
	}
	for i := range out {
		out[i].key = s[out[i].from:out[i].to]
	}
	return out
}

// userinfo: пароль в адресе после ://. В нем самом могут быть незакодированные @ и /.
func userinfo(scheme, rest string) (from, to int) {
	host := strings.IndexAny(rest+"/", "/?#")
	colon := strings.IndexByte(rest[:host], ':')
	at := strings.LastIndexByte(rest[:host], '@')
	if at < 0 && (colon < 0 || strings.Trim(rest[colon+1:host], "0123456789") == "") {
		return 0, 0
	}
	tail := len(rest)
	if at >= 0 {
		tail = strings.IndexByte(rest+"?", '?')
	}
	for n := host; n < tail; n++ {
		if rest[n] == '@' && rest[n-1] != '/' {
			at = n
		}
	}
	web := scheme == "http" || scheme == "https"
	switch {
	case at < 0:
		return 0, 0
	case colon < 0 || colon > at:
		if web {
			return 0, at
		}
		return 0, 0
	case web && (colon+1 == at || rest[colon+1:at] == "x-oauth-basic"):
		return 0, colon
	}
	return colon + 1, at
}

func findMail(s string) []cover {
	var list []cover
	for _, m := range reMail.FindAllStringIndex(s, -1) {
		v := s[m[0]:m[1]]
		if reAsset.MatchString(v) || strings.HasPrefix(v, "git@") && strings.HasPrefix(s[m[1]:], ":") {
			continue
		}
		list = append(list, cover{from: m[0], to: m[1], kind: 1, key: strings.ToLower(strings.Replace(v, "%40", "@", 1))})
	}
	return list
}

func findAddresses(s string) []cover {
	var six, four []cover
	inside := func(from, to int) bool { // часть слова или длинного номера
		return from > 0 && (letter(s[from-1]) || s[from-1] == '.') || to < len(s) && letter(s[to])
	}
	for _, m := range reV6.FindAllStringIndex(s, -1) {
		// К адресу через двоеточие прилипают имя слева и слово справа: source:2001:db8::1:error.
		left, right := m[0]+strings.IndexByte(s[m[0]:m[1]], ':')+1, m[0]+strings.LastIndexByte(s[m[0]:m[1]], ':')
		for _, at := range [][2]int{{m[0], m[1]}, {m[0], right}, {left, m[1]}, {left, right}} {
			if at[0] >= at[1] || inside(at[0], at[1]) {
				continue
			}
			v := s[at[0]:at[1]]
			a, err := netip.ParseAddr(v)
			if err != nil || v == "::" || strings.Count(v, ":") < 3 && !strings.ContainsAny(v, "0123456789") {
				continue
			}
			six = append(six, cover{from: at[0], to: at[1], kind: 2, key: a.Unmap().String()})
			break
		}
	}
	for _, m := range reV4.FindAllStringIndex(s, -1) {
		a, err := netip.ParseAddr(s[m[0]:m[1]])
		if err != nil || inside(m[0], m[1]) || reProduct.MatchString(s[max(0, m[0]-24):m[0]]) {
			continue
		}
		four = append(four, cover{from: m[0], to: m[1], kind: 2, key: a.String()})
	}
	return join(six, four)
}
