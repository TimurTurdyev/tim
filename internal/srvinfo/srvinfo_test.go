package srvinfo

import (
	"os"
	"strings"
	"testing"
	"time"

	"github.com/TimurTurdyev/tim/internal/level"
)

func TestParseUbuntu(t *testing.T) {
	data, err := os.ReadFile("testdata/ubuntu.txt")
	if err != nil {
		t.Fatal(err)
	}
	r := Parse(string(data))
	if r.OS != "Ubuntu 24.04.3 LTS" || r.Cores != 2 || r.Uptime.Hours()/24 < 172 || r.Load[0] != 0.08 {
		t.Fatalf("%+v", r)
	}
	if len(r.Disks) != 1 || r.Disks[0].Mount != "/" || r.Disks[0].Pct != 50 || r.Inodes[0].Pct != 8 {
		t.Fatalf("диски %+v %+v", r.Disks, r.Inodes)
	}
	if !r.Reboot || len(r.Failed) != 2 || !r.NoSudoSSHD || r.Nginx != "nosudo" || r.Fail2ban {
		t.Fatalf("%+v", r)
	}
	// Пакеты в reboot-required повторяются; ядро и libc должны остаться по одному разу.
	if strings.Count(strings.Join(r.RebootPkgs, " "), "libc6") != 1 {
		t.Fatalf("пакеты: %v", r.RebootPkgs)
	}
	ports := map[int]bool{}
	for _, l := range r.Listening {
		ports[l.Port] = l.Public
	}
	// 3306 на loopback, 80 на публичном адресе, 22 на всех: v4 и v6 одной строкой.
	if ports[3306] || !ports[80] || !ports[22] || len(r.Listening) != 16 {
		t.Fatalf("порты: %+v", r.Listening)
	}
}

func TestEvaluateUbuntu(t *testing.T) {
	data, _ := os.ReadFile("testdata/ubuntu.txt")
	got := Evaluate(Parse(string(data)), time.Now())
	// Находка - по имени, у портов ещё и по номеру: текст для человека не сравниваем.
	found := map[string]level.Level{}
	for _, c := range got {
		key := c.Name
		if c.Name == "порт" {
			key += ":" + strings.Fields(c.Text)[0]
		}
		found[key] = c.Level
	}
	want := map[string]level.Level{
		"перезагрузка": level.Warn,
		"порт:21":      level.Warn,
		"порт:7777":    level.Warn,
		"юнит":         level.Warn,
		"sshd":         level.Skip,
		"nginx":        level.Skip,
		"защита":       level.Warn,
	}
	for k, l := range want {
		if got, ok := found[k]; !ok || got != l {
			t.Errorf("нет находки %q уровня %v; есть: %v", k, l, found)
		}
	}
	if _, ok := found["порт:3306"]; ok {
		t.Error("MySQL на loopback - не дыра")
	}
}

func TestEvaluateBad(t *testing.T) {
	r := Report{
		Cores: 2, Load: [3]float64{6, 5, 4},
		Disks:     []Disk{{Mount: "/", Pct: 97}},
		Listening: []Listen{{Addr: "0.0.0.0", Port: 6379, Public: true}, {Addr: "10.0.0.5", Port: 5432}},
		SSHD:      map[string]string{"permitrootlogin": "yes", "passwordauthentication": "yes"},
		Fail2ban:  true,
		Nginx:     `nginx: [emerg] unknown directive "servr_name"`,
	}
	got := Evaluate(r, time.Now())
	bad := 0
	for _, c := range got {
		if c.Level == level.Bad {
			bad++
		}
		if strings.Contains(c.Text, "5432") {
			t.Error("PostgreSQL на частном адресе - не наружу")
		}
	}
	// диск 97%, нагрузка 2.5 на ядро, Redis наружу, root по паролю, nginx с ошибкой
	if bad != 5 || got[0].Level != level.Bad {
		t.Fatalf("плохих %d: %+v", bad, got)
	}
}

