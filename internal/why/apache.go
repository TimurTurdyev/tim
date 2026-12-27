package why

import (
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/TimurTurdyev/tim/internal/srvinfo"
)

// apacheSigns: приметы Apache. Его ошибки узнаются по номерам AH и по имени модуля в начале, у nginx такого нет.
var apacheSigns = []sign{
	{re: regexp.MustCompile(`\((?:2|111)\)[^:]*: AH0(?:0957|2454)\b`), key: "backend"},
	{re: regexp.MustCompile(`\(11\)[^:]*: AH0(?:0957|2454)\b`), key: "busy", text: "Все процессы приложения заняты, очередь полна"},
	{re: regexp.MustCompile(`\(13\)[^:]*: AH0(?:0957|2454)\b`), key: "socket", text: "{web} не пускают к приложению: нет прав на сокет"},
	{re: regexp.MustCompile(`AH0(?:0957|2454)\b`), key: "upstream", text: "{web} не достучался до приложения"},
	{re: regexp.MustCompile(`AH00898: DNS lookup failure for`), key: "lookup", text: "{web} не нашел адрес приложения: такого имени нет в DNS"},
	{re: regexp.MustCompile(`\(70007\)[^:]*: AH01(?:075|102|110)\b`), key: "slow", text: "Приложение не успевает ответить"},
	{re: regexp.MustCompile(`AH01(?:067|075|102|110)\b`), key: "broke", text: "Приложение оборвало ответ"},
	{re: regexp.MustCompile(`AH0(?:0940|1167|1170)\b`), key: "pool", text: "{web} считает все адреса приложения сбойными и временно ничего им не передает"},
	{re: regexp.MustCompile(`^\[core:alert\] /\S+: `), key: "htaccess", text: "Ошибка в файле .htaccess, и {web} не отдает страницу"},
	{re: regexp.MustCompile(`AH00124\b`), key: "rewrite", text: "Правила перенаправления внутри сайта ходят по кругу"},
	{re: regexp.MustCompile(`AH01620\b`), key: "authfile", text: "Страница закрыта паролем, а файла с паролями {web} открыть не может"},
	{re: regexp.MustCompile(`^\[\w+:error\] .*End of script output before headers|AH01070\b|AH0(?:2429|2430)\b`), key: "reply", text: "Программа сайта ответила не по правилам, и {web} ее ответ не принял"},
	{re: regexp.MustCompile(`^\[security2:error\] ModSecurity: Access denied`), key: "waf", text: "Запрос не пропустила защита ModSecurity"},
	{re: regexp.MustCompile(`\(13\)Permission denied: AH00(?:035|132|529)\b|^\[proxy_fcgi:error\] Unable to open primary script: .*\(Permission denied\)`), key: "perm", text: "{web} не может прочитать файлы сайта: нет прав"},
	{re: regexp.MustCompile(`AH0003[27]\b`), key: "link", text: "В папке сайта ссылка, по которой {web} пройти не может"},
	{re: regexp.MustCompile(`AH01(?:630|797)\b`), key: "rule", text: "Доступ закрыт правилом в настройках {web}"},
	{re: regexp.MustCompile(`AH01276\b`), key: "noindex", text: "В папке сайта нет главной страницы"},
	{re: regexp.MustCompile(`AH00(?:161|288|484|485)\b|AH03490\b`), key: "limit", text: "{web} достиг предела соединений"},
	{re: regexp.MustCompile(`AH00052\b`), key: "crash", text: "Процесс {web} падает, пока готовит страницу"},
}

// apacheCodes: чем Apache отвечает после такой ошибки. Обрыв и ожидание по HTTP/2 доходят до посетителя кодом 500.
var apacheCodes = map[string][]int{
	"backend": {503}, "busy": {503}, "socket": {503}, "upstream": {503}, "pool": {503},
	"lookup": {500, 502}, "slow": {500, 502, 503, 504}, "broke": {500, 502, 503},
	"htaccess": {500}, "rewrite": {500}, "authfile": {500}, "reply": {500}, "link": {403}, "perm": {403},
}

var (
	timedOut   = regexp.MustCompile(`(?i)timed out`)
	deniedTo   = regexp.MustCompile(`AH01(?:630|797): .*client denied by server configuration: (/.*[^/])$`)
	triedNames = regexp.MustCompile(`No matching DirectoryIndex \(([\w./, -]+)\)`)
	deniedWith = regexp.MustCompile(`Access denied with code (\d+)`)
	portTaken  = regexp.MustCompile(`AH00072: .*:(\d+)\b`)
	// confish: Apache не запустился именно из-за настройки, а не из-за места, памяти или чужого порта.
	confish = regexp.MustCompile(`AH00526|[Ss]yntax error|SSL|AH02\d{3}|DocumentRoot|Cannot access directory|Cannot load|Cannot define`)
)

