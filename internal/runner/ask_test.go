package runner

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"
)

// Отмена до старта не дает запуститься, предел и отмена на ходу забирают и потомков.
func TestAskStops(t *testing.T) {
	mark := filepath.Join(t.TempDir(), "pid")
	gone, cancel := context.WithCancel(context.Background())
	cancel()
	for range 20 {
		if _, _, err := Ask(gone, time.Second, "", "/bin/sh", "-c", "echo x > "+mark); !errors.Is(err, context.Canceled) {
			t.Fatal(err)
		}
	}
	if _, err := os.Stat(mark); err == nil {
		t.Fatal("отмененная команда запустилась")
	}
	_, _, err := Ask(context.Background(), 300*time.Millisecond, "", "/bin/sh", "-c", "sleep 30 & echo $! > "+mark+"; wait")
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatal(err)
	}
	data, _ := os.ReadFile(mark)
	pid, err := strconv.Atoi(strings.TrimSpace(string(data)))
	if err != nil {
		t.Fatal(err)
	}
	for end := time.Now().Add(3 * time.Second); syscall.Kill(pid, 0) == nil; time.Sleep(5 * time.Millisecond) {
		if time.Now().After(end) {
			t.Fatal("потомок остался")
		}
	}
}

// Болтливая программа не занимает память сверх предела и не встает на записи.
func TestAskKeepsStart(t *testing.T) {
	out, said, err := Ask(context.Background(), 10*time.Second, "", "/bin/sh", "-c", "head -c 200000 /dev/zero; head -c 200000 /dev/zero >&2")
	if err != nil || len(out) != askMax || len(said) != askMax {
		t.Fatalf("%d и %d байт, %v", len(out), len(said), err)
	}
}
