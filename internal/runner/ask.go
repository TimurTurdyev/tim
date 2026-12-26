package runner

import (
	"bytes"
	"context"
	"errors"
	"os/exec"
	"strings"
	"syscall"
	"time"
)

// askMax: сколько вывода хранить. Остальное читается и выбрасывается, иначе болтливая программа встанет на записи.
const askMax = 64 << 10

// ErrNoProgram: такой программы нет в PATH.
var ErrNoProgram = exec.ErrNotFound

// capped хранит начало вывода. Буфер не встроен: через его ReadFrom exec обошел бы предел. heard зовется один раз, когда
// в выводе появилась строка mark.
type capped struct {
	kept  bytes.Buffer
	mark  string
	heard func()
}

func (c *capped) Write(p []byte) (int, error) {
	_, _ = c.kept.Write(p[:min(len(p), max(0, askMax-c.kept.Len()))])
	if c.heard != nil && bytes.Contains(c.kept.Bytes(), []byte("\n"+c.mark+"\n")) {
		c.heard()
		c.heard = nil
	}
	return len(p), nil
}

// Ask: команда только для чтения, которой не у кого спросить: ни она, ни ее потомки не видят терминала. Отмена и
// предел времени останавливают ее вместе со всем, что она запустила, и Ask возвращается уже после этого.
// Сырой stderr отдается отдельно - показывать его нельзя, по нему только узнают причину.
func Ask(stop context.Context, limit time.Duration, stdin, name string, args ...string) (out, said string, err error) {
	return AskHearing(stop, limit, stdin, "", nil, name, args...)
}

// AskHearing: то же, но heard зовется, как только программа напечатала строку mark. Ждать в heard нельзя: пока он не
// вернулся, вывод стоит.
func AskHearing(stop context.Context, limit time.Duration, stdin, mark string, heard func(), name string, args ...string) (out, said string, err error) {
	ctx, cancel := context.WithTimeout(stop, limit)
	defer cancel()
	defer context.AfterFunc(captures, cancel)()
	if captures.Err() != nil {
		return "", "", captures.Err()
	}
	cmd := exec.CommandContext(ctx, name, args...)
	cmd.Env = append(parseEnv(), "SSH_ASKPASS_REQUIRE=never")
	cmd.Stdin = strings.NewReader(stdin)
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	cmd.Cancel = func() error {
		// Остановленная сама уже не выйдет, поэтому ее номер не достанется чужой группе, пока туда идет сигнал.
		if err := cmd.Process.Signal(syscall.SIGSTOP); err != nil {
			return err
		}
		return syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
	}
	cmd.WaitDelay = time.Second
	o, e := capped{mark: mark, heard: heard}, capped{}
	cmd.Stdout, cmd.Stderr = &o, &e
	err = cmd.Run()
	if err != nil && ctx.Err() != nil {
		err = ctx.Err()
	}
	return o.kept.String(), e.kept.String(), err
}

// ExitCode: код выхода программы, -1 - она не завершилась сама.
func ExitCode(err error) int {
	var exit *exec.ExitError
	if errors.As(err, &exit) {
		return exit.ExitCode()
	}
	return -1
}
