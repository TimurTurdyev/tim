package domaudit

import (
	_ "embed"
	"encoding/json"
	"html"
	"os"
	"strings"
	"time"
)

// page: страница домена. Рисует всё сама, внешних библиотек и обращений в сеть нет.
//
//go:embed page.html
var page string

// SchemeJS рисует схему домена: одна и та же в карте для браузера и в окне.
//
//go:embed scheme.js
var SchemeJS string

// WriteMap сохраняет страницу Map в файл.
func WriteMap(rep *Report, path string, extra ...Extra) error {
	data, err := Map(rep, extra...)
	if err != nil {
		return err
	}
	return os.WriteFile(path, data, 0o644)
}

// Extra: таблица к странице о том, чего в самом отчете нет: выводы и история.
type Extra struct {
	Title string     `json:"title"`
	Rows  []ExtraRow `json:"rows"`
}

// ExtraRow: о чем, коротко и подробно. Tone - good, warn, bad или none, пусто - без значка.
type ExtraRow struct {
	Name string `json:"name"`
	Tone string `json:"tone,omitempty"`
	Word string `json:"word,omitempty"`
	Text string `json:"text,omitempty"`
}

// Map собирает самодостаточную HTML-страницу: сводка, карта и таблицы.
func Map(rep *Report, extra ...Extra) ([]byte, error) {
	data, err := json.Marshal(struct {
		Scheme
		Extra []Extra `json:"extra,omitempty"`
	}{SchemeData(rep), extra})
	if err != nil {
		return nil, err
	}
	// json.Marshal пишет < > & кодами, поэтому закрыть тег данными нельзя.
	out := strings.Replace(page, "__TITLE__", html.EscapeString(rep.Domain), 1)
	out = strings.Replace(out, "__SCHEME__", strings.Replace(SchemeJS, "export function", "function", 1), 1)
	out = strings.Replace(out, "__DATA__", string(data), 1)
	return []byte(out), nil
}

// Scheme: отчет и своды к нему - все, что нужно странице и схеме.
type Scheme struct {
	*Report
	Networks  []Network       `json:"networks"`
	Countries []Country       `json:"countries"`
	Seen      map[string]Seen `json:"seen"`
	Made      time.Time       `json:"made"`
}

// Seen: порты адреса и кто на них отвечает.
type Seen struct {
	Ports   []int    `json:"ports"`
	Answers []string `json:"answers"`
}

func SchemeData(rep *Report) Scheme {
	ports := map[string]Seen{}
	for _, a := range rep.Addrs {
		ports[a.IP] = Seen{a.Ports(), a.Answers()}
	}
	return Scheme{rep, Networks(rep), Countries(rep), ports, time.Now()}
}
