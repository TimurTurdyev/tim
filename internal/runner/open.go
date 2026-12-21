package runner

import (
	"errors"
	"os"
	"runtime"

	"github.com/TimurTurdyev/tim/internal/ui"
)

// OpenBrowser открывает адрес или файл в приложении по умолчанию. Без графики (сервер по ssh)
// открывать нечем - печатаем, что открыть. На Debian open - это openvt, его не трогаем.
func OpenBrowser(target string) error {
	if runtime.GOOS == "darwin" {
		return Run("open", target)
	}
	if (os.Getenv("DISPLAY") == "" && os.Getenv("WAYLAND_DISPLAY") == "") || !Has("xdg-open") {
		ui.Println(ui.Dim("открыть нечем, адрес: ") + target)
		return nil
	}
	return Run("xdg-open", target)
}

// HasClipboard: есть чем положить текст в буфер обмена.
func HasClipboard() bool { return Has("pbcopy") || Has("xclip") }

// ToClipboard кладёт текст в буфер обмена: pbcopy на macOS, xclip на Linux; без них - ничего.
func ToClipboard(s string) { _ = Copy(s) }

// Copy: то же, но с ответом, легло ли.
func Copy(s string) error {
	var err error
	switch {
	case Has("pbcopy"):
		_, err = OutputStdin(s, "pbcopy")
	case Has("xclip"):
		_, err = OutputStdin(s, "xclip", "-selection", "clipboard")
	default:
		return errors.New("буфер обмена недоступен: нет ни pbcopy, ни xclip")
	}
	return err
}
