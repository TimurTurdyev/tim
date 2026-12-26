package why

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/TimurTurdyev/tim/internal/reach"
	"github.com/TimurTurdyev/tim/internal/srvinfo"
)

// Что держит медленную страницу. Верим съемке, только если узнали свой запрос и смотрели на него до конца.
func TestSlowly(t *testing.T) {
	took := func(d time.Duration) *reach.Result {
		r := opened()
		r.First = d
		return r
	}
	const app = "php-fpm8.2"
	at := func(n int, t srvinfo.WhyTick) (out []srvinfo.WhyTick) {
		for i := range n {
			t.At = time.Duration(i+1) * 200 * time.Millisecond
			out = append(out, t)
		}
		return out
	}
	mysql := srvinfo.WhyTick{PID: 72, Name: app, Threads: 1, Doing: "mysql", With: "/run/mysqld/mysqld.sock", Program: "mariadbd"}
	remote := srvinfo.WhyTick{PID: 72, Name: app, Threads: 1, Doing: "mysql", With: "203.0.113.5:3306"}
	work := srvinfo.WhyTick{PID: 72, Name: app, Threads: 1, Doing: srvinfo.OnCPU}
	line := srvinfo.WhyTick{Doing: srvinfo.Queued}
	// grow: счетчики процесса растут от снимка к снимку.
	grow := func(ticks []srvinfo.WhyTick, cpu time.Duration, faults, switches int) []srvinfo.WhyTick {
		for i := range ticks {
			ticks[i].CPU, ticks[i].Faults, ticks[i].Switches = time.Duration(i)*cpu, i*faults, i*switches
		}
		return ticks
	}
	for name, c := range map[string]struct {
		again, around time.Duration
		set           func(w *srvinfo.Why)
		key, sure     string
		say, not      string
	}{
		"ждет базу": {4 * time.Second, 0, func(w *srvinfo.Why) { w.Watch.Ticks = at(18, mysql) },
			"slow-mysql", Seen, "Страница ждет базу MySQL", "много раз"},
		"много мелких запросов": {4 * time.Second, 0, func(w *srvinfo.Why) {
			w.Watch.Ticks = grow(append(at(9, mysql), at(18, work)[9:]...), 40*time.Millisecond, 0, 60)
		}, "slow-many", Seen, "много раз подряд спрашивает базу MySQL или получает очень большой", "Страница ждет"},
		"считает сама": {4 * time.Second, 0, func(w *srvinfo.Why) { w.Watch.Ticks = grow(at(18, work), 190*time.Millisecond, 0, 1) },
			"slow-cpu", Seen, "считает сама", "не хватает"},
		"процессора не дали": {4 * time.Second, 0, func(w *srvinfo.Why) {
			w.Watch.Ticks, w.Watch.System.CPU = grow(at(18, work), 40*time.Millisecond, 0, 1), 0.99
		}, "slow-starved", Seen, "не хватает процессора", "считает сама"},
		"памяти не хватает": {4 * time.Second, 0, func(w *srvinfo.Why) {
			w.Watch.Ticks, w.Watch.System = grow(at(18, mysql), 0, 200, 0), srvinfo.WhySystem{SwappedBack: 9000, Memory: 0.4}
		}, "slow-memory", Seen, "не хватает памяти", "ждет базу"},
		"очередь за чужим сервисом": {4 * time.Second, 0, func(w *srvinfo.Why) {
			w.Watch.Ticks, w.Watch.Busy = append(at(15, line), at(18, work)[15:]...), map[string]int{srvinfo.Outer: 60, "mysql": 9}
			w.Watch.Queue, w.Watch.Pool = []srvinfo.WhyQueue{{Waiting: 3, Busy: 5, All: 5}}, srvinfo.WhyPool{Name: "www", Max: 5}
		}, "slow-queue", Seen, "заняты все 5 процессов приложения. Чаще всего процессы ждут чужой сервис", "простаивают"},
		"очередь при свободных": {4 * time.Second, 0, func(w *srvinfo.Why) {
			w.Watch.Ticks, w.Watch.Queue = at(18, line), []srvinfo.WhyQueue{{Waiting: 1, Busy: 1, Held: 4, All: 5}}
		}, "slow-held", Seen, "keepalive", "заняты все"},
		"очередь, а кто ее держит, не видно": {4 * time.Second, 0, func(w *srvinfo.Why) {
			w.Watch.Ticks, w.Watch.Queue = at(18, line), []srvinfo.WhyQueue{{Waiting: 1, Busy: 1, All: 5}}
		}, "slow-queue", Seen, "не берет его в работу", "keepalive"},
		"много запросов по сети": {4 * time.Second, 0, func(w *srvinfo.Why) { w.Watch.Ticks = grow(at(18, remote), time.Millisecond, 0, 60) },
			"slow-many", Seen, "базу MySQL очень много раз подряд, помалу", "большой ответ"},
		"один большой ответ по сети": {4 * time.Second, 0, func(w *srvinfo.Why) {
			w.Watch.Ticks = grow(at(18, remote), time.Millisecond, 0, 60)
			for i := range w.Watch.Ticks {
				w.Watch.Ticks[i].Sent = time.Duration(i+1) * 200 * time.Millisecond
			}
		}, "slow-mysql", Seen, "Страница ждет базу MySQL", "много раз"},
		"замок в Redis": {4 * time.Second, 0, func(w *srvinfo.Why) {
			w.Watch.Ticks = grow(at(18, srvinfo.WhyTick{PID: 72, Name: app, Threads: 1, Doing: srvinfo.Asleep, With: "/run/redis.sock", Program: "redis-server"}), 0, 0, 8)
		}, "slow-lock", Seen, "замок в Redis", "пауза"},
		"пауза, а Redis просто открыт": {4 * time.Second, 0, func(w *srvinfo.Why) {
			w.Watch.Ticks = at(18, srvinfo.WhyTick{PID: 72, Name: app, Threads: 1, Doing: srvinfo.Asleep, With: "/run/redis.sock", Program: "redis-server"})
		}, "slow-sleep", Seen, "стоит пауза", "замок"},
		"java считает для всех": {4 * time.Second, 0, func(w *srvinfo.Why) {
			w.Watch.Ticks = grow(at(18, srvinfo.WhyTick{PID: 40, Name: "java", Threads: 80, Doing: srvinfo.Outer}), 180*time.Millisecond, 0, 9)
		}, "slow-app", Seen, "чего ждет оно, снаружи не видно", "считал"},
		"node считает": {4 * time.Second, 0, func(w *srvinfo.Why) {
			w.Watch.Ticks = grow(at(18, srvinfo.WhyTick{PID: 40, Name: "node", Threads: 11, Doing: srvinfo.OnCPU}), 180*time.Millisecond, 0, 9)
		}, "slow-cpu", Seen, "остальные запросы ждали", "не видно"},
		"похожих несколько": {4 * time.Second, 0, func(w *srvinfo.Why) { w.Watch.End = srvinfo.WatchMany },
			SlowPage, Unknown, "какой из них наш, не понять", "Страница ждет"},
		"запрос потеряли на полпути": {8 * time.Second, 0, func(w *srvinfo.Why) { w.Watch.Ticks = at(18, mysql) },
			SlowPage, Unknown, "Что ее держит, не видно", "ждет базу"},
		"сайт за CDN": {4 * time.Second, 0, func(w *srvinfo.Why) { w.Watch.Ticks, w.Addrs = at(18, mysql), []string{newIP} },
			SlowPage, Unknown, "через кого-то еще", "ждет базу"},
		"второй раз быстро": {90 * time.Millisecond, 80 * time.Millisecond, func(w *srvinfo.Why) { w.Watch.End = srvinfo.WatchShort },
			"slow-once", Seen, "сначала за 4.0 с, потом за 90 мс", "не видно, что"},
		"второй раз из кэша": {90 * time.Millisecond, 4 * time.Second, func(w *srvinfo.Why) { w.Watch.Ticks = at(18, mysql) },
			"slow-mysql", Seen, "похоже, из кэша", "то быстро"},
		"долгая дорога": {4 * time.Second, 0, func(w *srvinfo.Why) { w.Watch.End, w.Logs[0].OwnTook = srvinfo.WatchShort, 120*time.Millisecond },
			"slow-way", Seen, "Сервер отдал страницу за 120 мс", "не видно, что"},
		"съемки не было": {4 * time.Second, 0, func(w *srvinfo.Why) { w.Watch, w.NoSudo = srvinfo.WhyWatch{}, true },
			SlowPage, Unknown, "нужен sudo", "Страница ждет"},
		"ответил другой сервер": {4 * time.Second, 0, func(w *srvinfo.Why) {
			w.Watch, w.Addrs = srvinfo.WhyWatch{End: srvinfo.WatchUnseen}, []string{newIP}
			silence(w, time.Second)
		}, "moved", Unknown, "ответил не он", "Что ее держит"},
	} {
		t.Run(name, func(t *testing.T) {
			first := took(4 * time.Second)
			w := prod()
			w.Logs[0].OwnCode, w.Logs[0].Timed, w.Logs[0].OwnTook, w.Logs[0].Outages = 200, true, 4*time.Second, nil
			w.Watch = srvinfo.WhyWatch{End: srvinfo.WatchOurs, Lasted: 4 * time.Second}
			c.set(w)
			tries := Tries{Again: took(c.again)}
			if c.around > 0 {
				tries.Around = took(c.around)
			}
			a, inside := Outside(Views{Site: "shop.example.com", First: first}, asked)
			if !inside || a.Key != SlowPage {
				t.Fatalf("на сервер не пошел: %+v", a)
			}
			a = Slowly(a, first, *w, Visit{Alias: "prod", Took: 9 * time.Second, Page: "/", Tries: tries})
			raw, _ := json.Marshal(a.Page())
			if a.Key != c.key || a.Sure != c.sure {
				t.Errorf("%s, %s; жду %s, %s\n%s", a.Key, a.Sure, c.key, c.sure, raw)
			}
			if text := string(raw); !strings.Contains(text, c.say) || strings.Contains(text, c.not) {
				t.Errorf("жду %q и не жду %q:\n%s", c.say, c.not, text)
			}
			if technical.MatchString(a.Letter) || a.Sure != Seen && a.Letter != "" {
				t.Errorf("письмо: %s", a.Letter)
			}
		})
	}
}

