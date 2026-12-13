package main

import (
	"os"

	"golang.org/x/sys/unix"
)

// The requests that read and set the modes of a terminal.
const (
	ioctlGetTermios = unix.TIOCGETA
	ioctlSetTermios = unix.TIOCSETA
)

// echoes reports whether the pty behind its controller f echoes input, which
// it does while no program reads the input in raw mode.
func echoes(f *os.File) bool {
	t, err := unix.IoctlGetTermios(int(f.Fd()), ioctlGetTermios)
	if err != nil {
		return false
	}

	return t.Lflag&unix.ECHO != 0
}
