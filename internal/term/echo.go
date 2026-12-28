package term

import (
	"io"
	"os"
	"sync"
)

// echoOff counts, per input file, the callers of [DisableEcho] that have not
// restored the echo yet. Only the first of them turns the echo off and only
// the last turns it on again.
var echoOff struct {
	sync.Mutex

	holders map[*os.File]int
}

// DisableEcho stops the terminal behind in from echoing what the user types
// and returns the function that lets it echo again. A nil in stands for
// [os.Stdin] at the time of the call.
//
// Output that redraws itself needs this: an echoed Enter moves the cursor
// down a row, and the next redraw then misses the row it wants to erase.
// Everything else about the input stays as it is. Lines are still edited by
// the terminal, and Ctrl+C still sends its signal.
//
// DisableEcho does nothing, and returns a function that does nothing, when
// in is no terminal, when the echo is off already, as in the raw mode of a
// key reader, and when the process runs in the background of its terminal,
// where changing the terminal would stop it.
//
// The returned function may be called more than once. It turns the echo on
// in whatever mode the terminal is in by then, so pair the two calls like
// brackets with those of anything else that changes the mode: a key reader
// that enters raw mode after DisableEcho leaves it before the echo is
// restored.
func DisableEcho(in io.Reader) (restore func()) {
	if in == nil {
		in = os.Stdin
	}

	f, ok := in.(*os.File)
	if !ok || f == nil {
		return func() {}
	}

	echoOff.Lock()
	defer echoOff.Unlock()

	if echoOff.holders[f] == 0 && !setEcho(f, false) {
		return func() {}
	}

	if echoOff.holders == nil {
		echoOff.holders = make(map[*os.File]int)
	}

	echoOff.holders[f]++

	return sync.OnceFunc(func() {
		echoOff.Lock()
		defer echoOff.Unlock()

		echoOff.holders[f]--

		if echoOff.holders[f] > 0 {
			return
		}

		delete(echoOff.holders, f)
		setEcho(f, true)
	})
}
