//go:build aix || linux || solaris

package term

import "golang.org/x/sys/unix"

// The ioctl requests that read and write the attributes of a terminal.
const (
	ioctlGetTermios = unix.TCGETS
	ioctlSetTermios = unix.TCSETS
)
