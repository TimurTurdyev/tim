package oneoff

import (
	"fmt"
	"strings"
	"testing"

	"github.com/TimurTurdyev/tim/internal/webnet/fakenet"
)

func TestNewAsk(t *testing.T) {
	const copied = `curl 'https://client.invalid/cart' \
  -H 'accept: text/html' \
  -H 'accept-encoding: gzip, br' \
  -H 'if-none-match: W/"1"' \
  -b $'sid=a\u0021b\'c; lang=ru' \
  -H "x-note: say \"hi\" \$5" \
  -H 'referer: https://other.invalid/' \
  --compressed`
	cases := []struct {
		name, as, own string
		want          map[string]string
		fail          string
	}{
		{name: "обычный запрос", as: "tim", want: map[string]string{}},
		{name: "по строке", own: "x-a: 1\r\n\n Cookie:sid=1; b=2 \n", want: map[string]string{"X-A": "1", "Cookie": "sid=1; b=2"}},
		{name: "двоеточие в значении", own: "X-Url: https://a.invalid:8443/", want: map[string]string{"X-Url": "https://a.invalid:8443/"}},
		{name: "из браузера", own: copied, want: map[string]string{"Accept": "text/html", "Cookie": "sid=a!b'c; lang=ru", "X-Note": `say "hi" $5`, "Referer": "https://other.invalid/"}},
		{name: "из браузера о другом сайте", own: strings.Replace(copied, host+"/cart", "bank.invalid/", 1), fail: "bank.invalid"},
		{name: "скопировано не все", own: `curl 'https://client.invalid/' -H 'cookie: sid=top`, fail: "кавычка"},
		{name: "отправка данных", own: `curl 'https://client.invalid/' --data-raw 'a=1'`, fail: "отправка данных"},
		{name: "из Safari", own: "curl 'https://client.invalid/' \\\n-X 'GET' \\\n-H 'Cookie: sid=1' \\\n-H $'x-note: hi\\041'", want: map[string]string{"Cookie": "sid=1", "X-Note": "hi!"}},
		{name: "другой способ запроса", own: `curl 'https://client.invalid/' -XPOST`, fail: "отправка данных"},
		{name: "ключи слитно", own: `curl -sSL client.invalid:443/50%-off -H'Cookie: a=1'`, want: map[string]string{"Cookie": "a=1"}},
		{name: "чужой адрес без схемы", own: `curl other.invalid -H 'Cookie: sid=top'`, fail: "other.invalid"},
		{name: "чужой адрес ключом", own: `curl --url other.invalid/x -H 'Cookie: sid=top'`, fail: "other.invalid"},
		{name: "чужой адрес с кривым путем", own: `curl 'https://other.invalid/50%-off' -H 'Cookie: sid=top'`, fail: "other.invalid"},
		{name: "свой адрес рядом с чужим", own: `curl https://client.invalid/ other.invalid -b sid=top`, fail: "несколько"},
		{name: "свое имя вместо пользователя", own: `curl https://client.invalid@other.invalid/ -b sid=top`, fail: "other.invalid"},
		{name: "команда без адреса", own: `curl -H 'Cookie: sid=top'`, fail: "нет адреса"},
		{name: "команда для cmd", own: `curl ^"https://client.invalid/^" -H ^"Cookie: sid=top^"`, fail: "bash"},
		{name: "cookie из файла", own: `curl https://client.invalid/ -b cookies.top`, fail: "файл"},
		{name: "вход в команде", own: `curl https://client.invalid/ -ume:top`, fail: "-u"},
		{name: "дважды", own: "Cookie: a=1\ncookie: b=2", fail: "дважды"},
		{name: "без двоеточия", own: "sid=top", fail: "Имя: значение"},
		{name: "ставит сам tim", own: "Host: bank.invalid", fail: "Host"},
		{name: "незнакомый браузер", as: "opera", fail: "safari"},
	}
	for _, c := range cases {
		a, err := NewAsk(host, c.as, c.own)
		if c.fail != "" {
			if err == nil || !strings.Contains(err.Error(), c.fail) || strings.Contains(err.Error(), "top") {
				t.Errorf("%s: %v", c.name, err)
			}
			continue
		}
		got := map[string]string{}
		for k, v := range a.header() {
			got[k] = strings.Join(v, "|")
		}
		if err != nil || fmt.Sprint(got) != fmt.Sprint(c.want) {
			t.Errorf("%s: %q %v", c.name, got, err)
		}
	}
	a, err := NewAsk(host, "chrome", "user-agent: Bot/1")
	if h := a.header(); err != nil || h.Get("User-Agent") != "Bot/1" || h.Get("Sec-Fetch-Mode") != "navigate" {
		t.Errorf("свой заголовок важнее: %v %v", h, err)
	}
}

// Значение ключа не должно попасть никуда, кроме самого запроса.
func TestAskStaysSecret(t *testing.T) {
	network(t, &fakenet.Site{Addrs: []string{"192.0.2.17"}, Body: "<title>Т</title>"}, nil)
	a, err := NewAsk(host, "iphone", "Cookie: sid=topsecret")
	if err != nil {
		t.Fatal(err)
	}
	plainLook := look(t, &fakenet.Site{Addrs: []string{"192.0.2.17"}, Body: "<title>Т</title>"})
	l, _ := Run(t.Context(), host, a, func(Look) {})
	d := Compare(plainLook, l)
	if d.Ways == "" || !strings.Contains(l.Ask.Words(), "Cookie") {
		t.Errorf("разница настроек не названа: %q %q", d.Ways, l.Ask.Words())
	}
	if all := fmt.Sprintf("%+v %s %s %s", l.Tabs, Letter(l, d), Report(l, d), d.Ways); strings.Contains(all, "topsecret") {
		t.Error("значение ключа попало в итог")
	}
}
