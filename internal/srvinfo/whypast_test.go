package srvinfo

import (
	"fmt"
	"strings"
	"testing"
	"time"
)

// Сбой собирается из ошибок подряд, соседние склеиваются, редкие ошибки сбоем не считаются, а тишина заметна только
// посреди ровного потока.
func TestWhyPast(t *testing.T) {
	// steady: хорошие ответы раз в step секунд, от from до to секунд назад
	steady := func(from, to, step int) string {
		var b strings.Builder
		for ago := from; ago > to; ago -= step {
			b.WriteString(hits(fmt.Sprintf("%d:200:1", ago)))
		}
		return b.String()
	}
	ago := func(s int) time.Time { return time.Unix(int64(whyNow-s), 0) }
	past := func(log string) *WhyPast {
		w := ParseWhy(digest(t, "echo; echo @@log; PAST=1; BOOT=$((NOW-9000)); outages /a.log", log) + "\n@@end\n")
		if len(w.Logs) != 1 || w.Logs[0].Past == nil {
			t.Fatal("прошлого в ответе нет")
		}
		return w.Logs[0].Past
	}

	p := past(steady(20000, 15000, 10) + hits("15000:504:1", "14980:502:1", "14960:504:1", "14940:200:1", "14930:504:1") + steady(14900, 14860, 10) + hits("14850:504:3") + steady(14800, 10000, 10) + hits("9500:500:1") + steady(9400, 0, 10))
	if len(p.Episodes) != 1 {
		t.Fatalf("сбоев %d, а был один: %+v", len(p.Episodes), p.Episodes)
	}
	e := p.Episodes[0]
	if !e.From.Equal(ago(15000)) || !e.Last.Equal(ago(14848)) || !e.End.Equal(ago(14800)) || !e.Before.Equal(ago(15010)) || e.Bad != 7 || e.Good != 5 || e.Code() != 504 || !e.Home {
		t.Errorf("сбой %+v", e)
	}
	if p.Stray != 1 || !p.Since.Equal(ago(20000)) {
		t.Errorf("отдельных ошибок %d, журнал с %s", p.Stray, p.Since)
	}

	p = past(steady(20000, 12000, 10) + steady(11400, 5000, 10) + hits("4990:503:4"))
	if len(p.Quiet) != 1 || !p.Quiet[0].From.Equal(ago(12010)) || !p.Quiet[0].To.Equal(ago(11400)) {
		t.Errorf("тишина %+v", p.Quiet)
	}
	if len(p.Episodes) != 1 || !p.Episodes[0].End.IsZero() {
		t.Errorf("сбой еще идет, а получилось %+v", p.Episodes)
	}
	if p.Boot.From.IsZero() || !p.Boot.To.After(p.Boot.From) {
		t.Errorf("перезагрузка %+v", p.Boot)
	}

	// Одна страница не работает все время, и настоящий сбой сайта за ней не прячется.
	sole := strings.NewReplacer("GET /?q=", "GET /ws?q=")
	var log strings.Builder
	for ago := 9000; ago > 6000; ago -= 10 {
		code := 200
		if ago <= 8000 && ago > 7900 {
			code = 502
		}
		log.WriteString(hits(fmt.Sprintf("%d:%d:1", ago, code)) + sole.Replace(hits(fmt.Sprintf("%d:502:3", ago-1))))
	}
	p = past(log.String())
	if len(p.Episodes) != 2 {
		t.Fatalf("сбоев %d: %+v", len(p.Episodes), p.Episodes)
	}
	if e := p.Episodes[0]; e.Sole || !e.From.Equal(ago(8000)) || !e.End.Equal(ago(7900)) || e.Bad != 10 || e.Pages != 1 || e.Good != 0 {
		t.Errorf("сбой сайта %+v", e)
	}
	if e := p.Episodes[1]; !e.Sole || e.Page != "/ws" || !e.End.IsZero() || e.Bad < 800 {
		t.Errorf("сломанная страница %+v", e)
	}
	// Сайт лег дважды, минуту между сбоями работал: это два сбоя, а не "ошибка у части запросов".
	p = past(steady(9000, 8000, 5) + hits("8000:502:20") + steady(7980, 7920, 5) + hits("7920:502:12") + steady(7908, 0, 5))
	if len(p.Episodes) != 2 || p.Episodes[0].Bad != 20 || p.Episodes[1].Bad != 12 || p.Episodes[0].Good+p.Episodes[1].Good != 0 {
		t.Errorf("два сбоя рядом: %+v", p.Episodes)
	}
	// Подряд ошибок нет, но полчаса ошибкой отвечает каждый пятый запрос.
	other := strings.NewReplacer("GET /?q=", "GET /cart?q=")
	log.Reset()
	for ago := 9000; ago > 0; ago -= 10 {
		log.WriteString(hits(fmt.Sprintf("%d:200:7", ago)) + other.Replace(hits(fmt.Sprintf("%d:200:1", ago-7))))
		if ago <= 6000 && ago > 4200 {
			log.WriteString(other.Replace(hits(fmt.Sprintf("%d:500:1", ago-8))) + hits(fmt.Sprintf("%d:500:1", ago-9)))
		}
	}
	p = past(log.String())
	if len(p.Episodes) != 1 || p.Stray != 0 {
		t.Fatalf("ошибка у части запросов: %+v, отдельных %d", p.Episodes, p.Stray)
	}
	if e := p.Episodes[0]; e.Bad != 360 || e.Good < 1440 || e.Good > 1440+2*480 || !e.From.Equal(ago(5992)) || !e.Last.Equal(ago(4201)) || e.Pages != 2 {
		t.Errorf("ошибка у части запросов: %+v", e)
	}
	if p = past(steady(20000, 12000, 300) + steady(9000, 0, 300)); len(p.Quiet) != 0 {
		t.Errorf("у тихого сайта пауза ничего не значит: %+v", p.Quiet)
	}
}

