package sites

import (
	"cmp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/TimurTurdyev/tim/internal/audit"
	"github.com/TimurTurdyev/tim/internal/domaudit"
	"github.com/TimurTurdyev/tim/internal/inspect"
	"github.com/TimurTurdyev/tim/internal/level"
	"github.com/TimurTurdyev/tim/internal/netinfo"
	"github.com/TimurTurdyev/tim/internal/oneoff"
	"github.com/TimurTurdyev/tim/internal/ui"
	"github.com/TimurTurdyev/tim/report"
)

// Плитки обзора по порядку. У каждой один хозяин: разовая проверка, разбор домена или аудит.
const (
	TileSite   = "site"
	TileCert   = "cert"
	TileDomain = "domain"
	TileMail   = "mail"
	TileDNS    = "dns"
	TileGuard  = "guard"
	TilePorts  = "ports"
	TileLists  = "lists"
	TileSpeed  = "speed"
	TileSEO    = "seo"
	TileTech   = "tech"
	TileNames  = "names"
)

// areaPorts: замечания об открытых портах, одно слово у tim domain и tim audit.
const areaPorts = "порты"

// notGuard: о чем аудит тоже говорит, но к безопасности это не относится.
var notGuard = []string{"скорость", "доставка", "ссылки", "индексация", "страница"}

var tileOrder = []string{TileSite, TileCert, TileDomain, TileMail, TileDNS, TileGuard, TilePorts, TileLists, TileSpeed, TileSEO, TileTech, TileNames}

// Tile: одна плитка обзора - о чем, что узнали и насколько это плохо.
type Tile struct {
	ID    string       `json:"id"`
	Title string       `json:"title"`
	Level report.Level `json:"level"`
	Value string       `json:"value"`
	Note  string       `json:"note,omitempty"`
}

// HostRow: сервер домена для таблицы обзора. Ports - порты словами или почему их нет.
type HostRow struct {
	IP      string       `json:"ip"`
	PTR     string       `json:"ptr,omitempty"`
	Role    string       `json:"role"`
	Owner   string       `json:"owner,omitempty"`
	ASN     string       `json:"asn,omitempty"`
	Prefix  string       `json:"prefix,omitempty"`
	Country string       `json:"country,omitempty"`
	City    string       `json:"city,omitempty"`
	CDN     bool         `json:"cdn,omitempty"`
	Hosts   int          `json:"hosts,omitempty"`
	Ports   []int        `json:"ports,omitempty"`
	Blank   string       `json:"blank,omitempty"` // почему портов нет: "не спрашивали" и "ничего не видно" - разное
	Runs    []string     `json:"runs,omitempty"`
	CVE     int          `json:"cve,omitempty"`
	Level   report.Level `json:"level"`
	Note    string       `json:"note,omitempty"`
}

// MovedRow: где имена стояли раньше.
type MovedRow struct {
	IP      string   `json:"ip"`
	Names   []string `json:"names"`
	Owner   string   `json:"owner,omitempty"`
	Country string   `json:"country,omitempty"`
	PTR     string   `json:"ptr,omitempty"`
}

// Overview: что отчет дает странице "Все о сайте". Scheme - данные схемы, те же, что у карты в браузере.
type Overview struct {
	Tiles   []Tile           `json:"tiles"`
	Fixes   []report.Finding `json:"fixes,omitempty"`
	Marks   []Mark           `json:"marks,omitempty"`
	Servers []HostRow        `json:"servers,omitempty"`
	Events  []Event          `json:"events,omitempty"`
	Since   time.Time        `json:"since,omitzero"` // с какого дня идет история
	Moved   []MovedRow       `json:"moved,omitempty"`
	Scheme  any              `json:"scheme,omitempty"`
	Notes   []string         `json:"notes,omitempty"` // откуда порты и чего данные не значат
	Owns    []string         `json:"owns,omitempty"`  // о чем отчет знает лучше других: их замечания о том же лишние
}

