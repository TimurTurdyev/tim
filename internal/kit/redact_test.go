package kit

import (
	"strings"
	"testing"
	"time"
)

func TestRedact(t *testing.T) {
	for in, want := range map[string]string{
		"Authorization: Bearer abc.def.ghi\nHost: a":                                                 "Authorization: [SECRET-1]\nHost: a",
		"Cookie: sid=SECRET; theme=dark\r\nok":                                                       "Cookie: [SECRET-1]\r\nok",
		"Cookie: a=1;\n b=2\nHost: a":                                                                "Cookie: [SECRET-1]\nHost: a",
		"HTTP_COOKIE=a=1; b=2":                                                                       "HTTP_COOKIE=[SECRET-1]",
		"postgres://user:p%40ss@example.invalid/db":                                                  "postgres://user:[SECRET-1]@example.invalid/db",
		"redis://:pw@cache.invalid https://t0ken@git.invalid":                                        "redis://:[SECRET-1]@cache.invalid https://[SECRET-2]@git.invalid",
		"mysql://u:p/a@s@db.invalid/x?m=a@example.com":                                               "mysql://u:[SECRET-1]@example.com",
		"root:pw@tcp(db.invalid:3306)/x":                                                             "root:[SECRET-1]@tcp(db.invalid:3306)/x",
		`{"password":"abc\"def","n":1}`:                                                              `{"password":"[SECRET-1]","n":1}`,
		`{"password":"abc\\","n":1}`:                                                                 `{"password":"[SECRET-1]","n":1}`,
		`{"m":"{\"password\":\"a\\\"b\",\"n\":1}"}`:                                                  `{"m":"{\"password\":\"[SECRET-1]\",\"n\":1}"}`,
		`{"token":12345,"pwd":null,"api_key":["a","b"]}`:                                             `{"token":"[SECRET-1]","pwd":null,"api_key":"[SECRET-2]"}`,
		`{"token":{"value":"M1","b":["}",{"c":"\"]"}]},"n":1}`:                                       `{"token":"[SECRET-1]","n":1}`,
		`{"token":["a]b","M2"],"n":1}`:                                                               `{"token":"[SECRET-1]","n":1}`,
		`{"m":"{\"token\":{\"v\":\"}M\"},\"pwd\":7}","n":1}`:                                         `{"m":"{\"token\":\"[SECRET-1]\",\"pwd\":\"[SECRET-2]\"}","n":1}`,
		`{"m":"{\"token\":{\"v\":\"cut","n":1}`:                                                      `{"m":"{\"token\":\"[SECRET-1]\"","n":1}`,
		"{'token': {'v': 'M x'}, 'n': 1}":                                                            "{'token': '[SECRET-1]', 'n': 1}",
		`{"token":{"v":"cut` + "\nnext":                                                              `{"token":"[SECRET-1]"`,
		"token: {\n  v: 'M x'\n}\nn: 1":                                                              "token: [SECRET-1]\nn: 1",
		"PASSWORD=[a]b [c\nB=1":                                                                      "PASSWORD=[SECRET-1] [c\nB=1",
		"token:\n  value: M\n  other: N\nn: 1":                                                       "token:\n  [SECRET-1]\nn: 1",
		"- name: DB_PASSWORD\n  value: |\n    M\n  n: 1":                                             "- name: DB_PASSWORD\n  value: |\n    [SECRET-1]\n  n: 1",
		`{"password":"false","pwd":false} password=null`:                                             `{"password":"[SECRET-1]","pwd":false} password=[SECRET-2]`,
		`PASSWORD=prefix"hello WORLD"tail x`:                                                         "PASSWORD=[SECRET-1] x",
		"PASSWORD=pre'a b'\"c\nd\" x":                                                                "PASSWORD=[SECRET-1] x",
		`sh -c "PASSWORD=pre\"a b\" run" x="1"`:                                                      `sh -c "PASSWORD=[SECRET-1] run" x="1"`,
		`{"m":"password=don't","n":1}`:                                                               `{"m":"password=[SECRET-1]","n":1}`,
		`curl -u anna:pre"a b" http://h`:                                                             "curl -u anna:[SECRET-1] http://h",
		`{"cmd":"curl -H \"Authorization: Bearer x\" u"}`:                                            `{"cmd":"curl -H \"Authorization: [SECRET-1]\" u"}`,
		`curl -H 'Cookie: a="b"; c=d' -u anna:pw http://h`:                                           `curl -H 'Cookie: [SECRET-1]' -u anna:[SECRET-2] http://h`,
		`{"password":"M","password_confirmation":"M","passwordConfirm":"N"}`:                         `{"password":"[SECRET-1]","password_confirmation":"[SECRET-1]","passwordConfirm":"[SECRET-2]"}`,
		"password=M&password_confirmation=M&a=1":                                                     "password=[SECRET-1]",
		"DB_PASSWORD=HEAD\\ TAIL x\nB=1":                                                             "DB_PASSWORD=[SECRET-1] x\nB=1",
		`PASS='HEAD'\''TAIL' x="1"`:                                                                  `PASS=[SECRET-1] x="1"`,
		`PASS="HEAD"TAIL x`:                                                                          `PASS=[SECRET-1] x`,
		`sh -c "PASS=HEAD\ TAIL run"`:                                                                `sh -c "PASS=[SECRET-1] run"`,
		"session=M laravel_session=N; PHPSESSID=K":                                                   "session=[SECRET-1] laravel_session=[SECRET-2] PHPSESSID=[SECRET-3]",
		"pam(sshd:session): session opened, sessions=3":                                              "",
		"token=user@example.invalid":                                                                 "token=[SECRET-1]",
		"at=1 token=aa user=bob token=aa dbPass=cc":                                                  "at=1 token=[SECRET-1] user=bob token=[SECRET-1] dbPass=[SECRET-2]",
		"GET /cb?token=a%20b&x=1 HTTP/1.1":                                                           "GET /cb?token=[SECRET-1]&x=1 HTTP/1.1",
		"export DB_PASSWORD=\"two words\" # x":                                                       "export DB_PASSWORD=\"[SECRET-1]\" # x",
		"PASSWORD='it''s'\nB=1":                                                                      "PASSWORD='[SECRET-1]'\nB=1",
		"KEY_SECRET=\"line\nnext\"\nB=1":                                                             "KEY_SECRET=\"[SECRET-1]\"\nB=1",
		"5\" disk password=\"abc\"":                                                                  "5\" disk password=\"[SECRET-1]\"",
		"db:\n  password: correct horse\n  port: 1":                                                  "db:\n  password: [SECRET-1]\n  port: 1",
		"  secret: |\n    aa\n    bb\n  port: 1":                                                     "  secret: |\n    [SECRET-1]\n  port: 1",
		"- name: DB_PASSWORD\n  value: pw\n":                                                         "- name: DB_PASSWORD\n  value: [SECRET-1]\n",
		"<db><password>pw</password></db>":                                                           "<db><password>[SECRET-1]</password></db>",
		"run --password pw --token --verbose":                                                        "run --password [SECRET-1] --token --verbose",
		"alter user a identified by 'p w'":                                                           "alter user a identified by '[SECRET-1]'",
		"пароль: тайна\nдалее":                                                                       "пароль: [SECRET-1]\nдалее",
		"a\n-----BEGIN PRIVATE KEY-----\nAA\nBB\n-----END PRIVATE KEY-----\nb":                       "a\n[SECRET-1]\nb",
		"TLS_KEY=\"-----BEGIN RSA PRIVATE KEY-----\\nAA\\n-----END RSA PRIVATE KEY-----\\n\"\nB=1":   "TLS_KEY=\"[SECRET-1]\\n\"\nB=1",
		"-----BEGIN PRIVATE KEY-----\nAA":                                                            "[SECRET-1]",
		"Bearer abc.def and basic setup":                                                             "Bearer [SECRET-1] and basic setup",
		"Anna@Example.com, anna@example.com, b@example.com":                                          "[EMAIL-1], [EMAIL-1], [EMAIL-2]",
		"логин анна@пример.рф, icon@2x.png git@git.invalid:a":                                        "логин [EMAIL-1], icon@2x.png git@git.invalid:a",
		"192.0.2.1:443 [2001:DB8::1]:80 2001:db8::1. fe80::1%en0":                                    "[IP-1]:443 [[IP-2]]:80 [IP-2]. [IP-3]",
		"::ffff:192.0.2.1 192.0.2.1-192.0.2.2 198.51.100.0/24":                                       "[IP-1] [IP-1]-[IP-2] [IP-3]/24",
		"ip:2001:db8::1 source:2001:db8::1 [2001:db8::2:error] addr:2001:db8:0:0:0:0:0:3:80,":        "ip:[IP-1] source:[IP-1] [[IP-2]:error] addr:[IP-3]:80,",
		"crate::abc::def1 e::a::b1 face:12:30:45 05:12:30:45:error":                                  "",
		"v1.2.3.4 Chrome/120.0.0.1 1.2.3 300.1.1.1 1.2.3.4.5 12:30:45 std::x a::b 02:42:ac:11:00:02": "",
		"tokenizer: x bypass=1 tokens=5 Token::new compass: n password=":                             "",
		"[SECRET-3] password=pw password=[SECRET-3]":                                                 "[SECRET-3] password=[SECRET-4] password=[SECRET-3]",
	} {
		if want == "" {
			want = in
		}
		if got := good(t, do(t, "redact", in, "")).Text; got != want {
			t.Errorf("%q\n получено %q\n    нужно %q", in, got, want)
		}
	}
	mixed := "token=user@example.invalid ip 192.0.2.1"
	if got := good(t, do(t, "redact", mixed, "", "keep-secrets", "on")).Text; got != "token=[EMAIL-1] ip [IP-1]" {
		t.Error(got)
	}
	if do(t, "redact", mixed, "", "keep-secrets", "on", "keep-mail", "on", "keep-ip", "on").Fault == nil {
		t.Error("нечего скрывать, а ошибки нет")
	}
}