// Ошибки журнала nginx попадают только к тому сбою, во время которого записаны.
func TestWhyPastErrors(t *testing.T) {
	line := func(ago int, text string) string {
		at := time.Unix(int64(whyNow-ago), 0).In(whyZone).Format("2006/01/02 15:04:05")
		return at + " [error] 12#12: *7 " + text + ", client: 192.0.2.30, server: shop.example.com, request: \"GET / HTTP/2.0\", upstream: \"http://127.0.0.1:3000/\", host: \"x\"\n"
	}
	const refused, slow = "connect() failed (111: Connection refused) while connecting to upstream", "upstream timed out (110: Connection timed out) while reading response header from upstream"
	log := line(9000, slow) + line(8000, refused) + line(7990, refused) + line(5000, slow) + line(3000, slow)
	out := digest(t, fmt.Sprintf("echo @@log; echo 'log|/a.log|9|0|0'; for x in 8005 3005; do echo \"ep|$((NOW-x))|$((NOW-x+20))|0|0|4|0|502:4 |3|1|1\"; done; echo @@errors; PAST=1; WINS='%d-%d- %d-%d-'; faults", whyNow-8005, whyNow-7985, whyNow-3005, whyNow-2985), log)
	p := ParseWhy(out + "\n@@end\n").Logs[0].Past
	if len(p.Episodes) != 2 || len(p.Episodes[0].Errors) != 1 || len(p.Episodes[1].Errors) != 1 {
		t.Fatalf("ошибки по сбоям: %+v", p.Episodes)
	}
	if a, b := p.Episodes[0].Errors[0], p.Episodes[1].Errors[0]; a.Count != 2 || a.Addr != "127.0.0.1:3000" || !strings.Contains(b.Text, "timed out") {
		t.Errorf("первый сбой %+v, второй %+v", a, b)
	}
}

// Из команды cron наружу идет только имя программы, а частые и мелкие системные задания не идут вовсе.
func TestWhyJobs(t *testing.T) {
	cron := func(ago int, who, command string) string {
		return fmt.Sprintf("%d.123456 host CRON[77]: (%s) CMD (%s)\n", whyNow-ago, who, command)
	}
	started := func(ago int, unit string) string {
		return fmt.Sprintf(`{"MESSAGE":"Starting","UNIT":"%s","__REALTIME_TIMESTAMP":"%d123456"}`+"\n", unit, whyNow-ago)
	}
	log := "timer shop-backup.service\ntimer motd-news.service\n" +
		started(900, "shop-backup.service") + started(800, "motd-news.service") + started(700, "nginx.service") +
		cron(600, "root", "/usr/bin/docker exec db mysqldump -uroot -pS3cret.sh shop | gzip > /backup/a.sql.gz") +
		cron(500, "deploy", "cd /srv/shop && TOKEN=S3cret /usr/bin/php /srv/shop/import.php --key=S3cret") +
		cron(400, "root", "S3cret=1 /opt/S3cret/run") +
		cron(300, "root", "cd / && run-parts --report /etc/cron.daily") +
		cron(200, "root", "test -x /usr/bin/certbot -a \\! -d /run/systemd/system && certbot -q renew") +
		strings.Repeat(cron(100, "www-data", "php artisan schedule:run"), 13)
	out := digest(t, "echo; echo @@units; plans", log)
	if strings.Contains(out, "S3cret") {
		t.Errorf("пароль из команды вышел наружу:\n%s", out)
	}
	var got []string
	for _, j := range ParseWhy(out + "\n@@end\n").Jobs {
		got = append(got, fmt.Sprintf("%d %s %s", whyNow-int(j.At.Unix()), j.Name, j.Who))
	}
	want := "900 shop-backup ;600 mysqldump root;500 import.php deploy;400  root;300 cron.daily root"
	if strings.Join(got, ";") != want {
		t.Errorf("задания %q", got)
	}
}

func TestWhyTurns(t *testing.T) {
	ids := map[string]string{"start": "39f53479d3a045ac8e11786248231fbf", "stop": "9d1aaa27d60140bd96365438aad20286", "fail": "d9b373ed55a64feb8242e02dbe79a49c"}
	var log strings.Builder
	put := func(ago int, kind, unit string) {
		fmt.Fprintf(&log, `{"UNIT":"%s.service","MESSAGE_ID":"%s","__REALTIME_TIMESTAMP":"%d123456"}`+"\n", unit, ids[kind], whyNow-ago)
	}
	put(9000, "stop", "nginx")
	put(8990, "stop", "watch")
	put(8000, "start", "nginx") // питание пропало, остановки в журнале нет
	put(7000, "start", "nginx")
	for ago := 6900; ago > 600; ago -= 60 {
		put(ago, "start", "watch")
		put(ago-1, "fail", "mail")
	}
	put(500, "stop", "nginx")
	put(400, "start", "nginx")
	out := digest(t, fmt.Sprintf("echo; echo @@units; BOOT=%d; turns", whyNow-7100), log.String())
	got, times := []string{}, map[string]int{}
	for _, e := range ParseWhy(out + "\n@@end\n").Events {
		if times[e.Unit]++; e.Unit == "nginx.service" {
			got = append(got, fmt.Sprintf("%d %s", whyNow-int(e.At.Unix()), e.Kind))
		}
	}
	if want := "9000 stop;8000 start;7000 start;500 stop;400 start"; strings.Join(got, ";") != want {
		t.Errorf("события nginx %q", got)
	}
	if times["watch.service"] != 2 || times["mail.service"] != 12 {
		t.Errorf("события остальных служб: %v", times)
	}
}