// OverviewOf: часть обзора из отчета tim domain или tim audit; у других отчетов ее нет.
func OverviewOf(r *report.Report) *Overview {
	if r == nil {
		return nil
	}
	switch d := r.Data.(type) {
	case domainData:
		return domainOverview(d)
	case *audit.Report:
		return auditOverview(d)
	}
	return nil
}

func auditOverview(r *audit.Report) *Overview {
	var holes []report.Finding
	worst := level.OK
	for _, f := range r.Findings {
		if f.Level >= level.Warn && !slices.Contains(notGuard, f.Area) {
			holes, worst = append(holes, f), max(worst, f.Level)
		}
	}
	t := Tile{TileGuard, "Безопасность", worst, "дыр не видно", "проверок " + strconv.Itoa(len(r.Checked))}
	if r.Guard != nil && len(holes) == 0 {
		t.Level, t.Value, t.Note = level.Info, "сайт не виден", "ответила защита "+r.Guard.Name
	}
	if n := len(holes); n > 0 {
		t.Value, t.Note = ui.Count(n, "замечание", "замечания", "замечаний"), holes[0].Text
	}
	return &Overview{Tiles: []Tile{t}, Fixes: r.Findings}
}

func domainOverview(d domainData) *Overview {
	rep := d.Report
	out := &Overview{Fixes: slices.Concat(domainFindings(rep), mailTodo(rep, d.about.mail)), Events: d.History, Since: d.since}
	for _, m := range rep.Moved {
		out.Moved = append(out.Moved, MovedRow{m.IP, m.Names, m.AS.Owner(), m.Country, m.PTR})
	}
	if len(rep.Hosts) == 0 {
		out.Tiles = []Tile{registrationTile(d.about)}
		return out
	}
	out.Tiles = []Tile{registrationTile(d.about), mailTile(rep, d.about.mail), dnsTile(rep), portsTile(rep), listsTile(rep), techTile(rep), namesTile(rep)}
	out.Marks = marks(rep, d.about.mail)
	if out.Tiles[1].Level != level.Skip {
		out.Owns = append(out.Owns, oneoff.AreaMail)
	}
	if len(portFindings(rep)) > 0 {
		out.Owns = append(out.Owns, areaPorts)
	}
	for _, a := range rep.Addrs {
		out.Servers = append(out.Servers, serverRow(rep, a))
	}
	slices.SortStableFunc(out.Servers, func(a, b HostRow) int { return cmp.Compare(serverRank(a), serverRank(b)) })
	if s := portsNote(rep); s != "" {
		out.Notes = append(out.Notes, strings.Replace(s, scanHint, "", 1))
	}
	out.Scheme = domaudit.SchemeData(rep)
	return out
}

func registrationTile(about domainAbout) Tile {
	t := Tile{ID: TileDomain, Title: "Домен", Level: level.Skip, Value: "не узнали"}
	if about.regErr != nil {
		t.Note = ui.Plain(ui.ShortErr(about.regErr))
	}
	d := about.reg
	if d == nil {
		return t
	}
	var notes []string
	if !d.Expires.IsZero() {
		days := ui.DaysUntil(d.Expires, time.Now())
		_, t.Level = deadline(d.Expires, time.Now())
		if t.Value = "до " + d.Expires.Format("02.01.2006"); t.Level == level.Skip {
			t.Level = level.OK
		}
		if notes = append(notes, "осталось "+ui.Count(days, "день", "дня", "дней")); days <= 0 {
			notes[0] = ui.Expired(days)
		}
	} else {
		t.Value = "зарегистрирован"
	}
	if d.Registrar != "" {
		notes = append(notes, d.Registrar)
	}
	if y := registered(d); y != "" {
		notes = append(notes, "с "+y+" года")
	}
	t.Note = strings.Join(notes, ", ")
	return t
}