// Второй раз страница ответила иначе: ни причиной, ни словом "быстро" это не назвать.
func TestSlowlyAgain(t *testing.T) {
	quick := func(r *reach.Result, d time.Duration) *reach.Result { r.First = d; return r }
	w := prod()
	w.Watch = srvinfo.WhyWatch{End: srvinfo.WatchOurs, Lasted: 900 * time.Millisecond}
	for i := range 4 {
		w.Watch.Ticks = append(w.Watch.Ticks, srvinfo.WhyTick{At: time.Duration(i) * 200 * time.Millisecond, PID: 72, Name: "php-fpm8.2", Threads: 1, Doing: srvinfo.OnCPU, CPU: time.Duration(i) * 200 * time.Millisecond})
	}
	first := code5(504)
	mine(w, "unix:/run/php/php8.2-fpm.sock", "[error] upstream timed out (110: Connection timed out)")
	a, _ := Outside(Views{Site: "shop.example.com", First: first}, asked)
	w.Logs[0].OwnCode = 504
	a = Inside(a, first, *w, Visit{Alias: "prod", Took: 9 * time.Second, Page: "/", Tries: Tries{Again: quick(opened(), 900*time.Millisecond)}})
	if strings.Contains(a.Text, "считает") || a.Letter != "" || a.Who != Part || !strings.Contains(strings.Join(a.Facts, "\n"), "Второй раз страница открылась, за 900 мс") {
		t.Errorf("обычную работу второго раза назвали причиной: %+v", a)
	}

	first = quick(opened(), 4*time.Second)
	a, _ = Outside(Views{Site: "shop.example.com", First: first}, asked)
	w.Watch = srvinfo.WhyWatch{End: srvinfo.WatchShort}
	a = Slowly(a, first, *w, Visit{Alias: "prod", Took: 9 * time.Second, Page: "/", Tries: Tries{Again: quick(code5(502), 60*time.Millisecond)}})
	if a.Key != "slow-error" || !strings.Contains(a.Text, "ответила ошибкой 502") || a.Slow.Again != 0 {
		t.Errorf("ошибку приняли за быстрый ответ: %+v", a)
	}
}