func TestAccessAndHarmlessUnits(t *testing.T) {
	key := map[string]string{"passwordauthentication": "no", "kbdinteractiveauthentication": "no"}
	pass := map[string]string{"passwordauthentication": "yes"}
	// level.OK в ожидании - находки с таким именем быть не должно.
	cases := []struct {
		name string
		r    Report
		want map[string]level.Level
	}{
		{"fail2ban, вход по паролю", Report{SSHD: pass, Fail2ban: true}, map[string]level.Level{"защита": level.OK, "sshd": level.Warn}},
		{"CrowdSec, только ключ", Report{SSHD: key, CrowdSec: true}, map[string]level.Level{"защита": level.OK, "sshd": level.OK}},
		{"только ufw, вход по паролю", Report{SSHD: pass, UFW: "active"}, map[string]level.Level{"защита": level.Warn}},
		{"sshd не проверен", Report{NoSudoSSHD: true}, map[string]level.Level{"защита": level.Warn}},
		{"root по ключу, без защиты", Report{SSHD: map[string]string{"passwordauthentication": "no", "permitrootlogin": "yes"}},
			map[string]level.Level{"защита": level.Info, "sshd": level.OK}},
		{"fwupd на виртуалке, ifup при netplan", Report{SSHD: key, Fail2ban: true, Virt: "kvm", Netplan: true,
			Failed: []string{"fwupd.service", "ifup@eth0.service"}}, map[string]level.Level{"юнит": level.Info}},
		{"fwupd на железе, networking без netplan", Report{SSHD: key, Fail2ban: true, Virt: "none",
			Failed: []string{"fwupd.service", "networking.service"}}, map[string]level.Level{"юнит": level.Warn}},
	}
	for _, c := range cases {
		got := map[string]level.Level{}
		for _, x := range Evaluate(c.r, time.Now()) {
			got[x.Name] = max(got[x.Name], x.Level)
		}
		for name, want := range c.want {
			l, ok := got[name]
			if want == level.OK && ok || want != level.OK && l != want {
				t.Errorf("%s: %s = %v, ждали %v (есть: %v)", c.name, name, l, want, got)
			}
		}
	}
}

func TestAttacks(t *testing.T) {
	data, err := os.ReadFile("testdata/attacks.txt")
	if err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 10, 27, 12, 0, 0, 0, time.FixedZone("MSK", 3*3600))
	a := ParseAttacks(string(data), now, 24*time.Hour)
	// Повтор во frontend и backend - одна проба; свой tim audit и проба старше суток не считаются.
	if a.SSHFailed != 447 || a.SSHIPs != 2 || len(a.Logins) != 2 || len(a.Probes) != 2 || a.Probes[1].Path != "/wp-login.php" ||
		a.UFWBlocked != 120 || len(a.Jails) != 1 || a.Jails[0].Banned != 3 || a.Password != PasswordOn {
		t.Fatalf("%+v", a)
	}
	got := map[string]level.Level{}
	for _, c := range EvaluateAttacks(a) {
		got[c.Name] = max(got[c.Name], c.Level)
	}
	// admin вошёл по паролю с адреса, который перебирал пароли, - плохо; перебор без защиты - внимание;
	// 200 на wp-login - перебор входа, к сведению, а не открытый файл.
	if got["вход"] != level.Bad || got["ssh"] != level.Warn || got["сайт"] != level.Info {
		t.Fatalf("%v", got)
	}
}

