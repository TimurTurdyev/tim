package why

import (
	"cmp"
	"fmt"
	"maps"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/TimurTurdyev/tim/internal/srvinfo"
	"github.com/TimurTurdyev/tim/internal/ui"
)

const (
	// manySwitches: столько раз в секунду процесс засыпает и просыпается, только если обменивается мелкими вопросами. Когда
	// он ждет одного долгого ответа, переключений единицы.
	manySwitches = 40
	// naps: пауза в коде сайта - это один долгий сон. Кто засыпает чаще стольких раз в секунду, чего-то ждет и проверяет.
	naps = 5
	// sentLong: вопрос задан дольше назад - значит, это один долгий ответ, а не много коротких.
	sentLong = 100 * time.Millisecond
	// manyFaults: столько страниц памяти в секунду с диска читает только тот, кому памяти не хватает.
	manyFaults = 300
	// swapped: столько страниц вернулось из подкачки, что дело в ней, а не в случайной.
	swapped = 500
	// enoughTicks: по меньшему числу снимков о странице не судим.
	enoughTicks = 3
)

// oneThread: программы, где страницы собирает один главный поток. Занят он - ждут все.
var oneThread = []string{"node", "MainThread", "deno", "bun"}

// services: как назвать службу, чьего ответа ждет страница. Второе - для письма клиенту.
var services = map[string][2]string{
	"mysql": {"базу MySQL", "базу данных"}, "pgsql": {"базу PostgreSQL", "базу данных"}, "mongo": {"базу MongoDB", "базу данных"}, "redis": {"Redis", "хранилище данных"},
	"memcached": {"Memcached", "хранилище данных"}, "search": {"поиск (Sphinx или Manticore)", "поиск"}, "elastic": {"Elasticsearch", "поиск"}, "mail": {"почтовый сервер", "почтовый сервер"},
}

// holding: что держит страницу. words - для письма клиенту: что происходит и что сделать.
type holding struct {
	key, text string
	words     [2]string
	share     int // сколько снимков из ticks об этом
	ticks     int
	shares    map[string]int
	tick      srvinfo.WhyTick // один из них
}

// sighted: съемка узнала наш запрос. Верим ей, только если она длилась столько же, сколько ждал ответа tim.
func (j *judge) sighted() bool {
	x, last := j.w.Watch, cmp.Or(j.Tries.Around, j.Tries.Again)
	left := last != nil && last.Stop != "" // tim ушел, не дождавшись ответа
	if (x.End != srvinfo.WatchOurs || left && x.Kept) && (x.End != srvinfo.WatchKept || !left) {
		return false
	}
	return len(x.Ticks) >= enoughTicks && j.direct() && (last == nil || left || x.Lasted >= last.First-time.Second)
}

// held: чем был занят наш запрос.
func (j *judge) held() (holding, bool) {
	if !j.sighted() {
		return holding{}, false
	}
	return j.weigh(j.w.Watch), true
}

// keeper: у кого из приложений сайта стоял наш запрос, если это показала съемка.
func (j *judge) keeper() (addr string) {
	at := j.w.Watch.Where
	if at == "" || !j.sighted() {
		return ""
	}
	for _, b := range j.w.Backends {
		to := strings.TrimPrefix(b.Addr, "unix:")
		_, port := split(to)
		if _, p := split(at); to != at && (port == "" || port != p || strings.HasPrefix(at, "/")) {
			continue
		}
		if addr != "" && addr != to {
			return ""
		}
		addr = to
	}
	return addr
}