func mailTile(rep *domaudit.Report, m *inspect.Mail) Tile {
	t := Tile{ID: TileMail, Title: "Почта", Level: level.Skip, Value: "не узнали"}
	if m == nil {
		return t
	}
	verdict, reasons := m.Verdict()
	t.Level = verdict
	switch {
	case m.NullMX:
		t.Level, t.Value = level.Info, "не принимает"
	case verdict == level.Skip:
		t.Note = strings.Join(reasons, ", ")
		return t
	case verdict == level.OK:
		t.Value = "настроена верно"
	default:
		t.Value = strings.Join(reasons, ", ")
	}
	var notes []string
	if len(m.MX) > 0 {
		name, _, _ := strings.Cut(m.MX[0], " ")
		notes = append(notes, name)
	}
	for _, a := range rep.Addrs {
		if len(a.MX) > 0 && a.Back == domaudit.No {
			notes, t.Level = append(notes, "обратное имя не сходится"), max(t.Level, level.Warn)
			break
		}
	}
	t.Note = strings.Join(notes, ", ")
	return t
}

func dnsTile(rep *domaudit.Report) Tile {
	t := Tile{ID: TileDNS, Title: "DNS", Level: level.OK}
	if len(rep.NS) == 0 {
		t.Level, t.Value = level.Skip, "не узнали"
		if !slices.Contains(rep.Unanswered, "NS") {
			t.Level, t.Value = level.Warn, "серверов нет"
		}
		return t
	}
	nets, sure := nsNets(rep)
	t.Value = ui.Count(len(rep.NS), "сервер", "сервера", "серверов")
	switch {
	case sure:
		t.Value += " в " + ui.Count(nets, "сети", "сетях", "сетях")
	case nets > 1:
		t.Value += " минимум в " + ui.Count(nets, "сети", "сетях", "сетях")
	}
	if len(rep.NS) == 1 || sure && nets == 1 && !nsEdge(rep) {
		t.Level = level.Warn
	}
	t.Note = strings.Join(zoneWords(rep), ", ")
	return t
}

// nsNets: в скольких сетях стоят серверы имен. Провайдер упал вместе с сетью - упал и домен. sure - сеть известна у
// каждого адреса, иначе их может быть и больше. IPv4 и IPv6 одного сервера - одно место, поэтому IPv6 считается, только
// если другого нет.
func nsNets(rep *domaudit.Report) (nets int, sure bool) {
	seen := map[string]bool{}
	sure = !slices.ContainsFunc(rep.NS, func(s domaudit.Server) bool { return s.Unanswered })
	four := slices.ContainsFunc(rep.Addrs, func(a domaudit.Addr) bool { return len(a.NS) > 0 && netinfo.IsIPv4(a.IP) })
	for _, a := range rep.Addrs {
		switch {
		case len(a.NS) == 0 || four && !netinfo.IsIPv4(a.IP):
		case a.AS.Prefix == "":
			sure = false
		default:
			seen[a.AS.Prefix] = true
		}
	}
	return len(seen), sure && len(seen) > 0
}

// nsEdge: серверы имен у сети раздачи: один ее адрес живет во многих местах сразу.
func nsEdge(rep *domaudit.Report) bool {
	return slices.ContainsFunc(rep.Addrs, func(a domaudit.Addr) bool { return len(a.NS) > 0 && a.CDN })
}

// zoneWords: защита зоны словами. Чего не узнали, о том так и сказано.
func zoneWords(rep *domaudit.Report) []string {
	z := rep.Zone
	if z == nil {
		return nil
	}
	var out []string
	for _, s := range []struct {
		name string
		got  domaudit.Setting
	}{{"CAA", z.CAA}, {"DNSSEC", z.DNSSEC}} {
		out = append(out, s.name+" "+settingWord(s.got))
	}
	return append(out, "IPv6 "+settingWord(z.IPv6))
}

func settingWord(s domaudit.Setting) string {
	return map[string]string{domaudit.Yes: "есть", domaudit.No: "нет", domaudit.Unsure: "не узнали"}[s.State]
}