func TestTraffic(t *testing.T) {
	data, err := os.ReadFile("testdata/traffic.txt")
	if err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 10, 27, 6, 0, 0, 0, time.FixedZone("MSK", 3*3600))
	tr := ParseTraffic(string(data), now, time.Hour)
	// Журнал бэкенда за фронтендом - те же запросы, его быть не должно.
	if len(tr.Sites) != 3 {
		t.Fatalf("сайтов %d: %+v", len(tr.Sites), tr.Sites)
	}
	quiet, nginx, shop := tr.Sites[0], tr.Sites[1], tr.Sites[2]
	if quiet.Name != "quiet.example.com" || quiet.Requests != 0 || nginx.Name != "nginx" || shop.Name != "shop.example.com" {
		t.Fatalf("имена и счёт: %s %d, %s, %s", quiet.Name, quiet.Requests, nginx.Name, shop.Name)
	}
	if shop.Requests != 120 || shop.Classes[5] != 6 || shop.Classes[4] != 10 || shop.Bots != 15 || shop.IPs != 71 || shop.Partial {
		t.Fatalf("shop: %+v", shop)
	}
	if shop.ByIP[0].Key != "198.51.100.4" || shop.ByIP[0].N != 50 || shop.Missing[0].Key != "/old-page" || shop.Errors[0].Key != "/api/pay" || shop.ByPath[0].Key != "/catalog" {
		t.Fatalf("топы: %+v %+v %+v %+v", shop.ByIP, shop.Missing, shop.Errors, shop.ByPath)
	}
	if len(shop.Minutes) != 61 || shop.PerMinute() != "2.0" {
		t.Fatalf("минуты %d, в минуту %s", len(shop.Minutes), shop.PerMinute())
	}
	if !nginx.Timed || nginx.P95 < 3*time.Second || nginx.P50 > 200*time.Millisecond || nginx.Slow[0].Path != "/api/report" || nginx.Slow[0].N != 5 {
		t.Fatalf("время ответа: p50 %v p95 %v %+v", nginx.P50, nginx.P95, nginx.Slow)
	}
	// Формат main: после UA идёт x-forwarded-for; код 999 вне классов, но в счёте; запрос без метода.
	if nginx.Requests != 34 || nginx.Bots != 2 || nginx.Classes[4] != 1 || nginx.Classes[2] != 32 {
		t.Fatalf("nginx: запросов %d, ботов %d, классы %v", nginx.Requests, nginx.Bots, nginx.Classes)
	}
	hits := map[string]hit{}
	for _, line := range []string{
		`shop.example.com:443 192.0.2.97 - - [27/Oct/2026:05:43:00 +0300] "GET /vhost HTTP/1.1" 200 10 "-" "Mozilla/5.0" 0.250 0.200`,
		`66.249.70.9 - - [27/Oct/2026:05:40:00 +0300] "GET /robots.txt HTTP/1.1" 200 100 "-" "Mozilla/5.0 (compatible; Googlebot/2.1)" "-"`,
		`192.0.2.98 - - [27/Oct/2026:05:42:00 +0300] "-" 400 0 "-" "-"`,
	} {
		h, ok := parseHit(line)
		if !ok {
			t.Fatalf("не разобрана: %s", line)
		}
		hits[h.ip] = h
	}
	if h := hits["192.0.2.97"]; h.path != "/vhost" || !h.timed || h.took != 250*time.Millisecond {
		t.Errorf("vhost_combined: %+v", h)
	}
	if h := hits["66.249.70.9"]; !h.bot || h.timed {
		t.Errorf("main с x-forwarded-for: %+v", h)
	}
	if h := hits["192.0.2.98"]; h.status != 400 || h.path != "-" {
		t.Errorf("запрос без метода: %+v", h)
	}
	got := map[string]level.Level{}
	for _, c := range EvaluateTraffic(tr) {
		got[c.Name] = c.Level
	}
	want := map[string]level.Level{"5xx": level.Warn, "один адрес": level.Warn, "медленно": level.Warn}
	for name, l := range want {
		if got[name] != l {
			t.Errorf("%s: %v, ждали %v; всё: %v", name, got[name], l, got)
		}
	}
	if _, ok := got["4xx"]; ok {
		t.Errorf("4xx при 8%% - не находка: %v", got)
	}
}

