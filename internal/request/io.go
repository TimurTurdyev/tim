package request

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"io"
	"io/fs"
	"os"
	"strings"

	"github.com/charmbracelet/x/term"

	"github.com/TimurTurdyev/tim/internal/app"
	"github.com/TimurTurdyev/tim/internal/runner"
	"github.com/TimurTurdyev/tim/internal/ui"
)

// Коды выхода; ноль - ответ получен целиком.
const (
	codeOwn     = app.ExitCode(1)
	codeInput   = app.ExitCode(2)
	codeNet     = app.ExitCode(3)
	codeStatus  = app.ExitCode(4)
	codeDiffers = app.ExitCode(5)
	codePartial = app.ExitCode(6)
	codeStop    = app.ExitCode(130)
)

var errStopped = errors.New("остановлено")

// say печатает причину и возвращает код: корень после ExitCode молчит.
func say(code app.ExitCode, text string) error {
	ui.Aside(ui.Bad, text)
	return code
}

// reject: ввод не принят, запрос не уходил.
func reject(text string) error { return say(codeInput, text) }

func stopped(text string) error {
	ui.Aside(ui.Warn, text)
	return codeStop
}

func done(err error, text string) error {
	if err != nil {
		return say(codeOwn, err.Error())
	}
	if runner.DryRun {
		text = "dry-run: ничего не записано"
	}
	ui.Aside(ui.OK, text)
	return nil
}

func readInput(ctx context.Context, path string, limit int) ([]byte, error) {
	if path == "-" {
		if term.IsTerminal(os.Stdin.Fd()) {
			return nil, errors.New("в stdin ничего не подано")
		}
		return background(ctx, func() ([]byte, error) { return readAll(os.Stdin, limit) })
	}
	return background(ctx, func() ([]byte, error) {
		f, err := os.Open(path)
		switch {
		case errors.Is(err, fs.ErrNotExist):
			return nil, errors.New("файла нет. Здесь нужен путь к файлу, а не сами данные")
		case errors.Is(err, fs.ErrPermission):
			return nil, errors.New("файл не открыть: нет прав")
		case err != nil:
			return nil, errors.New("файл не открыть")
		}
		defer func() { _ = f.Close() }()
		if st, err := f.Stat(); err == nil && st.IsDir() {
			return nil, errors.New("это папка, а нужен файл")
		}
		return readAll(f, limit)
	})
}

func readAll(r io.Reader, limit int) ([]byte, error) {
	b, err := io.ReadAll(io.LimitReader(r, int64(limit)+1))
	if err != nil {
		return nil, errors.New("не прочиталось до конца")
	}
	if len(b) > limit {
		return nil, ui.Errorf("больше %s", ui.Bytes(int64(limit)))
	}
	return b, nil
}

// background: чтение можно бросить по Ctrl+C, даже если источник молчит.
func background(ctx context.Context, read func() ([]byte, error)) ([]byte, error) {
	type got struct {
		b   []byte
		err error
	}
	ready := make(chan got, 1)
	go func() {
		b, err := read()
		ready <- got{b, err}
	}()
	select {
	case g := <-ready:
		return g.b, g.err
	case <-ctx.Done():
		return nil, errStopped
	}
}

func trimLine(b []byte) []byte {
	return bytes.TrimSuffix(bytes.TrimSuffix(b, []byte("\n")), []byte("\r"))
}

// ask спрашивает секрет с терминала без показа; stdin остается данным.
func ask(ctx context.Context, what, where string) (string, error) {
	how := ": дай файлом, --secret имя=файл, --secret-header Имя=файл или --auth-file файл"
	if runner.NoInput {
		return "", reject("нужен " + what + ", а вопросы отключены" + how)
	}
	tty, err := os.OpenFile("/dev/tty", os.O_RDWR, 0)
	if err != nil {
		return "", reject("нужен " + what + ", а терминала нет" + how)
	}
	before, err := term.GetState(tty.Fd())
	if err != nil {
		_ = tty.Close()
		return "", reject("нужен " + what + ", а терминал не отвечает" + how)
	}
	_, _ = io.WriteString(tty, "Для "+where+" нужен "+what+" (не виден): ")
	b, err := background(ctx, func() ([]byte, error) { return term.ReadPassword(tty.Fd()) })
	_ = term.Restore(tty.Fd(), before)
	_, _ = io.WriteString(tty, "\n")
	if errors.Is(err, errStopped) {
		return "", stopped("Остановлено, запрос не уходил") // без Close: на macOS он ждет конца чтения
	}
	_ = tty.Close()
	if err != nil || len(b) == 0 {
		return "", reject("ничего не введено, запрос не уходил")
	}
	return string(b), nil
}

// agree спрашивает согласие в терминале, даже когда stdin занят телом.
func agree(ctx context.Context, question string) error {
	switch {
	case runner.Yes || runner.DryRun:
		return nil
	case runner.NoInput:
		return reject("нужно согласие, а вопросы отключены: добавь -y")
	}
	tty, err := os.OpenFile("/dev/tty", os.O_RDWR, 0)
	if err != nil {
		return reject("нужно согласие, а терминала нет: добавь -y")
	}
	_, _ = io.WriteString(tty, question+" [y/N] ")
	b, err := background(ctx, func() ([]byte, error) {
		line, err := bufio.NewReader(tty).ReadString('\n')
		return []byte(line), err
	})
	if errors.Is(err, errStopped) {
		_, _ = io.WriteString(tty, "\n")
		return stopped("Остановлено, ничего не сделано")
	}
	_ = tty.Close()
	switch strings.ToLower(strings.TrimSpace(string(b))) {
	case "y", "yes", "д", "да":
		return nil
	}
	return reject("Отменено, ничего не сделано")
}

// free: имя для нового файла свободно. Проверяется до отправки, чтобы ответ не пропал.
func free(flag, path string) error {
	if path == "" {
		return nil
	}
	if _, err := os.Lstat(path); err == nil {
		return reject(flag + ": такое имя уже занято. Существующие файлы не перезаписываются")
	}
	return nil
}

// writeNew создает только новый файл с доступом владельцу; недописанный убирает.
func writeNew(path string, body []byte) error {
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if errors.Is(err, fs.ErrExist) {
		return errors.New("имя уже занято")
	}
	if err != nil {
		return errors.New("файл не создать, проверь папку и права")
	}
	mine, _ := f.Stat()
	_, err = f.Write(body)
	if e := f.Close(); err == nil {
		err = e
	}
	if err == nil {
		return nil
	}
	if now, e := os.Lstat(path); e == nil && os.SameFile(mine, now) {
		_ = os.Remove(path)
	}
	return errors.New("файл не записался до конца и убран")
}
