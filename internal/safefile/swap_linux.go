package safefile

import (
	"errors"
	"strings"

	"golang.org/x/sys/unix"
)

// empty: пустой файл с правами, списками доступа и атрибутами исходного. Имя занято - ошибка, чужой файл не трогается.
func empty(src, dir int, name string) (int, error) {
	var st unix.Stat_t
	if err := unix.Fstat(src, &st); err != nil {
		return -1, err
	}
	out, err := unix.Openat(dir, name, unix.O_CREAT|unix.O_EXCL|unix.O_WRONLY|unix.O_NOFOLLOW|unix.O_CLOEXEC, 0o600)
	if err != nil {
		return -1, err
	}
	err = unix.Fchown(out, -1, int(st.Gid))
	if err == nil {
		err = unix.Fchmod(out, st.Mode&0o7777)
	}
	if err == nil {
		err = attrs(src, out)
	}
	if err != nil {
		_ = unix.Close(out)
		_ = unix.Unlinkat(dir, name, 0)
		return -1, err
	}
	return out, nil
}

func attrs(src, out int) error {
	list := make([]byte, 1<<16)
	n, err := unix.Flistxattr(src, list)
	if errors.Is(err, unix.ENOTSUP) {
		return nil
	}
	if err != nil {
		return err
	}
	value := make([]byte, 1<<16)
	for name := range strings.SplitSeq(strings.TrimRight(string(list[:n]), "\x00"), "\x00") {
		// Метки security ставит сама система, обычному пользователю их не записать.
		if name == "" || strings.HasPrefix(name, "security.") {
			continue
		}
		k, err := unix.Fgetxattr(src, name, value)
		if err != nil {
			return err
		}
		if err := unix.Fsetxattr(out, name, value[:k], 0); err != nil {
			return err
		}
	}
	return nil
}

func swap(dir int, a, b string) error { return unix.Renameat2(dir, a, dir, b, unix.RENAME_EXCHANGE) }
