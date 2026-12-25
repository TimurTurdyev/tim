package update

import (
	"path/filepath"
	"strings"

	"golang.org/x/sys/unix"
)

// Origin: скачанное macOS запускает из временной копии, смонтированной с настоящего места. Его она и называет.
func Origin(bundle string) string {
	var at unix.Statfs_t
	if !strings.Contains(bundle, translocated) || unix.Statfs(bundle, &at) != nil {
		return bundle
	}
	if from := unix.ByteSliceToString(at.Mntfromname[:]); filepath.Ext(from) == ".app" {
		return from
	}
	return bundle
}
