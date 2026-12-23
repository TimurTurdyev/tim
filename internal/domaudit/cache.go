package domaudit

import (
	"slices"
	"time"

	"github.com/TimurTurdyev/tim/internal/cache"
	"github.com/TimurTurdyev/tim/internal/paths"
)

const (
	namesTTL = 20 * time.Hour // меньше суток: при ежедневном обходе сутки обновлялись бы через день
	slowTTL  = 6 * time.Hour  // источник думал слишком долго: столько его не ждём снова
	retryTTL = 10 * time.Minute
)

// nameList: ответ одного источника. Got - когда он ответил в последний раз; Error - почему не ответил сейчас,
// тогда списки - прошлые.
type nameList struct {
	Subs    []string `json:"subs,omitempty"`
	Related []string `json:"related,omitempty"`
	// Seen: на каком адресе источник видел имя; бывает давно.
	Seen  map[string]string `json:"seen,omitempty"`
	Cut   bool              `json:"cut,omitempty"`
	Got   time.Time         `json:"got,omitzero"`
	Error string            `json:"error,omitempty"`
}

func namesPath(source, domain string) string { return cache.Path(paths.State("names", source), domain) }

func loadNames(source, domain string) (cache.Entry[nameList], bool) {
	return cache.Load[nameList](namesPath(source, domain))
}

func storeNames(source, domain string, n nameList) {
	_ = cache.Store(namesPath(source, domain), n, 0o600)
}

// knownNames: имена домена из кэша сторонних источников и из памяти своих, любого возраста - без обращений в сеть.
func knownNames(domain string) []string {
	var out []string
	for _, s := range sources {
		if e, ok := loadNames(s.name, domain); ok {
			out = append(out, e.Value.Subs...)
		}
	}
	if e, ok := cache.Load[memory](memoryPath(domain)); ok {
		for _, names := range e.Value.Names {
			out = append(out, names...)
		}
	}
	slices.Sort(out)
	return slices.Compact(out)
}