// apacheFits: то же, что fits, для ошибок Apache. known=false - решает общее правило.
func (j *judge) apacheFits(key string, e srvinfo.WhyError) (ok, known bool) {
	if j.w.Web != srvinfo.Apache {
		return false, false
	}
	status := j.r.Status
	if e.App && j.kind != code { // страницу, которая упала или пожаловалась, Apache все равно отдал бы
		return j.kind == hang && timedOut.MatchString(whole(e)), true
	}
	switch key {
	case "waf":
		m := deniedWith.FindStringSubmatch(e.Text)
		return m != nil && m[1] == strconv.Itoa(status) || m == nil && j.kind == cut, true
	case "backend", "busy", "socket", "upstream", "pool":
		// Код отказа заменяет страница ошибки, если она сама упала.
		over := status >= 500 && slices.ContainsFunc(j.mine(), func(e srvinfo.WhyError) bool { return e.Late })
		return (over || slices.Contains(apacheCodes[key], status)) && !j.bypassed(e.Addr), true
	case "slow":
		return slices.Contains(apacheCodes[key], status) || j.kind == hang, true
	case "broke":
		return slices.Contains(apacheCodes[key], status) || j.kind == cut, true
	case "limit":
		return false, true // об этом говорит crowded, по очереди на 443
	case "crash":
		return j.kind == cut, true
	}
	if codes, ok := apacheCodes[key]; ok {
		return slices.Contains(codes, status), true
	}
	return false, false
}

// apacheSign: что у Apache устроено иначе, чем в общем sign. done - ответ уже дан.
func (j *judge) apacheSign(s *sign, e srvinfo.WhyError) (done bool) {
	if j.w.Web != srvinfo.Apache {
		return false
	}
	switch s.key {
	case "rule":
		// Папки нет - Apache отказывает уже на том куске пути, который есть.
		if m := deniedTo.FindStringSubmatch(whole(e)); j.w.Lost.Root.Missing() && m != nil && strings.HasPrefix(j.w.Root+"/", m[1]+"/") {
			return j.noRoot()
		}
	case "noindex":
		return j.wrongIndex(e)
	case "waf":
		if j.a.Outage == nil {
			return j.say("waf-here", s.text+", а получают ли такой отказ другие, не видно")
		}
	case "upstream":
		if j.packed(e.Addr) {
			return j.say("busy", "Все процессы приложения заняты, очередь полна")
		}
	}
	return false
}

// wrongIndex: Apache не нашел главную страницу. Она бывает и на месте, только он ищет другую.
func (j *judge) wrongIndex(e srvinfo.WhyError) bool {
	var names []string
	if m := triedNames.FindStringSubmatch(e.Text); m != nil {
		names = strings.FieldsFunc(m[1], func(r rune) bool { return r == ',' || r == ' ' })
	}
	other := slices.DeleteFunc(slices.Clone(j.w.Index), func(s string) bool { return slices.Contains(names, s) })
	switch {
	case names == nil || j.w.Entries <= 0:
		return false
	case len(j.w.Index) > len(other):
		return j.say("index-back", "Главной страницы в папке сайта не было, а сейчас она на месте")
	case len(other) > 0:
		return j.say("index-off", "Главная страница "+other[0]+" на месте, но Apache ее не ищет: в DirectoryIndex указано "+strings.Join(names, ", "))
	}
	j.deeper()
	return j.say("index-lost", "В папке сайта есть файлы, но нет главной страницы: Apache искал "+strings.Join(names, ", "))
}

// bypassed: соединиться с addr не вышло, но Apache перешел к другому адресу того же приложения, и ответ пришел оттуда.
func (j *judge) bypassed(addr string) bool {
	mine := j.mine()
	host, port := split(addr)
	return slices.ContainsFunc(j.peers(addr), func(a string) bool {
		h, p := split(a)
		if a == addr || j.silent(a) || slices.ContainsFunc(mine, func(e srvinfo.WhyError) bool { return e.Addr == a }) {
			return false
		}
		return j.silent(addr) || p != port || !loop(h) || !loop(host) // localhost и 127.0.0.1 - один адрес
	})
}

// outcome: чем кончился запрос. Раз отказал сам Apache, предупреждения PHP ни при чем, а то, что PHP писал после отказа, - это
// уже страница ошибки.
func (j *judge) outcome(list []srvinfo.WhyError) (kept, aside []srvinfo.WhyError) {
	if j.w.Web != srvinfo.Apache {
		return list, nil
	}
	own, passed := false, false
	for _, e := range list {
		if i := signOf(e); !e.App && i >= 0 {
			fits := j.fits(signs[i].key, e)
			own, passed = own || fits, passed || !fits && j.bypassed(e.Addr)
		}
	}
	for _, e := range list {
		if e.App && (e.Late && (own || !passed) || own && !fatal.MatchString(whole(e))) {
			aside = append(aside, e)
		} else {
			kept = append(kept, e)
		}
	}
	return kept, aside
}