// portsTile: только серверы самого домена. Чужие почта и DNS - в таблице.
func portsTile(rep *domaudit.Report) Tile {
	t := Tile{ID: TilePorts, Title: "Порты", Level: level.Skip, Value: "не спрашивали"}
	var open []int
	known, own, checked, cve := false, 0, 0, 0
	for _, a := range rep.Addrs {
		if !a.Own {
			continue
		}
		own++
		known = known || a.Checked || a.Scanned
		if a.Checked {
			checked++
		}
		open = append(open, a.Ports()...)
		if a.Services != nil {
			cve += len(a.Services.CVE)
		}
	}
	slices.Sort(open)
	open = slices.Compact(open)
	switch risky := portFindings(rep); {
	case own == 0:
		t.Value, t.Note = "за CDN", "настоящего сервера снаружи не видно"
	case len(risky) > 0:
		t.Level, t.Value, t.Note = level.Bad, "открыто лишнее", risky[0].Text
	case !known:
	case len(open) == 0 && checked == own:
		t.Level, t.Value, t.Note = level.OK, "открытых не нашлось", "tim проверил сам"
	case len(open) == 0 && checked > 0:
		t.Level, t.Value, t.Note = level.Info, "открытых не нашлось", "проверено адресов: "+strconv.Itoa(checked)+" из "+strconv.Itoa(own)
	case len(open) == 0:
		t.Value, t.Note = "данных нет", "сканеры Shodan этих адресов не видели"
	default:
		t.Level, t.Value = level.Info, "открыто "+strconv.Itoa(len(open))
		t.Note = ui.Clip(portList(open), 40)
		if cve > 0 {
			t.Level, t.Note = level.Warn, t.Note+", уязвимостей по версии "+strconv.Itoa(cve)
		}
	}
	return t
}

func listsTile(rep *domaudit.Report) Tile {
	t := Tile{ID: TileLists, Title: "Черные списки", Level: level.Skip, Value: "не спрашивали"}
	var listed, silent []string
	asked := 0
	for _, a := range rep.Addrs {
		in, unknown := a.Listed()
		asked += len(a.Lists) - len(unknown)
		for _, z := range in {
			listed = append(listed, a.IP+" в "+z)
		}
		for _, z := range unknown {
			if !slices.Contains(silent, z) {
				silent = append(silent, z)
			}
		}
	}
	switch {
	case len(listed) > 0:
		t.Level, t.Value, t.Note = level.Bad, "адрес в списке", strings.Join(cut(listed, 2), ", ")
	case asked > 0:
		t.Level, t.Value = level.OK, "чисто"
		if len(silent) > 0 {
			t.Note = "не ответил " + strings.Join(silent, ", ")
		}
	case len(silent) > 0:
		t.Value, t.Note = "не узнали", "не ответили "+strings.Join(silent, ", ")
	}
	return t
}

// techTile: на чем стоит сам сайт.
func techTile(rep *domaudit.Report) Tile {
	t := Tile{ID: TileTech, Title: "Технологии", Level: level.Skip, Value: "не видно"}
	var found []string
	add := func(s string) {
		if s = strings.TrimSpace(s); s != "" && !slices.Contains(found, s) {
			found = append(found, s)
		}
	}
	for _, h := range rep.Hosts {
		if h.Name == rep.Domain || h.Name == "www."+rep.Domain {
			add(h.Engine)
			add(h.Server)
		}
	}
	if len(found) > 0 {
		t.Level, t.Value = level.Info, ui.Clip(strings.Join(found, ", "), 40)
	}
	var counters []string
	for _, x := range rep.Trackers {
		if !slices.Contains(counters, x.Kind) {
			counters = append(counters, x.Kind)
		}
	}
	t.Note = strings.Join(counters, ", ")
	return t
}