// weigh: что чаще всего видно в снимках.
func (j *judge) weigh(x srvinfo.WhyWatch) holding {
	n, of, sample := map[string]int{}, len(x.Ticks), map[string]srvinfo.WhyTick{}
	served := map[string]int{}
	for _, t := range x.Ticks {
		if (t.With != "" || t.Program != "") && !slices.Contains([]string{srvinfo.Asleep, srvinfo.RedisLock, srvinfo.Locked, srvinfo.Child}, t.Doing) {
			served[t.Doing]++
		}
	}
	chatty := ""
	for _, name := range slices.Sorted(maps.Keys(served)) {
		if chatty == "" || served[name] > served[chatty] {
			chatty = name
		}
	}
	many := map[int]bool{} // процессы, которые хотя бы раз отвечали сразу многим
	for _, t := range x.Ticks {
		many[t.PID] = many[t.PID] || t.Doing == srvinfo.Shared
	}
	var first, last srvinfo.WhyTick
	for i, t := range x.Ticks {
		if many[t.PID] {
			t.Doing = srvinfo.Shared
		}
		what := t.Doing
		if i > 0 {
			p := x.Ticks[i-1]
			if dt := (t.At - p.At).Seconds(); p.PID == t.PID && t.PID > 0 && dt > 0 {
				switch often := float64(t.Switches-p.Switches) / dt; {
				case t.Doing == srvinfo.Asleep && often > naps && t.With != "":
					what = srvinfo.RedisLock
				case t.Doing == srvinfo.Asleep && often > naps:
					what = "naps"
				case chatty != "" && often > manySwitches && (t.Doing == srvinfo.OnCPU || t.Doing == chatty && t.Sent < sentLong):
					what = "many"
				}
			}
		}
		if t.PID > 0 {
			if first.PID != t.PID {
				first = t
			}
			last = t
		}
		if n[what]++; n[what] == 1 || sample[what].With == "" {
			sample[what] = t
		}
	}
	if sample["many"].Doing != chatty {
		for _, t := range x.Ticks {
			if t.Doing == chatty {
				sample["many"] = t
			}
		}
	}
	top := ""
	for _, k := range slices.Sorted(maps.Keys(n)) {
		if top == "" || n[k] > n[top] {
			top = k
		}
	}
	h := holding{share: n[top], ticks: of, shares: n, tick: sample[top]}
	dt := (last.At - first.At).Seconds()
	busy := 0.0 // сколько процессора процесс получил
	if dt > 0 {
		busy = (last.CPU - first.CPU).Seconds() / dt
		if x.System.SwappedBack > swapped && (x.System.Memory < 0 || x.System.Memory > 0.05) && float64(last.Faults-first.Faults)/dt > manyFaults {
			h.key, h.text = "slow-memory", "Серверу не хватает памяти, и он держит часть ее на диске"
			h.words, h.share = [2]string{"На сервере не хватает памяти", "освободить память или добавить ее"}, of
			return h
		}
	}
	j.name(&h, top, chatty, busy)
	return h
}

