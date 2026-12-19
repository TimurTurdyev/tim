// Package history: короткий журнал проверок каждого сайта на этой машине: когда спросили, что ответили, что изменилось.
package history

import (
	"cmp"
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/TimurTurdyev/tim/internal/cache"
	"github.com/TimurTurdyev/tim/internal/paths"
	"github.com/TimurTurdyev/tim/internal/runner"
	"github.com/TimurTurdyev/tim/report"
)

// Сколько событий хранится у одного сайта и всего. forgetAfter: дольше ни один запрос не идет, отметка об удалении
// больше не нужна.
const (
	perSite     = 100
	perAll      = 2000
	forgetAfter = 7 * 24 * time.Hour
)

// Что за событие.
const (
	Check = "check" // обычная проверка
	Steps = "steps" // проверка по шагам
	Watch = "watch" // наблюдение: только переходы
)

// Откуда проверка.
const (
	App   = "app"
	CLI   = "cli"
	Daily = "daily" // по расписанию
)

// Item: одна часть ответа. Level skip - на нее не ответили.
type Item struct {
	Name  string       `json:"name"`
	Level report.Level `json:"level"`
	Text  string       `json:"text"`
	// Got: когда получен ответ, если не в эту проверку: реестр доменов спрашивают раз в сутки.
	Got *time.Time `json:"got,omitempty"`
}

// Event: одна проверка. Asked - когда спросили, At - когда ответ был готов, Saved - когда записан.
type Event struct {
	Kind  string    `json:"kind"`
	From  string    `json:"from"`
	Asked time.Time `json:"asked"`
	At    time.Time `json:"at"`
	Saved time.Time `json:"saved"`
	Items []Item    `json:"items"`
	// Changes: чем отличается от прошлого ответа того же вида. Не хранится: запоздавшая запись сдвинула бы сравнение.
	Changes []string `json:"changes,omitempty"`
}

func dir() string { return paths.State("history") }

func removedPath() string { return paths.State("sites-removed.json") }

// Add записывает событие, если сайт не убирали из списка после since - когда список прочитали.
func Add(host string, since time.Time, e Event) error {
	return AddIf(host, since, e, func() bool { return true })
}

// AddIf: то же, но last спрашивают уже под замком: пока его ждали, запись могла стать не нужна.
func AddIf(host string, since time.Time, e Event, last func() bool) error {
	if runner.DryRun {
		return nil
	}
	unlock, err := cache.Hold(dir())
	if err != nil {
		return err
	}
	defer unlock()
	if Removed(host, since) || !last() {
		return nil
	}
	e.Saved, e.Changes = time.Now(), nil
	path := cache.Path(dir(), host)
	list, err := read(path)
	if err != nil {
		return err
	}
	list = append(list, e)
	slices.SortStableFunc(list, earlier)
	if err := write(path, list[max(0, len(list)-perSite):]); err != nil {
		return err
	}
	return trim()
}

func earlier(a, b Event) int { return cmp.Or(a.Asked.Compare(b.Asked), a.At.Compare(b.At)) }

// List: события сайта, новые первыми.
func List(host string) ([]Event, error) {
	list, err := read(cache.Path(dir(), host))
	if err != nil {
		return nil, err
	}
	last := map[string]Item{}
	for i := range list {
		for _, it := range list[i].Items {
			key := list[i].Kind + " " + it.Name
			if was, ok := last[key]; ok {
				if text := change(was, it); text != "" {
					list[i].Changes = append(list[i].Changes, text)
				}
			}
			if it.Level != report.Skip {
				last[key] = it
			}
		}
	}
	slices.Reverse(list)
	return list, nil
}

// Stamp: когда журнал последний раз менялся.
func Stamp() time.Time {
	st, err := os.Stat(dir())
	if err != nil {
		return time.Time{}
	}
	return st.ModTime()
}

// change: чем новый ответ отличается от прежнего. Срок убывает каждый день, это не новость.
func change(was, now Item) string {
	if now.Level == report.Skip || was.Text == now.Text && was.Level == now.Level {
		return ""
	}
	a, dated := days(was.Text)
	if b, ok := days(now.Text); ok && dated && was.Level == now.Level && b <= a {
		return ""
	}
	return now.Name + ": " + was.Text + " -> " + now.Text
}

func days(s string) (int, bool) {
	n, ok := strings.CutSuffix(s, " дн")
	if !ok {
		return 0, false
	}
	var v int
	err := json.Unmarshal([]byte(n), &v)
	return v, err == nil
}

// Remove: сайт убран из списка. Ответы на то, что спросили раньше, больше не записываются ни в журнал, ни в проверки,
// даже если сайт тут же добавят снова. Записанное раньше остается со своим временем. others - папки остальных ответов:
// их пишут под своими замками, и без этих замков отметка могла бы встать между проверкой и записью.
func Remove(host string, others ...string) error {
	if runner.DryRun {
		return nil
	}
	for _, d := range append(others, dir()) {
		unlock, err := cache.Hold(d)
		if err != nil {
			return err
		}
		defer unlock()
	}
	old, _ := cache.Load[map[string]time.Time](removedPath())
	list := map[string]time.Time{host: time.Now()}
	for h, at := range old.Value {
		if h != host && time.Since(at) < forgetAfter {
			list[h] = at
		}
	}
	return cache.Store(removedPath(), list, 0o600)
}

// Removed: после since сайт убирали из списка. Перед записью ответа зовется под замком его папки.
func Removed(host string, since time.Time) bool {
	list, ok := cache.Load[map[string]time.Time](removedPath())
	return ok && !since.IsZero() && since.Before(list.Value[host])
}

func read(path string) ([]Event, error) {
	data, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var list []Event
	if err := json.Unmarshal(data, &list); err != nil {
		return nil, errors.New("журнал " + paths.Show(path) + " не читается, tim его не трогает")
	}
	return list, nil
}

func write(path string, list []Event) error {
	if len(list) == 0 {
		return os.Remove(path)
	}
	data, err := json.Marshal(list)
	if err != nil {
		return err
	}
	return runner.WriteAtomic(path, data, 0o600)
}

// trim держит общую границу: самые старые события уходят первыми, чьи бы они ни были.
func trim() error {
	files, err := filepath.Glob(filepath.Join(dir(), "*.json"))
	if err != nil || len(files) <= perAll/perSite {
		return err
	}
	type item struct {
		file  string
		asked time.Time
	}
	var all []item
	lists := map[string][]Event{}
	for _, f := range files {
		list, err := read(f)
		if err != nil {
			continue
		}
		lists[f] = list
		for _, e := range list {
			all = append(all, item{f, e.Asked})
		}
	}
	if len(all) <= perAll {
		return nil
	}
	slices.SortFunc(all, func(a, b item) int { return a.asked.Compare(b.asked) })
	drop := map[string]int{}
	for _, it := range all[:len(all)-perAll] {
		drop[it.file]++
	}
	for f, n := range drop {
		err = errors.Join(err, write(f, lists[f][n:]))
	}
	return err
}