// packed: по адресу addr ждет больше соединений, чем там помещается, приложение их не разбирает.
func (j *judge) packed(addr string) bool {
	return slices.ContainsFunc(j.w.Backends, func(b srvinfo.WhyBackend) bool { return b.Addr == addr && b.Full })
}

// swamped: отдать запрос некуда, все очереди полны. Apache об этом не пишет, он молча ждет.
func (j *judge) swamped() bool {
	if j.w.Web != srvinfo.Apache || j.kind != hang && (j.r.Status < 503 || j.r.Status > 504) || len(j.w.Backends) == 0 ||
		slices.ContainsFunc(j.w.Backends, func(b srvinfo.WhyBackend) bool { return !b.Full }) {
		return false
	}
	addr := strings.TrimPrefix(j.w.Backends[0].Addr, "unix:")
	j.a.Proof = &Proof{Line: "в очереди к " + addr + " больше соединений, чем в ней помещается", Source: "ss", At: j.w.Now}
	return j.say("busy", "Все процессы приложения заняты, очередь полна")
}

// crowded: соединение на 443 приняло ядро, а Apache до него не дошел: заняты все его процессы. О пределе он пишет один раз
// за всю работу, поэтому время этой строки ни о чем не говорит.
func (j *judge) crowded() bool {
	if j.w.Web != srvinfo.Apache || !j.w.WebOn || j.holder() != "" || j.w.Queue == 0 {
		return false
	}
	j.a.Proof = &Proof{Line: "на порту 443 ждут соединения, которые " + j.web() + " не принял: " + strconv.Itoa(j.w.Queue), Source: "ss", At: j.w.Now}
	for _, e := range j.w.Errors {
		if i := signOf(e); i >= 0 && signs[i].key == "limit" {
			j.fact(j.web() + " записал в " + stamp(e.Last, j.a.Asked) + ": " + e.Text)
			return j.say("limit", about(signs[i].text, j.web())+", новые ждут очереди")
		}
	}
	return j.say("limit", j.web()+" не успевает принимать соединения")
}

// likely: то, что похоже на причину, но что это наш запрос, не доказать. Незаконченные запросы в журнал не попадают, у PHP
// бывает свой журнал без клиента, и о падении процесса Apache тоже пишет без него.
func (j *judge) likely() bool {
	if j.w.Web == srvinfo.Apache && j.kind == hang && !j.reached() {
		j.fact("Apache пишет о запросе, только когда ответ готов: пока страница собирается, в журнале ее нет")
		for _, b := range j.w.Backends {
			if b.State == "listen" && b.Waits > 0 {
				j.a.Proof = &Proof{Line: "сейчас ждут ответа от " + strings.TrimPrefix(b.Addr, "unix:") + ": " + strconv.Itoa(b.Waits), Source: "ss", At: j.w.Now}
				j.say("slow", "Приложение приняло запросы и не отвечает")
				j.a.Sure = Near
				return true
			}
		}
	}
	best := -1
	var by srvinfo.WhyError
	near, _ := survivors(slices.DeleteFunc(slices.Clone(j.w.Errors), func(e srvinfo.WhyError) bool { return e.Mine && !e.Late || !j.recent(e.Last) }))
	for _, e := range near {
		if i := signOf(e); i >= 0 && (best < 0 || i < best) && (e.Near || e.Late || signs[i].key == "crash") && j.fits(signs[i].key, e) {
			best, by = i, e
		}
	}
	if best < 0 {
		return false
	}
	j.sign(signs[best], by)
	source := "журнал ошибок " + j.web()
	if by.App && !by.Late {
		source = "журнал PHP"
	}
	j.a.Proof, j.a.Sure = &Proof{Line: by.Text, Source: source, At: by.Last}, Near
	return true
}

// emerged: последнее, что было с веб-сервером, - неудачный запуск, и причина известна.
func (j *judge) emerged(e srvinfo.WhyEvent) bool {
	return j.w.Emerg.Text != "" && (e.Kind == srvinfo.StartFailed || e.Kind == srvinfo.Failed) && e.At.Sub(j.w.Emerg.At).Abs() < slack
}

// taken: Apache не запустился, потому что его порт занял кто-то другой.
func (j *judge) taken() bool {
	m := portTaken.FindStringSubmatch(j.w.Emerg.Text)
	e, _ := j.last(j.w.WebUnit + ".service")
	if m == nil || j.w.WebOn || !j.emerged(e) {
		return false
	}
	j.a.Who = All
	j.since(e.At)
	text := j.web() + " не запустился: порт " + m[1] + " занят"
	if by := j.holder(); by != "" && m[1] == "443" {
		text += ", его держит " + by
	}
	j.a.Proof = &Proof{Line: srvinfo.Redact(j.w.Emerg.Text), Source: "журнал " + j.web(), At: j.w.Emerg.At}
	return j.say("port-taken", text)
}
