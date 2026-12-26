package srvinfo

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/TimurTurdyev/tim/internal/runner"
)

// shots проигрывает съемку: каждый вызов ss - следующий снимок, между ними 0.2 с. calls - что делают процессы по снимкам,
// после " -> " - куда ведет файл 7. apps - приложения сайта по настройке.
func shots(t *testing.T, least, apps string, ticks []string, calls func(tick int) map[int]string) WhyWatch {
	t.Helper()
	bin, dir := t.TempDir(), t.TempDir()
	put := func(path, text string, mode os.FileMode) {
		t.Helper()
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(text), mode); err != nil {
			t.Fatal(err)
		}
	}
	for i, ss := range ticks {
		at := filepath.Join(dir, fmt.Sprint(i+1))
		put(filepath.Join(at, "ss"), ss, 0o644)
		put(filepath.Join(at, "uptime"), fmt.Sprintf("%.2f 0\n", 100+float64(i)*0.2), 0o644)
		put(filepath.Join(at, "stat"), "cpu 0 0 0 0 0 0 0 0\n", 0o644)
		for pid, call := range calls(i + 1) {
			p := filepath.Join(at, fmt.Sprint(pid))
			call, file, _ := strings.Cut(call, " -> ")
			put(filepath.Join(p, "syscall"), call+"\n", 0o644)
			put(filepath.Join(p, "fd", "0"), "", 0o644)
			if err := os.Symlink(file, filepath.Join(p, "fd", "7")); file != "" && err != nil {
				t.Fatal(err)
			}
			put(filepath.Join(p, "stat"), fmt.Sprintf("%d (php-fpm8.2) S 7 %s0 0 0\n", pid, strings.Repeat("0 ", 14)), 0o644)
			put(filepath.Join(p, "mem"), "\x05\x00\x00\x00\x19\x00\x00\x00", 0o644) // в poll ждут файл 5
		}
	}
	put(filepath.Join(bin, "uname"), "#!/bin/sh\necho x86_64\n", 0o755)
	put(filepath.Join(bin, "sleep"), "#!/bin/sh\nn=$(readlink "+dir+"/now); ln -sfn $((n+1)) "+dir+"/now\n", 0o755)
	put(filepath.Join(bin, "ss"), "#!/bin/sh\ncat "+dir+"/now/ss\n", 0o755)
	if err := os.Symlink("1", filepath.Join(dir, "now")); err != nil {
		t.Fatal(err)
	}
	out, err := runner.OutputStdin(whyWatch, "sh", "-c", "PATH="+bin+":$PATH exec sh -s '192.0.2.9' 5 "+least+" "+dir+"/now '"+apps+"'")
	if err != nil {
		t.Fatal(err)
	}
	return ParseWhy(out + "\n@@end\n").Watch
}

// client: соединение посетителя с nginx (процесс web); ago - сколько мс назад пришел последний байт.
func client(web int, peer string, ago int) string {
	return fmt.Sprintf("tcp ESTAB 0 0 [::ffff:198.51.100.1]:443 [::ffff:%s] users:((\"nginx\",pid=%d,fd=9))\n\t cubic lastsnd:%d lastrcv:%d lastack:1\n", peer, web, ago, ago)
}

// php: соединение nginx с процессом PHP; pid 0 - запрос ждет в очереди.
func php(web, id, pid int) string {
	if pid == 0 {
		return fmt.Sprintf("u_str ESTAB 0 1280 * %d * 0 users:((\"nginx\",pid=%d,fd=11))\n", id, web)
	}
	return fmt.Sprintf("u_str ESTAB 0 0 * %d * %d users:((\"nginx\",pid=%d,fd=11))\nu_str ESTAB 0 0 /run/php.sock %d * %d users:((\"sleep\",pid=900,fd=4),(\"php-fpm8.2\",pid=%d,fd=4))\n", id, id+1, web, id+1, id, pid)
}