// exploreSample: обход сервера под FASTPANEL - сокращённый вывод ExploreScript.
const exploreSample = `@@nginx
# configuration file /etc/nginx/nginx.conf:
    access_log  /var/log/nginx/access.log main;
# configuration file /etc/nginx/fastpanel2-sites/kniga_usr/kniga.test.conf:
server {
    server_name kniga.test;
    ssl_certificate "/var/www/httpd-cert/kniga.test.crt";
    set $root_path /var/www/kniga_usr/data/www/kniga.test;
    root $root_path;
        fastcgi_pass unix:/var/run/kniga.test.sock;
    error_log /var/www/kniga_usr/data/logs/kniga.test-frontend.error.log;
    access_log /var/www/kniga_usr/data/logs/kniga.test-frontend.access.log;
server {
     server_name kniga.test;
    access_log /var/www/kniga_usr/data/logs/kniga.test-frontend.access.log;
server {
    server_name www.kniga.test  ;
    ssl_certificate "/var/www/httpd-cert/kniga.test.crt";
server {
    server_name _;
    root /var/www;
@@dirs
/var/www|root|1793387800.41
/var/www/kniga_usr/data/www/kniga.test|kniga_usr|1792763891.06
@@certs
/var/www/httpd-cert/kniga.test.crt|Dec 23 22:19:49 2026 GMT
@@hits
/var/www/kniga_usr/data/logs/kniga.test-frontend.access.log|10507|3
@@php
/etc/php/8.3/fpm/pool.d/www.conf:listen = /run/php/php8.3-fpm.sock
/opt/php74/etc/php-fpm.d/kniga.test.conf:listen = /var/run/kniga.test.sock
@@users
root|0|/root|/bin/bash
kniga_usr|1001|/var/www/kniga_usr/data|/bin/bash
deploy|1002|/home/deploy|/bin/bash
@@groups
kniga_usr|kniga_usr fastsecure fastmail
deploy|deploy sudo
@@created
2026-10-30T19:29:13.261377+03:00 web useradd[304603]: new user: name=kniga_usr, UID=1001, GID=1008, home=/var/www/kniga_usr/data, shell=/bin/bash, from=none
Oct 31 10:02:44 web useradd[1]: new user: name=deploy, UID=1002, GID=1002, home=/home/deploy, shell=/bin/bash, from=/dev/pts/0
@@lastlog
root             pts/0    203.0.113.7                               Mon Oct 12 16:34:35 +0300 2026
@@keys
root|1
kniga_usr|0
deploy|2
@@procs
      3 kniga_usr
    119 root
@@panel
fastpanel
@@end
`

// Сайты и пользователи с сервера под FASTPANEL: блоки одного имени сливаются, корень - через set, PHP - по пулу,
// пользователя панели видно по группе, а у заведённого руками "кто завёл" пусто.
func TestParseExplore(t *testing.T) {
	now := time.Date(2026, 11, 1, 12, 0, 0, 0, time.UTC)
	e := ParseExplore(exploreSample, now)
	if len(e.Sites) != 1 {
		t.Fatalf("сайтов %d: %+v", len(e.Sites), e.Sites)
	}
	s := e.Sites[0]
	if s.Name != "kniga.test" || s.Owner != "kniga_usr" || s.PHP != "7.4" || s.Hits != 10507 || s.Errors != 3 ||
		s.CertEnd.Month() != time.December || len(s.Aliases) != 1 || s.Root != "/var/www/kniga_usr/data/www/kniga.test" {
		t.Fatalf("сайт: %+v", s)
	}
	by := map[string]Account{}
	for _, a := range e.Accounts {
		by[a.Name] = a
	}
	kniga, deploy := by["kniga_usr"], by["deploy"]
	if kniga.By != "FASTPANEL" || kniga.Created.Day() != 30 || len(kniga.Sites) != 1 || kniga.Procs != 3 {
		t.Fatalf("пользователь панели: %+v", kniga)
	}
	if deploy.By != "" || deploy.Keys != 2 || deploy.Created.Day() != 31 {
		t.Fatalf("заведённый руками: %+v", deploy)
	}
	if by["root"].LastFrom != "203.0.113.7" || by["root"].LastLogin.Day() != 12 {
		t.Fatalf("последний вход root: %+v", by["root"])
	}
}

// Отказ sudo - не ошибка конфига: код выхода nginx -t теряется за tail, и сюда приходит текст отказа.
func TestNginxState(t *testing.T) {
	for line, want := range map[string]string{
		"sudo: a password is required":                                               "nosudo",
		"deploy is not in the sudoers file.":                                         "nosudo",
		"Sorry, user deploy is not allowed to execute '/usr/sbin/nginx -t' as root.": "nosudo",
		"nginx: configuration file /etc/nginx/nginx.conf test is successful":         "ok",
		"nginx: configuration file /etc/nginx/nginx.conf test failed":                "nginx: configuration file /etc/nginx/nginx.conf test failed",
	} {
		if got := nginxState([]string{line}); got != want {
			t.Errorf("%q: %q, ждали %q", line, got, want)
		}
	}
}
