//go:build unix

package term

import (
	"io"
	"os"

	"golang.org/x/term"
)

func inspect(w io.Writer) device {
	var d device

	withFD(w, func(fd uintptr) {
		if !term.IsTerminal(fdInt(fd)) {
			return
		}

		d.terminal = true
		d.vt = true
		d.size = sizeOfFD(fd)
	})

	return d
}

func isTerminal(v any) bool {
	var ok bool

	withFD(v, func(fd uintptr) {
		ok = term.IsTerminal(fdInt(fd))
	})

	return ok
}

// sameTerminal compares the device and inode of both files, which name the
// terminal device however often it was opened.
func sameTerminal(a, b io.Writer) bool {
	fa, ok := a.(*os.File)
	if !ok || !isTerminal(fa) {
		return false
	}

	fb, ok := b.(*os.File)
	if !ok || !isTerminal(fb) {
		return false
	}

	sa, err := fa.Stat()
	if err != nil {
		return false
	}

	sb, err := fb.Stat()
	if err != nil {
		return false
	}

	return os.SameFile(sa, sb)
}
