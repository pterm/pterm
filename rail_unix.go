//go:build unix

package pterm

import (
	"io/fs"
	"os"
	"syscall"
)

// sameFile reports whether a and b are one regular file, or one pipe or
// socket. A pipe or socket counts only with an inode that is not zero,
// since a system that reports none for them would make every pair the
// same. A device such as /dev/null is never the same as anything: it shows
// nothing of what it gets.
func sameFile(a, b *os.File) bool {
	ia, err := a.Stat()
	if err != nil {
		return false
	}

	ib, err := b.Stat()
	if err != nil {
		return false
	}

	const stream = fs.ModeNamedPipe | fs.ModeSocket

	switch {
	case ia.Mode().IsRegular() && ib.Mode().IsRegular():
		return os.SameFile(ia, ib)

	case ia.Mode()&stream != 0 && ib.Mode()&stream != 0:
		sa, okA := ia.Sys().(*syscall.Stat_t)
		sb, okB := ib.Sys().(*syscall.Stat_t)

		return okA && okB && sa.Ino != 0 && sa.Dev == sb.Dev && sa.Ino == sb.Ino
	}

	return false
}
