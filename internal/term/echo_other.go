//go:build !(aix || darwin || dragonfly || freebsd || linux || netbsd || openbsd || solaris || windows)

package term

import "os"

// setEcho does nothing: the platform has no terminal this package knows.
func setEcho(*os.File, bool) bool {
	return false
}