func namesTile(rep *domaudit.Report) Tile {
	t := Tile{ID: TileNames, Title: "Поддомены", Level: level.Info, Value: ui.Count(len(rep.Hosts), "имя", "имени", "имен")}
	nets, dead := domaudit.Networks(rep), 0
	t.Note = ui.Count(len(rep.Addrs), "адрес", "адреса", "адресов") + ", " + ui.Count(len(nets), "сеть", "сети", "сетей")
	for _, h := range rep.Hosts {
		if h.Takeover != nil {
			t.Level, t.Note = level.Bad, h.Name+" можно захватить"
			return t
		}
		if h.Silent() {
			dead++
		}
	}
	if dead > 0 {
		t.Note += ", молчат " + strconv.Itoa(dead)
	}
	return t
}

// mailTodo: что сделать с почтой - теми же словами, что tim mail.
func mailTodo(rep *domaudit.Report, m *inspect.Mail) []report.Finding {
	var out []report.Finding
	if m == nil || len(rep.Hosts) == 0 {
		return nil
	}
	for _, f := range mailFixes(rep.Domain, m) {
		out = append(out, report.Finding{Area: oneoff.AreaMail, Level: f.Level, Text: f.Part + ": " + f.Do, Fix: f.Record})
	}
	for _, a := range rep.Addrs {
		if len(a.MX) == 0 {
			continue
		}
		if a.Back == domaudit.No {
			out = append(out, report.Finding{Area: oneoff.AreaMail, Level: level.Warn, Subject: a.IP, Text: "обратное имя почтового сервера " + a.IP + " не ведет обратно",
				Why: "Gmail и Яндекс чаще отклоняют письма с таких адресов", Fix: "у хозяина адреса поставить PTR " + a.MX[0]})
		}
		if in, _ := a.Listed(); len(in) > 0 {
			out = append(out, report.Finding{Area: oneoff.AreaMail, Level: level.Bad, Subject: a.IP, Text: a.IP + " в черных списках: " + strings.Join(in, ", "),
				Why: "письма с этого адреса отклоняют", Fix: "найти, кто слал спам, и подать на исключение на сайте списка"})
		}
	}
	return out
}

// serverRank: сначала серверы сайта, потом почта и DNS.
func serverRank(s HostRow) int {
	switch {
	case s.Hosts > 0:
		return 0
	case strings.HasPrefix(s.Role, "почта"):
		return 1
	}
	return 2
}

func serverRow(rep *domaudit.Report, a domaudit.Addr) HostRow {
	out := HostRow{IP: a.IP, PTR: a.PTR, Role: roleOf(a), Owner: ownerText(a), ASN: a.AS.ASN, Prefix: a.AS.Prefix, Country: a.Country, City: a.City, CDN: a.CDN,
		Hosts: len(a.Hosts), Ports: a.Ports(), Runs: a.Answers(), Level: level.Skip}
	if a.Services != nil {
		out.CVE = len(a.Services.CVE)
	}
	if len(out.Ports) == 0 {
		switch {
		case a.Internal:
			out.Blank = "внутренний адрес"
		case a.CDN:
			out.Blank = "узел CDN"
		case a.Checked:
			out.Blank = "открытых не нашлось"
		case a.Scanned:
			out.Blank = "сканеры не видели"
		default:
			out.Blank = "не спрашивали"
		}
	}
	for _, f := range portFindings(rep) {
		if f.Subject == a.IP {
			out.Level, out.Note = f.Level, f.Text
			return out
		}
	}
	if in, _ := a.Listed(); len(in) > 0 {
		out.Level, out.Note = level.Bad, "в черных списках: "+strings.Join(in, ", ")
	}
	return out
}

// roleOf: зачем домену этот сервер.
func roleOf(a domaudit.Addr) string {
	var out []string
	if len(a.Hosts) > 0 {
		out = append(out, "сайт")
	}
	if len(a.MX) > 0 {
		out = append(out, "почта")
	}
	if len(a.NS) > 0 {
		out = append(out, "DNS")
	}
	return strings.Join(out, ", ")
}
