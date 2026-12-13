//go:build !unix && !windows

package term

func watchResize(func() Size) *SizeWatcher {
	return &SizeWatcher{C: make(chan Size)}
}
