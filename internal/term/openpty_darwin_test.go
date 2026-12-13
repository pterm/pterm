package term

import (
	"errors"
	"os"
	"syscall"
	"unsafe"

	"golang.org/x/sys/unix"
)

// openPTY opens a pseudo terminal pair. The caller closes both files.
func openPTY() (master, slave *os.File, err error) {
	m, err := os.OpenFile("/dev/ptmx", os.O_RDWR|unix.O_NOCTTY|unix.O_CLOEXEC, 0)
	if err != nil {
		return nil, nil, err
	}

	defer func() {
		if err != nil {
			err = errors.Join(err, m.Close())
		}
	}()

	fd := fdInt(m.Fd())

	if err = unix.IoctlSetInt(fd, unix.TIOCPTYGRANT, 0); err != nil {
		return nil, nil, err
	}

	if err = unix.IoctlSetInt(fd, unix.TIOCPTYUNLK, 0); err != nil {
		return nil, nil, err
	}

	// x/sys/unix has no wrapper for TIOCPTYGNAME, which fills a 128 byte
	// buffer with the path of the slave device.
	var name [128]byte

	_, _, errno := syscall.Syscall(syscall.SYS_IOCTL, m.Fd(), uintptr(unix.TIOCPTYGNAME), uintptr(unsafe.Pointer(&name[0]))) //nolint:gosec // The kernel writes at most 128 bytes into name.
	if errno != 0 {
		return nil, nil, errno
	}

	slave, err = os.OpenFile(unix.ByteSliceToString(name[:]), os.O_RDWR|unix.O_NOCTTY|unix.O_CLOEXEC, 0)
	if err != nil {
		return nil, nil, err
	}

	return m, slave, nil
}

// setPTYSize sets the window size of the pseudo terminal behind master.
func setPTYSize(master *os.File, width, height uint16) error {
	return unix.IoctlSetWinsize(fdInt(master.Fd()), unix.TIOCSWINSZ, &unix.Winsize{Col: width, Row: height})
}
