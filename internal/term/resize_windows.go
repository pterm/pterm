//go:build windows

package term

import "time"

// resizePollInterval is how often a watcher asks the console for its size.
// Windows has no resize signal; it queues a resize event in the console input,
// which belongs to whoever reads the input.
const resizePollInterval = 250 * time.Millisecond

func watchResize(size func() Size) *SizeWatcher {
	return pollSize(size, resizePollInterval)
}
