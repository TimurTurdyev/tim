// Package cache: ответы медленных и капризных источников в JSON-файлах с датой получения - whois,
// логи сертификатов, сети AS, замер диска.
package cache

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"github.com/TimurTurdyev/tim/internal/runner"
)

// holdFor: сколько ждать чужой замок, прежде чем отказаться от записи.
const holdFor = 5 * time.Second

// Entry: значение и когда его получили.
type Entry[T any] struct {
	Fetched time.Time `json:"fetched"`
	Value   T         `json:"value"`
}

// Fresh: запись моложе ttl.
func (e Entry[T]) Fresh(ttl time.Duration) bool {
	return !e.Fetched.IsZero() && time.Since(e.Fetched) < ttl
}

// Path: файл записи key в каталоге dir. Ключ - домен или номер AS, в имени файла остаются
// только буквы, цифры, точка и дефис.
func Path(dir, key string) string {
	safe := strings.Map(func(r rune) rune {
		if r == '.' || r == '-' || r >= '0' && r <= '9' || r >= 'a' && r <= 'z' {
			return r
		}
		return '_'
	}, strings.ToLower(key))
	return filepath.Join(dir, safe+".json")
}

// Lock: пока не отпущен, записи каталога читает и меняет только один процесс.
func Lock(dir string) (unlock func()) {
	_ = os.MkdirAll(dir, 0o755)
	f, err := os.OpenFile(filepath.Join(dir, ".lock"), os.O_CREATE|os.O_RDONLY, 0o644)
	if err != nil {
		return func() {}
	}
	_ = syscall.Flock(int(f.Fd()), syscall.LOCK_EX)
	return func() { _ = f.Close() }
}

// Hold как Lock, но без замка не отпускает писать: занят дольше holdFor или недоступен - ошибка.
func Hold(dir string) (unlock func(), err error) {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, err
	}
	f, err := os.OpenFile(filepath.Join(dir, ".lock"), os.O_CREATE|os.O_RDONLY|syscall.O_NOFOLLOW, 0o644)
	if err != nil {
		return nil, err
	}
	for end := time.Now().Add(holdFor); ; time.Sleep(20 * time.Millisecond) {
		err = syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB)
		switch {
		case err == nil:
			return func() { _ = f.Close() }, nil
		case !errors.Is(err, syscall.EWOULDBLOCK) && !errors.Is(err, syscall.EINTR):
		case time.Now().Before(end):
			continue
		default:
			err = errors.New("занято другим tim")
		}
		_ = f.Close()
		return nil, fmt.Errorf("%s: %w", dir, err)
	}
}

// Load читает запись; ok=false - файла нет, он битый, пустой или в старом формате без value:
// такой надо получить заново, а не считать свежим пустым ответом.
func Load[T any](path string) (Entry[T], bool) {
	var raw struct {
		Fetched time.Time       `json:"fetched"`
		Value   json.RawMessage `json:"value"`
	}
	data, err := os.ReadFile(path)
	if err != nil || json.Unmarshal(data, &raw) != nil || raw.Fetched.IsZero() || len(raw.Value) == 0 {
		return Entry[T]{}, false
	}
	e := Entry[T]{Fetched: raw.Fetched}
	if json.Unmarshal(raw.Value, &e.Value) != nil {
		return Entry[T]{}, false
	}
	return e, true
}

// Store пишет запись целиком или никак. mode 0644 - если файл читают и root, и пользователь.
func Store[T any](path string, v T, mode os.FileMode) error {
	return StoreAt(path, v, mode, time.Now())
}

// StoreAt: то же, но ответ получен в at.
func StoreAt[T any](path string, v T, mode os.FileMode, at time.Time) error {
	data, err := json.Marshal(Entry[T]{Fetched: at, Value: v})
	if err != nil {
		return err
	}
	return runner.WriteAtomic(path, data, mode)
}

// Get: свежая запись из файла, иначе fetch и запись. Если fetch не удался, отдаётся протухшая
// запись: старый ответ полезнее пустого, когда источник лежит или ограничивает частоту.
func Get[T any](path string, ttl time.Duration, fetch func() (T, error)) (T, error) {
	e, err := GetAt(path, ttl, fetch)
	return e.Value, err
}

// GetAt: то же вместе со временем этого самого ответа. Отдельно читать его из файла нельзя: запись мог сменить
// другой процесс.
func GetAt[T any](path string, ttl time.Duration, fetch func() (T, error)) (Entry[T], error) {
	old, ok := Load[T](path)
	if ok && old.Fresh(ttl) {
		return old, nil
	}
	v, err := fetch()
	if err != nil {
		if ok {
			return old, nil
		}
		return Entry[T]{Value: v}, err
	}
	e := Entry[T]{Fetched: time.Now(), Value: v}
	_ = StoreAt(path, v, 0o644, e.Fetched)
	return e, nil
}
