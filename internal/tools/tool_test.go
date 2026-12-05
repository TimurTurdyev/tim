package tools

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/spf13/cobra"

	"github.com/TimurTurdyev/tim/internal/kit"
	"github.com/TimurTurdyev/tim/internal/ui"
)

const mark = "MARKER-51c0"

// Вместо пути в аргумент могли вписать сами данные: в ошибке их быть не должно.
func TestToolErrorsKeepSecrets(t *testing.T) {
	for _, args := range [][]string{
		{"json", mark}, {"json", mark, mark}, {"json", "--" + mark}, {"json", "--indent", mark}, {"json", "https://" + mark},
		{"uuid", "--count", mark}, {"hash", "--key-file", mark, "-"}, {"diff", mark}, {"diff", "-", "-"},
		{"jsonpath", "$[" + mark, os.DevNull}, {"regex", "(" + mark, os.DevNull}, {"uuid", "--out", mark + "/x"}, {mark},
	} {
		c := &cobra.Command{Use: "tim", SilenceErrors: true, SilenceUsage: true}
		c.AddCommand(toolCommand())
		c.SetArgs(append([]string{"tool"}, args...))
		var err error
		out := ui.Capture(func() { err = c.Execute() })
		if err == nil || strings.Contains(out+err.Error(), mark) {
			t.Errorf("%s: ошибка %v, вывод %q", args[0], err, out)
		}
	}
}

// С ключом содержимое токена выводится, только если подпись верна.
func TestJWTNeedsSignature(t *testing.T) {
	e, _ := kit.Find("jwt")
	q, _ := e.Example()
	for key, fine := range map[string]bool{q.More: true, "x" + q.More: false, "": true} {
		var err error
		out := ui.Capture(func() { err = Local(context.Background(), e, kit.Request{Text: q.Text, More: key}) })
		if (err == nil) != fine || strings.Contains(out, "payload") != fine {
			t.Errorf("ключ длиной %d: ошибка %v, вывод %q", len(key), err, out)
		}
	}
}

func TestWriteNewKeepsOthers(t *testing.T) {
	dir := t.TempDir()
	busy, link, fresh := filepath.Join(dir, "busy"), filepath.Join(dir, "link"), filepath.Join(dir, "fresh")
	if err := os.WriteFile(busy, []byte("прежнее"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(dir, "nowhere"), link); err != nil {
		t.Fatal(err)
	}
	for _, p := range []string{busy, link} {
		if writeNew(context.Background(), p, []byte("новое")) == nil {
			t.Errorf("%s: занятое имя принято", filepath.Base(p))
		}
	}
	if b, _ := os.ReadFile(busy); string(b) != "прежнее" {
		t.Error("прежний файл изменен")
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if err := writeNew(ctx, fresh, []byte("x")); !errors.Is(err, errStopped) {
		t.Errorf("отмена: %v", err)
	}
	if _, err := os.Lstat(fresh); err == nil {
		t.Error("недописанный файл остался")
	}
}
