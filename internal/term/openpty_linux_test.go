package term

import (
	"errors"
	"os"
	"strconv"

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

	if err = unix.IoctlSetPointerInt(fd, unix.TIOCSPTLCK, 0); err != nil {
		return nil, nil, err
	}

	n, err := unix.IoctlGetUint32(fd, unix.TIOCGPTN)
	if err != nil {
		return nil, nil, err
	}

	slave, err = os.OpenFile("/dev/pts/"+strconv.FormatUint(uint64(n), 10), os.O_RDWR|unix.O_NOCTTY|unix.O_CLOEXEC, 0)
	if err != nil {
		return nil, nil, err
	}

	return m, slave, nil
}

// setPTYSize sets the window size of the pseudo terminal behind master.
func setPTYSize(master *os.File, width, height uint16) error {
	return unix.IoctlSetWinsize(fdInt(master.Fd()), unix.TIOCSWINSZ, &unix.Winsize{Col: width, Row: height})
}
