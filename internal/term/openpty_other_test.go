//go:build unix && !linux && !darwin

package term

import (
	"errors"
	"os"
)

func openPTY() (master, slave *os.File, err error) {
	return nil, nil, errors.ErrUnsupported
}

func setPTYSize(*os.File, uint16, uint16) error {
	return errors.ErrUnsupported
}
