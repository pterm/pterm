package term

import (
	"io"
	"sync"
	"time"

	"golang.org/x/term"
)

// Size is a terminal size in character cells. A zero field means the
// dimension is unknown.
type Size struct {
	Width  int
	Height int
}

// SizeOf returns the size to lay out output for w. The width comes from
// PTERM_WIDTH, then from the terminal, then from COLUMNS. The height comes
// from the terminal, then from LINES. A dimension that none of them provides
// stays 0: callers treat it as unknown instead of guessing 80 columns.
func SizeOf(w io.Writer, env Env) Size {
	return resolveSize(terminalSize(w), env)
}

func resolveSize(terminal Size, env Env) Size {
	size := Size{Width: env.cells("PTERM_WIDTH"), Height: max(terminal.Height, 0)}

	if size.Width == 0 {
		size.Width = max(terminal.Width, 0)
	}

	if size.Width == 0 {
		size.Width = env.cells("COLUMNS")
	}

	if size.Height == 0 {
		size.Height = env.cells("LINES")
	}

	return size
}

func terminalSize(w io.Writer) Size {
	var size Size

	withFD(w, func(fd uintptr) {
		size = sizeOfFD(fd)
	})

	return size
}

// sizeOfFD returns the window size of the terminal behind fd. It is zero when
// fd is no terminal, and for a Cygwin or MSYS2 pty on Windows, whose size
// Windows does not know.
func sizeOfFD(fd uintptr) Size {
	width, height, err := term.GetSize(fdInt(fd))
	if err != nil {
		return Size{}
	}

	return Size{Width: width, Height: height}
}

// SizeWatcher delivers the size of a terminal each time it changes. Create
// one with [WatchSize] and release it with [SizeWatcher.Stop].
type SizeWatcher struct {
	// C receives the size after each change, as [SizeOf] reports it. It holds
	// one size; a newer size replaces one nobody received yet.
	C <-chan Size

	stop chan struct{}
	done chan struct{}
	once sync.Once
}

// WatchSize starts watching the size of w's terminal. On Unix the watcher
// wakes on SIGWINCH, on Windows it polls the console four times a second.
// When w is no terminal the watcher never fires and runs no goroutine.
//
// The watcher holds on to w until Stop returns.
func WatchSize(w io.Writer, env Env) *SizeWatcher {
	if !isTerminal(w) {
		return &SizeWatcher{C: make(chan Size)}
	}

	return watchResize(func() Size { return SizeOf(w, env) })
}

// Stop ends the watch and waits until its goroutine has exited. It may be
// called more than once. C stays open.
func (w *SizeWatcher) Stop() {
	if w.stop == nil {
		return
	}

	w.once.Do(func() { close(w.stop) })
	<-w.done
}

// newWatcher starts a goroutine that calls size each time wake fires and sends
// the result to C when it differs from the last size. release runs when the
// goroutine exits.
func newWatcher[T any](wake <-chan T, release func(), size func() Size) *SizeWatcher {
	c := make(chan Size, 1)
	w := &SizeWatcher{C: c, stop: make(chan struct{}), done: make(chan struct{})}
	last := size()

	go func() {
		defer close(w.done)
		defer release()

		for {
			select {
			case <-w.stop:
				return
			case <-wake:
			}

			current := size()
			if current == last {
				continue
			}

			last = current

			// This goroutine is the only sender, so after the drain the send
			// cannot block.
			select {
			case <-c:
			default:
			}

			c <- current
		}
	}()

	return w
}

// pollSize returns a watcher that calls size every interval.
func pollSize(size func() Size, interval time.Duration) *SizeWatcher {
	ticker := time.NewTicker(interval)

	return newWatcher(ticker.C, ticker.Stop, size)
}
