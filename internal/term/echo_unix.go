//go:build aix || darwin || dragonfly || freebsd || linux || netbsd || openbsd || solaris

package term

import (
	"os"

	"golang.org/x/sys/unix"
)

// setEcho turns the echo of the terminal behind f on or off and reports
// whether it changed anything.
func setEcho(f *os.File, on bool) (changed bool) {
	withFD(f, func(fd uintptr) {
		tty := fdInt(fd)

		attrs, err := unix.IoctlGetTermios(tty, ioctlGetTermios)
		if err != nil || (attrs.Lflag&unix.ECHO != 0) == on {
			return
		}

		// A process in the background of its controlling terminal is
		// stopped with SIGTTOU when it changes the terminal. For a terminal
		// that is not the controlling one, the question fails and nothing
		// stops the process.
		if foreground, err := unix.IoctlGetInt(tty, unix.TIOCGPGRP); err == nil {
			if own, err := unix.Getpgid(0); err != nil || own != foreground {
				return
			}
		}

		if on {
			attrs.Lflag |= unix.ECHO
		} else {
			attrs.Lflag &^= unix.ECHO
		}

		changed = unix.IoctlSetTermios(tty, ioctlSetTermios, attrs) == nil
	})

	return changed
}