// tcp: соединение nginx с приложением на этом же сервере; ago - сколько мс назад nginx передал запрос.
func tcp(web, ago int, app, name string, pid int) string {
	at := "\n\t cubic lastsnd:%d lastrcv:%d lastack:1\n"
	return fmt.Sprintf("tcp ESTAB 0 0 127.0.0.1:40%d %s users:((\"nginx\",pid=%d,fd=12))"+at, pid, app, web, ago, ago+1) +
		fmt.Sprintf("tcp ESTAB 0 0 %s 127.0.0.1:40%d users:((\"%s\",pid=%d,fd=4))"+at, app, pid, name, pid, ago+1, ago)
}

// Свой запрос среди чужих: называем процесс, только если он один такой.
func TestWhyWatch(t *testing.T) {
	const (
		base = "u_str LISTEN 1 128 /run/php.sock 5 * 0 users:((\"php-fpm8.2\",pid=71,fd=6),(\"php-fpm8.2\",pid=72,fd=6),(\"php-fpm8.2\",pid=7,fd=8))\ntcp LISTEN 0 511 *:443 *:* users:((\"nginx\",pid=31,fd=6),(\"nginx\",pid=32,fd=6))\n"
		me   = "192.0.2.9:50001"
		sql  = "u_str ESTAB 0 0 * 801 * 802 users:((\"php-fpm8.2\",pid=72,fd=5))\nu_str ESTAB 0 0 /run/mysqld/mysqld.sock 802 * 801 users:((\"mariadbd\",pid=55,fd=40))\n"
		loop = "tcp ESTAB 0 0 198.51.100.1:50100 198.51.100.1:443 users:((\"php-fpm8.2\",pid=72,fd=5))\n\t cubic lastsnd:100 lastrcv:110\ntcp ESTAB 0 0 198.51.100.1:443 198.51.100.1:50100 users:((\"nginx\",pid=31,fd=19))\n\t cubic lastsnd:110 lastrcv:100\n"
		poll = "7 0x0 0x1 0x0"
		idle = "0 0x4 0x0 0x0" // ждет следующего запроса на том же соединении с nginx
	)
	busy := func(int) map[int]string { return map[int]string{71: "35 0x0", 72: poll} }
	for name, c := range map[string]struct {
		least string
		ticks []string
		calls func(int) map[int]string
		want  string
	}{
		"свой среди чужих": {"0", []string{
			base + php(31, 100, 71),
			base + php(31, 100, 71) + client(31, me, 5),
			base + php(31, 100, 71) + php(31, 200, 72) + php(32, 300, 71) + client(31, me, 150) + sql,
			base + php(31, 200, 72) + php(31, 400, 71) + client(31, me, 350) + sql,
			base + php(31, 200, 72) + client(31, me, 550) + sql,
			base,
		}, busy, "ours 72 mysql mysql mysql"},
		"чужой запрос с тем же концом": {"0", []string{
			base,
			base + php(31, 200, 72) + php(31, 300, 71) + client(31, me, 150),
			base + php(31, 200, 72) + php(31, 300, 71) + client(31, me, 350),
			base,
		}, busy, "many"},
		"сайт открыл сам себя": {"0", []string{
			base,
			base + php(31, 200, 72) + php(31, 300, 71) + client(31, me, 150) + loop,
			base + php(31, 200, 72) + php(31, 300, 71) + client(31, me, 350) + loop,
			base,
		}, busy, "ours 72 self self"},
		"с нашего адреса двое": {"0", []string{base, base + client(31, me, 150) + client(31, "192.0.2.9:50002", 150)}, busy, "crowd"},
		// Последние байты - подтверждение HTTP/2, оно приходит на 200 мс позже запроса, а до запроса было рукопожатие.
		"сервер далеко": {"0", []string{
			base,
			base + client(31, me, 150),
			base + client(31, me, 50) + php(31, 200, 72) + sql,
			base + client(31, me, 150) + php(31, 200, 72) + sql,
			base + client(31, me, 350) + php(31, 200, 72) + php(31, 300, 71) + sql,
			base + php(31, 300, 71),
		}, busy, "ours 72 mysql mysql mysql"},
		"ответ ушел, а соединение еще открыто": {"0", []string{
			base,
			base + client(31, me, 50) + php(31, 200, 72) + sql,
			base + client(31, me, 250) + php(31, 200, 72) + php(31, 300, 71) + sql,
			base + client(31, me, 450) + php(31, 200, 72) + php(31, 300, 71) + sql,
			base + strings.Replace(client(31, me, 650), "lastsnd:650", "lastsnd:90", 1) + php(31, 300, 71),
			base + strings.Replace(client(31, me, 850), "lastsnd:850", "lastsnd:290", 1),
			base,
		}, busy, "ours 72 mysql mysql mysql"},
		"сервер далеко, следом пришел другой": {"0", []string{
			base,
			base + client(31, me, 150),
			base + client(31, me, 50) + php(31, 200, 72) + sql,
			base + client(31, me, 150) + php(31, 200, 72) + php(31, 300, 71) + sql,
			base + client(31, me, 350) + php(31, 200, 72) + php(31, 300, 71) + sql,
			base,
		}, busy, "many"},
		"приложение в контейнере": {"0", []string{
			base,
			base + client(31, me, 150) + tcp(31, 200, "127.0.0.1:8080", "docker-proxy", 72),
			base + client(31, me, 350) + tcp(31, 400, "127.0.0.1:8080", "docker-proxy", 72),
			base,
		}, busy, "ours 0 far far"},
		"веб-сервер сам спросил Redis": {"0", []string{
			base,
			base + client(31, me, 150) + tcp(31, 150, "127.0.0.1:6379", "redis-server", 55) + php(31, 200, 72) + sql,
			base + client(31, me, 350) + tcp(31, 350, "127.0.0.1:6379", "redis-server", 55) + php(31, 200, 72) + sql,
			base,
		}, busy, "ours 72 mysql mysql"},
		"сессия без приставки sess_": {"0", []string{
			base, base + client(31, me, 150) + php(31, 200, 72), base,
		}, func(int) map[int]string {
			return map[int]string{72: "73 0x7 -> /srv/app/storage/sessions/Qm3xT0pW9sJ2"}
		}, "ours 72 session"},
		"файл держит другой": {"0", []string{
			base, base + client(31, me, 150) + php(31, 200, 72), base,
		}, func(int) map[int]string { return map[int]string{72: "73 0x7 -> /srv/app/cache/4f1d0c9b.lock"} }, "ours 72 lock/srv/app/cache"},
		"браузер открыт давно, наш в очереди": {"0", []string{
			base + client(31, "192.0.2.9:40000", 9000),
			base + client(31, "192.0.2.9:40000", 100) + client(32, me, 150) + php(32, 200, 0) + php(31, 300, 71),
			base + client(31, "192.0.2.9:40000", 100) + client(32, me, 350) + php(32, 200, 0) + php(31, 300, 71),
			base + client(31, "192.0.2.9:40000", 100) + client(32, me, 550) + php(32, 200, 72) + sql,
			base + client(31, "192.0.2.9:40000", 100),
		}, busy, "ours 0 queue queue mysql"},
		"постоянные соединения": {"0", []string{
			base + php(31, 100, 71) + php(31, 200, 72),
			base + php(31, 100, 71) + php(31, 200, 72) + client(31, me, 150) + sql,
			base + php(31, 100, 71) + php(31, 200, 72) + client(31, me, 350) + sql,
			base + php(31, 100, 71) + php(31, 200, 72),
		}, func(tick int) map[int]string {
			if tick == 1 || tick == 4 {
				return map[int]string{71: idle, 72: idle}
			}
			return map[int]string{71: idle, 72: poll}
		}, "ours 72 mysql mysql"},
		"сначала из кэша, потом мимо него": {"0.5", []string{
			base, base + client(31, me, 150), base,
			base + client(31, "192.0.2.9:50002", 150) + php(31, 200, 72) + sql,
			base + client(31, "192.0.2.9:50002", 350) + php(31, 200, 72) + sql,
			base + client(31, "192.0.2.9:50002", 550) + php(31, 200, 72) + sql,
			base,
		}, busy, "ours 72 mysql mysql mysql"},
	} {
		t.Run(name, func(t *testing.T) {
			w := shots(t, c.least, "", c.ticks, c.calls)
			got := w.End
			for i, x := range w.Ticks {
				if i == 0 {
					got += fmt.Sprint(" ", x.PID)
				}
				if got += " " + x.Doing; x.Doing == Locked {
					got += x.With
				}
			}
			if got != c.want {
				t.Errorf("вышло %q, жду %q\n%+v", got, c.want, w)
			}
		})
	}
}

