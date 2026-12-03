package main

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"github.com/TimurTurdyev/tim/internal/kit"
)

func TestSavedOnlyAsNewFile(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "a.txt")
	_ = os.WriteFile(path, []byte("прежнее"), 0o600)
	_ = os.Symlink(filepath.Join(dir, "nowhere"), filepath.Join(dir, "a 2.txt")) // висячая ссылка тоже занимает имя
	got, err := writeNew(path, []byte("новое"))
	if err != nil || filepath.Base(got) != "a 3.txt" {
		t.Fatal(got, err)
	}
	if b, _ := os.ReadFile(path); string(b) != "прежнее" {
		t.Error("существующий файл изменен")
	}
	if _, err := os.Stat(filepath.Join(dir, "nowhere")); err == nil {
		t.Error("запись прошла по ссылке")
	}
}

func TestToolRequestIsBounded(t *testing.T) {
	mux := http.NewServeMux()
	(&desktopTools{}).api(mux)
	ask := func(url string, head any, file []byte) kit.Result {
		h, _ := json.Marshal(head)
		body := append(append(binary.BigEndian.AppendUint32(nil, uint32(len(h))), h...), file...)
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, httptest.NewRequest(http.MethodPost, url, bytes.NewReader(body)))
		var r kit.Result
		if w.Header().Get("Cache-Control") != "no-store" || json.Unmarshal(w.Body.Bytes(), &r) != nil {
			t.Fatalf("ответ %d: %s", w.Code, w.Body)
		}
		return r
	}
	q := map[string]any{"tool": "json", "text": "[1]", "opt": map[string]string{"indent": "none"}}
	if r := ask("/api/tool", q, nil); r.Text != "[1]" {
		t.Errorf("%+v", r)
	}
	if r := ask("/api/tool?text=secret", q, nil); r.Fault == nil {
		t.Error("данные в адресе приняты")
	}
	if r := ask("/api/tool", map[string]any{"tool": "hash"}, make([]byte, kit.MaxFile+1)); r.Fault == nil {
		t.Error("файл больше предела принят")
	}
	if r := ask("/api/tool", map[string]any{"tool": "json", "text": string(bytes.Repeat([]byte("1"), kit.MaxText+1))}, nil); r.Fault == nil {
		t.Error("текст больше предела принят")
	}
	w := httptest.NewRecorder()
	mux.ServeHTTP(w, httptest.NewRequest(http.MethodPost, "/api/tool", bytes.NewReader([]byte{255, 255, 255, 255, 1})))
	if !bytes.Contains(w.Body.Bytes(), []byte("не дошел")) {
		t.Error("неверная длина принята:", w.Body)
	}
}
