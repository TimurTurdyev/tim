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

// shots проигрывает съемку: каждый вызов ss - следующий снимок, между ними 0.2 с. calls - что делают процессы по снимкам.
func shots(t *testing.T, least string, ticks []string, calls func(tick int) map[int]string) WhyWatch {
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
			put(filepath.Join(p, "syscall"), call+"\n", 0o644)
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
	out, err := runner.OutputStdin(whyWatch, "sh", "-c", "PATH="+bin+":$PATH exec sh -s '192.0.2.9' 5 "+least+" "+dir+"/now")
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

// Свой запрос среди чужих: называем процесс, только если он один такой.
func TestWhyWatch(t *testing.T) {
	const (
		base = "u_str LISTEN 1 128 /run/php.sock 5 * 0 users:((\"php-fpm8.2\",pid=71,fd=6),(\"php-fpm8.2\",pid=72,fd=6),(\"php-fpm8.2\",pid=7,fd=8))\ntcp LISTEN 0 511 *:443 *:* users:((\"nginx\",pid=31,fd=6),(\"nginx\",pid=32,fd=6))\n"
		me   = "192.0.2.9:50001"
		sql  = "u_str ESTAB 0 0 * 801 * 802 users:((\"php-fpm8.2\",pid=72,fd=5))\nu_str ESTAB 0 0 /run/mysqld/mysqld.sock 802 * 801 users:((\"mariadbd\",pid=55,fd=40))\n"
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
		"с нашего адреса двое": {"0", []string{base, base + client(31, me, 150) + client(31, "192.0.2.9:50002", 150)}, busy, "crowd"},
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
			w := shots(t, c.least, c.ticks, c.calls)
			got := w.End
			for i, x := range w.Ticks {
				if i == 0 {
					got += fmt.Sprint(" ", x.PID)
				}
				got += " " + x.Doing
			}
			if got != c.want {
				t.Errorf("вышло %q, жду %q\n%+v", got, c.want, w)
			}
		})
	}
}

// Время ответа из журнала запросов: с какого времени главная медленная и какие страницы дольше всех. Чужую личную страницу не называем.
func TestWhyPace(t *testing.T) {
	log := ""
	add := func(ago, ip int, page, took string) {
		log += fmt.Sprintf("%s 192.0.2.%d \"GET %s HTTP/2.0\" 200 rt=%s ut=0.010 \"Mozilla/5.0 %d\"\n", time.Unix(int64(whyNow-ago), 0).In(whyZone).Format("2006-01-02T15:04:05-07:00"), ip, page, took, ip)
	}
	for i := range 40 {
		took := "0.120"
		if i >= 25 {
			took = "10.250"
		}
		add(4000-i*100, 20+i%4, "/", took)
		add(4000-i*100, 20+i%4, "/catalog?p=1", map[bool]string{true: "2.500", false: "0.090"}[i%4 == 0 || i%5 == 0])
		add(4000-i*100, 77, "/orders/8812", "9.100")
	}
	add(2, 9, "/", "10.400")
	log = strings.Replace(log, "\"Mozilla/5.0 9\"", "\"Mozilla/5.0 (Macintosh) tim\"", 1)
	out := digest(t, `echo @@log; SLOW=2; CODE=200; FMT='$time_iso8601 $remote_addr "$request" $status rt=$request_time ut=$upstream_response_time "$http_user_agent"'; outages /a.log`, log)
	w := ParseWhy(out + "\n@@end\n")
	if len(w.Logs) != 1 || !w.Logs[0].Timed || w.Logs[0].OwnTook != 10400*time.Millisecond {
		t.Fatalf("время ответа не прочитано: %s", out)
	}
	l := w.Logs[0]
	if len(l.Slow) != 2 || l.Slow[0].Page != "/" || l.Slow[0].Slow != 15 || l.Slow[0].Asked != 40 || l.Slow[0].Worst != 10250*time.Millisecond || l.Slow[1].Page != "/catalog" {
		t.Errorf("медленные страницы %+v\n%s", l.Slow, out)
	}
	for _, o := range l.Outages {
		if began := whyNow - int(o.From.Unix()); o.Of == Main && (began != 1500 || o.Bad != 15) {
			t.Errorf("медленная с %d с назад, раз %d; жду 1500 и 15", began, o.Bad)
		}
	}
	if len(l.Outages) == 0 {
		t.Errorf("с какого времени, не видно: %s", out)
	}
}

// Настройка пула PHP и его журнал медленных запросов: место в коде сайта, а не библиотеки, и без чужих пулов.
func TestWhyStuck(t *testing.T) {
	log := ""
	for i, at := range []int{90000, 7200, 3600, 1800} {
		log += fmt.Sprintf("\n[%s]  [pool www] pid %d\nscript_filename = /srv/shop/public/index.php\n[0x00007f1] execute() /srv/shop/vendor/db/Statement.php:88\n[0x00007f2] find() /srv/shop/src/Catalog.php:%d\n",
			strings.Replace(strings.ReplaceAll(stampAgo(at), "/", "-"), ":", " ", 1)[:20], 100+i, 40+i%2)
	}
	out := digest(t, "stuck 100", log)
	w := ParseWhy("@@ready\npool|www|dynamic|5|15s|/var/log/php-slow.log\n" + strings.TrimPrefix(out, "@@nosudo\n") + "\n@@end\n").Watch
	if p := w.Pool; p.Max != 5 || p.SlowLog != "/var/log/php-slow.log" || p.SlowFrom != "15s" {
		t.Errorf("пул %+v", p)
	}
	if s := w.Stuck; s.Count != 3 || len(s.Places) != 2 || s.Places[0].Where != "execute() в /srv/shop/src/Catalog.php:41" || s.Places[0].Count != 2 {
		t.Errorf("журнал %+v\n%s", w.Stuck, out)
	}
}