// Очередь: процесс, чей запрос веб-сервер бросил, занят, а процесс на открытом соединении без запроса - нет.
func TestWhyWatchQueue(t *testing.T) {
	listen := "u_str LISTEN 1 128 /run/php.sock 5 * 0 users:((\"php-fpm8.2\",pid=71,fd=6),(\"php-fpm8.2\",pid=72,fd=6),(\"php-fpm8.2\",pid=7,fd=8))\ntcp LISTEN 0 511 *:443 *:* users:((\"nginx\",pid=31,fd=6))\n"
	alone := func(pid int) string {
		return fmt.Sprintf("u_str ESTAB 8 0 /run/php.sock 9%d * 0 users:((\"php-fpm8.2\",pid=%d,fd=4))\n", pid, pid)
	}
	const idle = "0 0x4 0x0 0x0"
	port := "tcp LISTEN 1 128 127.0.0.1:9000 *:* users:((\"php-fpm8.2\",pid=71,fd=6),(\"php-fpm8.2\",pid=72,fd=6),(\"php-fpm8.2\",pid=7,fd=8))\n"
	held := func(pid int) string {
		return strings.NewReplacer("lastsnd:900 lastrcv:901", "lastsnd:901 lastrcv:900").Replace(tcp(31, 900, "127.0.0.1:9000", "php-fpm8.2", pid))
	}
	for name, c := range map[string]struct {
		others, call, apps string
		want               WhyQueue
	}{
		"брошенные запросы":             {alone(71) + alone(72), "35 0x0", "", WhyQueue{Waiting: 1, Busy: 2, All: 2}},
		"постоянные соединения":         {php(31, 100, 71) + php(31, 200, 72), idle, "", WhyQueue{Waiting: 1, Held: 2, All: 2}},
		"очередь есть и у соседа":       {strings.ReplaceAll(listen, "php.sock 5", "blog.sock 6") + alone(71), "35 0x0", "/run/php.sock 127.0.0.1:3000", WhyQueue{Waiting: 1, Busy: 1, All: 2}},
		"чья очередь, неизвестно":       {strings.ReplaceAll(listen, "php.sock 5", "blog.sock 6") + alone(71), "35 0x0", "", WhyQueue{}},
		"постоянные соединения по сети": {port + held(71) + held(72), idle, "127.0.0.1:9000", WhyQueue{Waiting: 1, Held: 2, All: 2}},
	} {
		queued := func(int) string { return php(31, 700, 0) }
		if strings.HasPrefix(c.apps, "127") {
			queued = func(ago int) string {
				return fmt.Sprintf("tcp ESTAB 0 0 127.0.0.1:50700 127.0.0.1:9000 users:((\"nginx\",pid=31,fd=13))\n\t cubic lastsnd:%d lastrcv:%d\ntcp ESTAB 900 0 127.0.0.1:9000 127.0.0.1:50700\n\t cubic lastsnd:9 lastrcv:9\n", ago, ago+1)
			}
		}
		ticks := []string{listen + c.others}
		for i := range 6 {
			ticks = append(ticks, listen+c.others+client(31, "192.0.2.9:50001", 150+200*i)+queued(150+200*i))
		}
		w := shots(t, "0", c.apps, append(ticks, listen+c.others), func(int) map[int]string { return map[int]string{71: c.call, 72: c.call} })
		w.Queue = append(w.Queue, WhyQueue{})
		if w.End != WatchOurs || w.Queue[0] != c.want || (w.Busy[Asleep] > 0) != (c.want.Busy > 0) {
			t.Errorf("%s: %s, очередь %+v, заняты %v; жду %+v", name, w.End, w.Queue, w.Busy, c.want)
		}
	}
}