// name: чего ждет страница, словами.
func (j *judge) name(h *holding, top, chatty string, busy float64) {
	t, app := h.tick, h.tick.Name
	with := t.With
	if t.Program != "" {
		with = strings.TrimSpace(t.Program + " " + with)
	}
	set := func(key, text, said, todo string) { h.key, h.text, h.words = key, text, [2]string{said, todo} }
	php := strings.HasPrefix(app, "php-fpm")
	switch {
	case top == srvinfo.Queued:
		j.line(h)
	case top == srvinfo.Elsewhere:
		where := "на другом сервере (" + with + ")"
		if j.here(with) || slices.ContainsFunc(j.w.Boxes, func(b srvinfo.WhyBox) bool { return slices.Contains(b.Addrs, bareHost(with)) }) {
			where = "в контейнере (" + with + ")"
		}
		set("slow-app", "Ее собирает приложение "+where+", и чего ждет оно, отсюда не видно", "Программа, которая собирает страницы, отвечает долго", "выяснить, что ее задерживает")
	case top == srvinfo.Dialing && t.PID == 0:
		set("slow-dial", j.web()+" не может соединиться с приложением "+with, "Сервер не может соединиться с программой, которая собирает страницы", "проверить ее и связь с ней")
	case top == srvinfo.Dialing:
		set("slow-dial", "Страница не может соединиться с "+with, "Страница долго и безуспешно соединяется с другим сервисом", "проверить этот сервис и связь с ним")
	case t.Threads > 1 && !php, top == srvinfo.Shared: // чем занят один поток из многих, снаружи не узнать
		if busy > 0.7 && slices.Contains(oneThread, app) {
			set("slow-cpu", "Приложение "+app+" все это время считало, и остальные запросы ждали", "Программа, которая собирает страницы, долго считает", "найти, что она считает")
			return
		}
		text := "Ее собирает приложение " + app + ", и чего ждет оно"
		if to := j.keeper(); to != "" && j.oneOf() { // это может быть и служба входа, страниц она не собирает
			text = "Запрос держит программа " + app + " на " + to + ", и чего ждет она"
		}
		if t.Threads < 2 && busy > 0.5 {
			j.fact(fmt.Sprintf("Процессор %s занимал %d%% времени, но он отвечает сразу многим, и ради чьей страницы считал, не видно", app, int(busy*100)))
		}
		set("slow-app", text+", снаружи не видно", "Программа, которая собирает страницы, отвечает долго", "выяснить, что ее задерживает")
	case top == "many":
		s := services[chatty]
		if s[0] == "" {
			s = [2]string{with, "другой сервис"}
		}
		if strings.HasPrefix(with, "/") || strings.Contains(with, " /") { // по сокету в файле не видно, когда задан вопрос
			set("slow-many", "Страница очень много раз подряд спрашивает "+s[0]+" или получает очень большой ответ", "Страница запрашивает слишком много данных", "сократить то, что она запрашивает")
			return
		}
		set("slow-many", "Страница спрашивает "+s[0]+" очень много раз подряд, помалу", "Страница очень много раз обращается за данными", "сократить число обращений")
	case top == srvinfo.OnCPU && busy < 0.5 && j.w.Watch.System.CPU > 0.9:
		set("slow-starved", "Серверу не хватает процессора: он занят другим", "Серверу не хватает мощности", "выяснить, что занимает процессор")
	case top == srvinfo.OnCPU:
		set("slow-cpu", "Страница все это время считает сама, никого не ждет", "Программа сайта долго считает, собирая страницу", "найти, что она считает")
	case services[top][0] != "":
		s := services[top]
		set("slow-"+top, "Страница ждет "+s[0], "Страница долго ждет "+s[1], "выяснить, что "+map[bool]string{true: "ее", false: "его"}[strings.HasPrefix(s[1], "базу")]+" задерживает")
	case top == "dns":
		set("slow-dns", "Страница ждет DNS: сервер спрашивает адрес чужого сайта у "+bareHost(with)+" и не дожидается", "Сервер долго ищет адрес другого сервиса", "проверить настройку DNS на сервере")
	case top == srvinfo.Itself:
		set("slow-self", "Страница сама открывает сайт на этом же сервере, свой или соседний, и ждет ответа", "Страница обращается к сайту на этом же сервере и долго ждет ответа", "проверить, к чему она обращается")
	case top == srvinfo.Outer && t.Program == "" && (t.With == "" || strings.HasPrefix(t.With, "/")):
		set("slow-service", strings.TrimSpace("Страница ждет ответа другой программы на этом же сервере "+t.With), "Страница долго ждет другую программу на сервере", "проверить ее")
	case top == srvinfo.Outer && t.Program != "":
		set("slow-service", "Страница ждет ответа "+t.Program+" на этом же сервере ("+t.With+")", "Страница долго ждет другую программу на сервере", "проверить ее")
	case top == srvinfo.Outer:
		set("slow-service", "Страница ждет ответа чужого сервиса "+with, "Страница долго ждет ответа от другого сервиса", "проверить этот сервис и связь с ним")
	case top == srvinfo.Asleep:
		set("slow-sleep", "В коде сайта стоит пауза", "Программа сайта сама делает паузу", "проверить, зачем она нужна")
	case top == "naps":
		set("slow-wait", "Страница чего-то ждет и раз за разом это проверяет, а чего, не видно", "Страница долго чего-то ждет", "выяснить, чего")
	case top == srvinfo.RedisLock:
		set("slow-lock", "Страница ждет, пока другой запрос освободит замок в Redis", "Страница ждет, пока закончится другой запрос", "выяснить, какой")
	case top == srvinfo.Session:
		set("slow-session", "Страница ждет, пока другой запрос освободит сессию", "Страница ждет, пока закончится другой запрос", "проверить работу с сессиями")
	case top == srvinfo.Locked:
		set("slow-lock", "Страница ждет файл в папке "+with+", его держит другой процесс", "Страница ждет, пока другая программа освободит файл", "выяснить, кто его держит")
	case top == srvinfo.Child:
		set("slow-child", strings.TrimSpace("Страница запустила другую программу и ждет ее: "+t.Program), "Страница запускает другую программу и долго ее ждет", "проверить эту программу")
	case top == srvinfo.OnDisk:
		set("slow-disk", "Страница ждет диск", "Сервер долго читает данные с диска", "проверить диск")
	case top == srvinfo.ToClient:
		set("slow-send", "Страница уже собрана и долго уходит посетителю", "", "")
	default:
		set("slow-app", "Чего ждет "+app+", не видно", "", "")
	}
}

