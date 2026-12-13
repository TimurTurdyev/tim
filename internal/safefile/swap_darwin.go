package safefile

import "golang.org/x/sys/unix"

// cloneACL: CLONE_ACL из sys/clonefile.h, в x/sys его нет.
const cloneACL = 0x4

// empty: пустой файл с правами, списками доступа и атрибутами исходного. Имя занято - ошибка, чужой файл не трогается.
func empty(src, dir int, name string) (int, error) {
	if err := unix.Fclonefileat(src, dir, name, cloneACL); err != nil {
		return -1, err
	}
	out, err := unix.Openat(dir, name, unix.O_WRONLY|unix.O_TRUNC|unix.O_NOFOLLOW|unix.O_CLOEXEC, 0)
	if err != nil {
		_ = unix.Unlinkat(dir, name, 0)
	}
	return out, err
}

func swap(dir int, a, b string) error { return unix.RenameatxNp(dir, a, dir, b, unix.RENAME_SWAP) }