// Время ответа из журнала запросов: с какого времени главная медленная и какие страницы дольше всех. Чужую личную страницу не называем.
func TestWhyPace(t *testing.T) {
	for _, tail := range [][2]string{
		{`rt=$request_time ut=$upstream_response_time`, "rt=%s ut=0.010"},
		{`bot=$bot_class cache=$upstream_cache_status rt=$request_time ut=$upstream_response_time`, "bot=good bot cache=- rt=%s ut=0.010, 0.020"},
	} {
		log := ""
		add := func(ago, ip int, page, took, agent string) {
			log += fmt.Sprintf("%s 192.0.2.%d \"GET %s HTTP/2.0\" 200 \"%s\" %s\n", time.Unix(int64(whyNow-ago), 0).In(whyZone).Format("2006-01-02T15:04:05-07:00"), ip, page, agent, fmt.Sprintf(tail[1], took))
		}
		for i := range 40 {
			home, list := "0.120", "0.090"
			if i >= 25 {
				home = "10.250"
			}
			if i%4 == 0 || i%5 == 0 {
				list = "2.500"
			}
			add(4000-i*100, 20+i%4, map[bool]string{true: "https://shop.example.com", false: "/"}[i%3 == 0], home, "Mozilla/5.0")
			add(4000-i*100, 20+i%4, "/catalog?p=1", list, "Mozilla/5.0")
			add(4000-i*100, 77, "/orders/8812", "9.100", "Mozilla/5.0")
			add(4000-i*100, 20+i%4, "/forged", "9.100 rt=0.1", "Mozilla/5.0")
		}
		add(2, 9, "/", "10.400", "Mozilla/5.0 (Macintosh) tim")
		out := digest(t, `echo @@log; SLOW=2; CODE=200; FMT='$time_iso8601 $remote_addr "$request" $status "$http_user_agent" `+tail[0]+`'; outages /a.log`, log)
		w := ParseWhy(out + "\n@@end\n")
		if len(w.Logs) != 1 || !w.Logs[0].Timed || w.Logs[0].OwnTook != 10400*time.Millisecond || len(w.Logs[0].Outages) == 0 {
			t.Fatalf("%s: время ответа не прочитано: %s", tail[0], out)
		}
		l := w.Logs[0]
		if len(l.Slow) != 2 || l.Slow[0].Page != "/" || l.Slow[0].Slow != 15 || l.Slow[0].Asked != 40 || l.Slow[0].Worst != 10250*time.Millisecond || l.Slow[1].Page != "/catalog" || strings.Contains(out, "8812") {
			t.Errorf("%s: медленные страницы %+v\n%s", tail[0], l.Slow, out)
		}
		for _, o := range l.Outages {
			if began := whyNow - int(o.From.Unix()); o.Of == Main && (began != 1500 || o.Bad != 15) {
				t.Errorf("%s: медленная с %d с назад, раз %d; жду 1500 и 15", tail[0], began, o.Bad)
			}
		}
	}
}