// Трудные значения в кавычках: наружу не должно выйти ни начало, ни конец.
func TestRedactLeavesNoTail(t *testing.T) {
	for _, v := range []string{"HEADxTAIL", "HEAD TAIL", "HEAD,TAIL", "HEAD;TAIL", "HEAD&x=TAIL", "HEAD}TAIL", "HEAD#TAIL", "HEAD\\TAIL", "HEAD\"TAIL", "HEAD'TAIL", "HEAD\nTAIL", "HEAD=TAIL==", "HEAD@TAIL", "HEAD:TAIL", "HEAD \"x\", \"y\": TAIL"} {
		js := strings.TrimSpace(good(t, do(t, "escape", v, "")).Text)
		for _, s := range []string{`{"password":` + quoted(js) + `,"port":7}`, `{ "api_key" : ` + quoted(js) + ` , "port":7}`, `x DB_PASSWORD=` + quoted(js) + " port 7", `Authorization: ` + strings.ReplaceAll(v, "\n", "\n ") + "\nport 7"} {
			got := good(t, do(t, "redact", s, "")).Text
			if strings.Contains(got, "HEAD") || strings.Contains(got, "TAIL") || !strings.Contains(got, "7") {
				t.Errorf("%q -> %q", s, got)
			}
		}
	}
	size := MaxText / 8
	if raced {
		size /= 16 // время меряет обычный запуск, здесь только верность
	}
	for _, unit := range []string{"token=\"", "token=", "token={\n", "\"token\":{", "\"name\":\"token\",\"value\":[", "token=a\"", "token=a' ", "token={\"a\":1}", "token:\n ", "token='x'y", "pass:\n", "token=\\", "a\\\"password:'", "x@", "1.1.1.1:", "aaaa::", "://a:", "curl -u ", "password: |\n ", "cookie: \n "} {
		start := time.Now()
		good(t, do(t, "redact", strings.Repeat(unit, size/len(unit)), ""))
		if d := time.Since(start); d > time.Second && !raced {
			t.Errorf("%q: слишком долго, %v", unit, d)
		}
	}
}

func quoted(s string) string {
	if strings.HasPrefix(s, `"`) {
		return s
	}
	return `"` + s + `"`
}
