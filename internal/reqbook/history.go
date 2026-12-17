package reqbook

import (
	"crypto/rand"
	"encoding/json"
	"errors"
	"slices"
	"time"

	"github.com/TimurTurdyev/tim/internal/kit"
	"github.com/TimurTurdyev/tim/internal/paths"
)

const (
	historySchema = "tim.request-history/1"
	maxHistory    = 1 << 20
	keepRuns      = 200
)

// Чем кончился запуск, кроме видов из httpreq.Failure.
const (
	OutcomeAnswer = "answer" // ответ целиком
	OutcomeBroken = "broken" // ответ не целиком
)

var errHistory = errors.New("историю запросов не разобрать, файл оставлен как есть: requests/history.json в состоянии tim")

// Run: один запуск. Адреса, заголовков и тел здесь нет намеренно.
type Run struct {
	At      time.Time `json:"at"`
	Method  string    `json:"method"`
	Outcome string    `json:"outcome"`
	Status  int       `json:"status,omitempty"`
	Took    int64     `json:"took_ms"`
	From    string    `json:"from"` // app или cli
	Request *Mark     `json:"request,omitempty"`
	Env     *Mark     `json:"environment,omitempty"`
}

type journal struct {
	Schema string `json:"schema"`
	// Epoch меняется при очистке: запрос, начатый до нее, записи не добавит.
	Epoch string `json:"epoch"`
	Runs  []Run  `json:"runs"`
}

// Link: что стало с шаблоном или окружением запуска.
type Link struct {
	ID    string `json:"id"`
	Name  string `json:"name,omitempty"`
	State string `json:"state"` // same, changed, gone
}

// Past: запуск и нынешнее состояние того, с чем он связан.
type Past struct {
	Run
	Template    *Link `json:"template,omitempty"`
	Environment *Link `json:"env,omitempty"`
}

func historyPath() string { return paths.State("requests", "history.json") }

func parseHistory(data []byte) (journal, error) {
	j := journal{Schema: historySchema, Runs: []Run{}}
	if data == nil {
		return j, nil
	}
	if kit.StrictJSON(data, &j) != nil || j.Schema != historySchema {
		return j, errHistory
	}
	return j, nil
}

// History: запуски, новые первыми.
func History() ([]Run, error) {
	data, err := load(historyPath(), maxHistory)
	if err != nil {
		return nil, err
	}
	j, err := parseHistory(data)
	return j.Runs, err
}

// Begin: метка истории на начало запуска. Ее надо вернуть в Record.
func Begin() string {
	data, err := load(historyPath(), maxHistory)
	if err != nil {
		return ""
	}
	j, _ := parseHistory(data)
	return j.Epoch
}

// Record добавляет запуск, если историю с его начала не очистили.
func Record(epoch string, r Run) error {
	return change(historyPath(), maxHistory, func(was []byte) ([]byte, error) {
		j, err := parseHistory(was)
		if err != nil || j.Epoch != epoch {
			return nil, err
		}
		j.Runs = append([]Run{r}, j.Runs...)
		j.Runs = j.Runs[:min(keepRuns, len(j.Runs))]
		return encode(j)
	})
}

func ClearHistory() error {
	return change(historyPath(), maxHistory, func(was []byte) ([]byte, error) {
		if _, err := parseHistory(was); err != nil {
			return nil, err
		}
		return encode(journal{Schema: historySchema, Epoch: rand.Text(), Runs: []Run{}})
	})
}

func encode(j journal) ([]byte, error) {
	data, err := json.MarshalIndent(j, "", " ")
	return append(data, '\n'), err
}

// Tie связывает запуски с тем, что есть сейчас: созданное заново под тем же именем - уже другое.
func (b Book) Tie(runs []Run) []Past {
	out := make([]Past, len(runs))
	for i, r := range runs {
		out[i].Run = r
		if r.Request != nil {
			l := Link{ID: r.Request.ID, State: "gone"}
			if n := slices.IndexFunc(b.Requests, func(x Request) bool { return x.ID == l.ID }); n >= 0 {
				l.Name, l.State = b.CollectionName(b.Requests[n].Collection)+"/"+b.Requests[n].Name, state(b.Requests[n].Mark, *r.Request)
			}
			out[i].Template = &l
		}
		if r.Env != nil {
			l := Link{ID: r.Env.ID, State: "gone"}
			if n := slices.IndexFunc(b.Envs, func(x Env) bool { return x.ID == l.ID }); n >= 0 {
				l.Name, l.State = b.Envs[n].Name, state(b.Envs[n].Mark, *r.Env)
			}
			out[i].Environment = &l
		}
	}
	return out
}

func state(now, then Mark) string {
	if now.Rev == then.Rev {
		return "same"
	}
	return "changed"
}
