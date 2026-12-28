//go:build unix

package term

import (
	"os"
	"os/signal"

	"golang.org/x/sys/unix"
)

// watchResize wakes on SIGWINCH, which the kernel sends to the foreground
// process group of a terminal when its window size changes.
func watchResize(size func() Size) *SizeWatcher {
	signals := make(chan os.Signal, 1)
	signal.Notify(signals, unix.SIGWINCH)

	return newWatcher(signals, func() { signal.Stop(signals) }, size)
}
