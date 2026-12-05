package tools

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"io"
	"io/fs"
	"os"
	"strings"
	"unicode/utf8"

	"github.com/charmbracelet/x/term"

	"github.com/TimurTurdyev/tim/internal/kit"
	"github.com/TimurTurdyev/tim/internal/runner"
	"github.com/TimurTurdyev/tim/internal/ui"
)

const (
	maxKey = 1 << 20
	chunk  = 64 << 10
)

// read собирает входы; каждый читается не дальше своего предела.
func (j *job) read(ctx context.Context) error {
	if j.given || j.entry.None {
		return nil
	}
	limit, raw := kit.MaxText, j.spec.raw || j.entry.ID == "qr" && j.opt["mode"] == "off"
	if raw {
		limit = kit.FileLimit(j.entry.ID)
	}
	var err error
	if j.exprFile != "" {
		b, err := j.load(ctx, j.exprFile, kit.MaxText)
		if err != nil {
			return second(err)
		}
		j.expr = trimLine(string(b))
	}
	if j.key, err = j.loadKey(ctx); err != nil {
		return err
	}
	if j.input, err = j.load(ctx, j.first, limit); err != nil {
		return err
	}
	if j.second != "" {
		if j.other, err = j.load(ctx, j.second, limit); err != nil {
			return second(err)
		}
		j.other = bytes.TrimPrefix(j.other, []byte(bom))
	}
	if !raw && (!utf8.Valid(j.input) || !utf8.Valid(j.other)) {
		return ui.Verdictf("на входе не текст UTF-8: сначала переведи его в эту кодировку")
	}
	return nil
}

func (j *job) loadKey(ctx context.Context) ([]byte, error) {
	switch {
	case j.askKey && j.keyFile != "":
		return nil, errors.New("--ask-key и --key-file - по одному за раз")
	case j.askKey:
		return askSecret(ctx)
	case j.keyFile == "":
		return nil, nil
	}
	b, err := j.load(ctx, j.keyFile, maxKey)
	if err != nil {
		return nil, ui.Errorf("ключ: %w", err)
	}
	b = []byte(trimLine(string(b)))
	if len(b) == 0 {
		return nil, errors.New("ключ: файл пустой")
	}
	return b, nil
}

func (j *job) load(ctx context.Context, path string, limit int) ([]byte, error) {
	if path != "-" {
		return background(ctx, func() ([]byte, error) { return loadFile(path, limit) })
	}
	if !toTerminal(os.Stdin) {
		return background(ctx, func() ([]byte, error) { return readAll(os.Stdin, limit) })
	}
	if runner.NoInput || ui.Captured() {
		return nil, errors.New("данных нет: подай их через stdin или назови файл")
	}
	if j.entry.Line {
		ui.Aside(ui.Dim, j.entry.Title+": введи строку и нажми Enter")
		return background(ctx, func() ([]byte, error) {
			line, err := bufio.NewReader(os.Stdin).ReadString('\n')
			if errors.Is(err, io.EOF) {
				err = nil
			}
			return []byte(trimLine(line)), err
		})
	}
	ui.Aside(ui.Dim, j.entry.Title+": введи данные, в конце Ctrl+D с новой строки")
	return background(ctx, func() ([]byte, error) { return readAll(os.Stdin, limit) })
}

func loadFile(path string, limit int) ([]byte, error) {
	if strings.Contains(path, "://") {
		return nil, errors.New("адреса в сети не читаются: скачай сам, например curl, и подай через stdin")
	}
	f, err := os.Open(path)
	if err != nil {
		return nil, openError(err)
	}
	defer func() { _ = f.Close() }()
	if st, err := f.Stat(); err == nil && st.IsDir() {
		return nil, errors.New("это папка, а нужен файл")
	}
	return readAll(f, limit)
}

// openError: причина без пути - вместо него могли вписать сами данные.
func openError(err error) error {
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return errors.New("файла нет. Сами данные в команде не пишутся: подай их через stdin")
	case errors.Is(err, fs.ErrPermission):
		return errors.New("файл не открыть: нет прав")
	}
	return errors.New("файл не открыть")
}

func readAll(r io.Reader, limit int) ([]byte, error) {
	b, err := io.ReadAll(io.LimitReader(r, int64(limit)+1))
	if err != nil {
		return nil, errors.New("данные не прочитались до конца")
	}
	if len(b) > limit {
		return nil, ui.Errorf("данных больше %d МБ: столько за раз не обрабатывается", limit>>20)
	}
	return b, nil
}