// line: наш запрос больше всего стоял в очереди. Говорим и о том, кто ее держит.
func (j *judge) line(h *holding) {
	x := j.w.Watch
	busy, all, held := 0, 0, 0
	for _, q := range x.Queue {
		busy, all, held = max(busy, q.Busy), max(all, q.All), max(held, q.Held)
	}
	switch {
	case all > 0 && held*2 > all:
		h.key = "slow-held"
		h.text = fmt.Sprintf("Запрос ждет очереди, хотя процессы приложения простаивают: их держат открытые соединения с %s (keepalive)", j.web())
		h.words = [2]string{"Программы, которые собирают страницы, свободны, но сервер не передает им запросы", "поправить настройку соединений"}
		return
	case all > 0 && busy >= all:
		h.text = "Запрос ждет очереди: заняты все " + ui.Count(all, "процесс", "процесса", "процессов") + " приложения"
	default:
		h.text = "Запрос стоит в очереди: приложение не берет его в работу"
	}
	h.key, h.words = "slow-queue", [2]string{"Программы, которые собирают страницы, не берут новые запросы, и те ждут очереди", "выяснить, что их занимает"}
	sum, top := 0, ""
	for _, k := range slices.Sorted(maps.Keys(x.Busy)) {
		if sum += x.Busy[k]; top == "" || x.Busy[k] > x.Busy[top] {
			top = k
		}
	}
	if sum >= enoughTicks && x.Busy[top]*2 > sum {
		what := ""
		switch s := services[top]; {
		case s[0] != "":
			what = "ждут " + s[0]
		case top == srvinfo.OnCPU:
			what = "считают"
		case top == srvinfo.Asleep:
			what = "стоят на паузе в коде сайта"
		case top == srvinfo.Outer, top == srvinfo.Dialing:
			what = "ждут чужой сервис"
		}
		if what != "" {
			h.text += ". Чаще всего процессы " + what
			j.fact(fmt.Sprintf("Чем заняты процессы: в %d проверках из %d они %s", x.Busy[top], sum, what))
		}
	}
	if x.Pool.Max > 0 {
		j.fact(fmt.Sprintf("Предел пула PHP %s: pm.max_children = %d", x.Pool.Name, x.Pool.Max))
	}
}

// line: улика словами. Адресов посетителей и страниц в ней нет.
func (h holding) seen() string {
	t := h.tick
	who := "запрос"
	if t.PID > 0 {
		who = t.Name + " " + strconv.Itoa(t.PID)
	}
	what := map[string]string{srvinfo.Queued: "ждет в очереди к процессам приложения", srvinfo.OnCPU: "считает", srvinfo.OnDisk: "ждет диск", srvinfo.Asleep: "стоит на паузе", srvinfo.Dialing: "соединяется",
		srvinfo.Session: "ждет сессию", srvinfo.RedisLock: "ждет замок в Redis", srvinfo.Locked: "ждет файл в папке", srvinfo.Child: "ждет программу", srvinfo.ToClient: "отдает ответ", srvinfo.Shared: "обслуживает этот запрос"}[t.Doing]
	if what == "" {
		what = "ждет ответа"
		if t.With+t.Program == "" {
			what = "занят этим запросом"
		}
	}
	out := fmt.Sprintf("%s %s", who, what)
	if with := strings.TrimSpace(t.Program + " " + t.With); with != "" {
		out += ": " + with
	}
	return fmt.Sprintf("%s, в %d снимках из %d", out, h.share, h.ticks)
}

func bareHost(addr string) string { host, _ := split(addr); return host }
