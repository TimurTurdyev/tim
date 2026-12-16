package cache

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"
)

// Регрессия: файл прежнего формата ({"fetched","prefixes"}) читался свежей записью с пустым
// значением, и сети AS сутки раскрывались в ничто. Теперь это промах и запрос заново.
func TestOldFormatIsMiss(t *testing.T) {
	path := filepath.Join(t.TempDir(), "13238.json")
	old := `{"fetched":"` + time.Now().Format(time.RFC3339) + `","prefixes":["192.0.2.0/24"]}`
	if err := os.WriteFile(path, []byte(old), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, ok := Load[[]string](path); ok {
		t.Fatal("старый формат прочитан как запись")
	}
	calls := 0
	got, err := Get(path, time.Hour, func() ([]string, error) {
		calls++
		return []string{"198.51.100.0/24"}, nil
	})
	if err != nil || calls != 1 || len(got) != 1 || got[0] != "198.51.100.0/24" {
		t.Fatalf("Get по старому файлу: %v %v, запросов %d", got, err, calls)
	}
	e, ok := Load[[]string](path)
	if !ok || len(e.Value) != 1 || !e.Fresh(time.Hour) {
		t.Errorf("после Get файл не в новом формате: %+v %v", e, ok)
	}
}

// Время всегда от того же ответа, что и значение: и когда запрос не удался, а файл тем временем сменил другой процесс,
// и когда свежий ответ не записался.
func TestGetAt(t *testing.T) {
	path := filepath.Join(t.TempDir(), "shop.json")
	old := time.Now().Add(-10 * time.Hour).Round(0)
	if err := StoreAt(path, "прежний", 0o644, old); err != nil {
		t.Fatal(err)
	}
	e, err := GetAt(path, time.Hour, func() (string, error) {
		if err := Store(path, "чужой", 0o644); err != nil {
			t.Fatal(err)
		}
		return "", errors.New("нет ответа")
	})
	if err != nil || e.Value != "прежний" || !e.Fetched.Equal(old) {
		t.Errorf("%+v %v", e, err)
	}
	file := filepath.Join(t.TempDir(), "file")
	if err := os.WriteFile(file, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	lost, start := filepath.Join(file, "shop.json"), time.Now()
	e, err = GetAt(lost, time.Hour, func() (string, error) { return "свежий", nil })
	if err != nil || e.Value != "свежий" || e.Fetched.Before(start) {
		t.Errorf("без записи: %+v %v", e, err)
	}
	if _, ok := Load[string](lost); ok {
		t.Error("запись не должна была получиться")
	}
	if e, err = GetAt(lost, time.Hour, func() (string, error) { return "", errors.New("нет ответа") }); err == nil || !e.Fetched.IsZero() {
		t.Errorf("ответа нет, а время есть: %+v %v", e, err)
	}
}