// background: чтение можно бросить по Ctrl+C, даже если источник молчит.
func background(ctx context.Context, read func() ([]byte, error)) ([]byte, error) {
	type got struct {
		b   []byte
		err error
	}
	done := make(chan got, 1)
	go func() {
		b, err := read()
		done <- got{b, err}
	}()
	select {
	case g := <-done:
		return g.b, g.err
	case <-ctx.Done():
		return nil, errStopped
	}
}

// askSecret читает ключ с терминала без показа; stdin при этом остается данным.
func askSecret(ctx context.Context) ([]byte, error) {
	if runner.NoInput || ui.Captured() {
		return nil, errors.New("--ask-key спрашивает в терминале, а вопросы отключены: возьми --key-file")
	}
	tty, err := os.OpenFile("/dev/tty", os.O_RDWR, 0)
	if err != nil {
		return nil, errors.New("--ask-key: терминала нет, возьми --key-file")
	}
	before, err := term.GetState(tty.Fd())
	if err != nil {
		_ = tty.Close()
		return nil, errors.New("--ask-key: терминал не отвечает, возьми --key-file")
	}
	_, _ = io.WriteString(tty, "Ключ (не виден): ")
	b, err := background(ctx, func() ([]byte, error) { return term.ReadPassword(tty.Fd()) })
	_ = term.Restore(tty.Fd(), before)
	_, _ = io.WriteString(tty, "\n")
	if errors.Is(err, errStopped) {
		return nil, err // без Close: на macOS он ждет, пока закончится чтение, а оно еще идет
	}
	_ = tty.Close()
	if err != nil {
		return nil, errors.New("ключ с терминала не прочитан")
	}
	if len(b) == 0 {
		return nil, errors.New("ключ не введен")
	}
	return b, nil
}

// freeName заранее говорит, что имя занято, пока данные еще не читались.
func freeName(path string) error {
	if path == "" {
		return nil
	}
	if _, err := os.Lstat(path); err == nil {
		return errors.New("--out: такое имя уже занято. Существующие файлы не перезаписываются")
	}
	return nil
}

// writeNew создает только новый файл; недописанный убирает.
func writeNew(ctx context.Context, path string, body []byte) error {
	if runner.DryRun {
		ui.Aside(ui.Dim, "dry-run: новый файл не записан, в нем было бы "+ui.Count(len(body), "байт", "байта", "байт"))
		return freeName(path)
	}
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if errors.Is(err, fs.ErrExist) {
		return freeName(path)
	}
	if err != nil {
		return errors.New("--out: файл не создать, проверь папку и права")
	}
	mine, _ := f.Stat()
	err = copyTo(ctx, f, body)
	if e := f.Close(); err == nil {
		err = e
	}
	if err == nil {
		return nil
	}
	// Убираем только свой файл: имя за это время могли занять другим.
	if now, e := os.Lstat(path); e == nil && os.SameFile(mine, now) {
		_ = os.Remove(path)
	}
	if errors.Is(err, errStopped) {
		return err
	}
	return errors.New("--out: файл не записался до конца и убран")
}

// pour пишет результат в stdout: ошибка записи - ошибка команды.
func pour(ctx context.Context, body []byte) error {
	// Запись в трубу, которую никто не читает, сама не прервется: ждем ее или отмены.
	_, err := background(ctx, func() ([]byte, error) { return nil, copyTo(ctx, ui.Writer(), body) })
	if err != nil && !errors.Is(err, errStopped) {
		return errors.New("результат не вывелся до конца")
	}
	return err
}

func copyTo(ctx context.Context, w io.Writer, body []byte) error {
	for len(body) > 0 {
		if ctx.Err() != nil {
			return errStopped
		}
		n := min(chunk, len(body))
		if _, err := w.Write(body[:n]); err != nil {
			return err
		}
		body = body[n:]
	}
	return nil
}

func second(err error) error {
	if errors.Is(err, errStopped) {
		return err
	}
	return ui.Errorf("второй вход: %w", err)
}

// trimLine снимает один перенос строки в конце: его добавляют echo и редакторы.
func trimLine(s string) string {
	return strings.TrimSuffix(strings.TrimSuffix(s, "\n"), "\r")
}

func toTerminal(f *os.File) bool { return term.IsTerminal(f.Fd()) }