// Настройка пула PHP и его журнал медленных запросов: место в коде сайта, а не библиотеки, и без чужих пулов.
func TestWhyStuck(t *testing.T) {
	log := ""
	for i, at := range []int{90000, 7200, 3600, 1800} {
		log += fmt.Sprintf("\n[%s]  [pool www] pid %d\nscript_filename = /srv/shop/public/index.php\n[0x00007f1] execute() /srv/shop/vendor/db/Statement.php:88\n[0x00007f2] find() /srv/shop/src/Catalog.php:%d\n",
			strings.Replace(strings.ReplaceAll(stampAgo(at), "/", "-"), ":", " ", 1)[:20], 100+i, 40+i%2)
	}
	if out := digest(t, "stuck 101 $((NOW-4000))", log); strings.Contains(out, "here|") {
		t.Errorf("запись до нашего запроса приняли за нашу: %s", out)
	}
	out := digest(t, "stuck 102 $((NOW-4000))", log)
	w := ParseWhy("@@ready\npool|www|dynamic|5|15s|/var/log/php-slow.log\n" + strings.TrimPrefix(out, "@@nosudo\n") + "\n@@end\n").Watch
	if p := w.Pool; p.Max != 5 || p.SlowLog != "/var/log/php-slow.log" || p.SlowFrom != "15s" {
		t.Errorf("пул %+v", p)
	}
	if s := w.Stuck; s.Count != 3 || len(s.Places) != 2 || s.Here != "execute() в /srv/shop/src/Catalog.php:40" || s.Places[0].Where != "execute() в /srv/shop/src/Catalog.php:41" || s.Places[0].Count != 2 {
		t.Errorf("журнал %+v\n%s", w.Stuck, out)
	}
}
