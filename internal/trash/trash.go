// Package trash: в Корзину, откуда можно вернуть, а не rm.
package trash

import (
	"cmp"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"time"

	"github.com/TimurTurdyev/tim/internal/paths"
	"github.com/TimurTurdyev/tim/internal/runner"
	"github.com/TimurTurdyev/tim/internal/shellq"
	"github.com/TimurTurdyev/tim/internal/ui"
)

// answerWithin: перенос из Загрузок может ждать, пока человек ответит macOS, пускать ли туда.
const answerWithin = 5 * time.Minute

// Move: в Корзину, откуда можно вернуть, а не rm.
func Move(path string) error {
	switch {
	case runtime.GOOS == "darwin":
		return finder(path)
	case runner.Has("gio"):
		return runner.Run("gio", "trash", path)
	case runner.Has("trash-put"):
		return runner.Run("trash-put", path)
	case runtime.GOOS == "linux":
		return freedesktop(path)
	}
	return ui.Errorf("не нашел, чем класть в Корзину; %s не тронут", path)
}

// finder просит саму систему: программа trash появилась только в macOS 15 и причину отказа называет неразборчиво.
func finder(path string) error {
	const move = `function run(a) {
	ObjC.import("Foundation")
	const e = $()
	if (!$.NSFileManager.defaultManager.trashItemAtURLResultingItemURLError($.NSURL.fileURLWithPath(a[0]), null, e)) throw ObjC.unwrap(e.localizedDescription)
}`
	ui.Println(ui.Dim("$ trash " + shellq.Join([]string{path})))
	if runner.DryRun {
		return nil
	}
	_, err := runner.OutputWithin(answerWithin, "osascript", "-l", "JavaScript", "-e", move, path)
	if err == nil {
		return nil
	}
	_, why, _ := strings.Cut(err.Error(), "execution error: ")
	why = strings.TrimSuffix(strings.TrimPrefix(why, "Error: "), " (-2700)")
	return ui.Errorf("macOS не приняла в Корзину: %s", cmp.Or(why, err.Error()))
}

// freedesktop: Корзина по спецификации freedesktop - так её видят файловые менеджеры Linux
// и trash-cli. Работает в пределах одного диска: перенос, а не копирование.
func freedesktop(path string) error {
	dir := filepath.Join(paths.Home(), ".local", "share", "Trash")
	name := filepath.Base(path) + "." + strconv.FormatInt(time.Now().Unix(), 10)
	info := fmt.Sprintf("[Trash Info]\nPath=%s\nDeletionDate=%s\n", path, time.Now().Format("2006-01-02T15:04:05"))
	ui.Println(ui.Dim("$ mv " + shellq.Join([]string{path, filepath.Join(dir, "files", name)})))
	if runner.DryRun {
		return nil
	}
	for _, sub := range []string{"files", "info"} {
		if err := os.MkdirAll(filepath.Join(dir, sub), 0o700); err != nil {
			return err
		}
	}
	if err := os.WriteFile(filepath.Join(dir, "info", name+".trashinfo"), []byte(info), 0o600); err != nil {
		return err
	}
	if err := os.Rename(path, filepath.Join(dir, "files", name)); err != nil {
		return ui.Errorf("в Корзину не перенести (другой диск?): %v; %s не тронут", err, path)
	}
	return nil
}
