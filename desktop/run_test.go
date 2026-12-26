package main

import "testing"

func TestJudgeLine(t *testing.T) {
	cases := map[string]int{
		"mail example.com":                  runNow,
		"tim mail example.com":              runNow,
		"  tim   domain пример.рф --fast ":  runNow,
		"http https://example.com/a?b=c -L": runNow,
		"top":                               runNow,
		"top --by project":                  runNow,
		"net check":                         runNow,
		"port 8080":                         runNow,
		"server prod --attacks":             runNow,
		"why example.com":                   runNow,
		"why example.com --server prod":     runNow,
		"why example.com --server -oP=x":    runAsk,
		"why example.com --past":            runNow,
		"why 'example.com/a?b=1&c=2'":       runNow,
		"why 'example.com":                  runAsk,
		"port 8080 kill":                    runAsk,
		"port 8080 kill -y":                 runAsk,
		"server prod --ban 203.0.113.7":     runAsk,
		"server prod --accept":              runAsk,
		"server -oProxyCommand=x":           runAsk,
		"mail example.com --out=/tmp/x":     runAsk,
		"audit example.com --html":          runAsk,
		"stats install":                     runAsk,
		"vpn fix":                           runAsk,
		"kill 123":                          runAsk,
		"route up":                          runAsk,
		"check install":                     runAsk,
		"неизвестно":                        runAsk,
		"disk":                              runTerminal,
		"ssh prod":                          runTerminal,
		"request http://localhost/":         runManual,
		"tim -y request run shop/order":     runManual,
		"":                                  runTerminal,
		"tim":                               runTerminal,
	}
	for line, want := range cases {
		if _, got := judgeLine(line); got != want {
			t.Errorf("%q: %d, жду %d", line, got, want)
		}
	}
}
