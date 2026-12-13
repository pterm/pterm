//go:build unix

package term

import (
	"io"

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
