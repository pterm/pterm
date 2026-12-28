package input

import (
	"context"
	"errors"
	"io"
	"os"
	"slices"
	"sync"
	"sync/atomic"

	"atomicgo.dev/keyboard"
	"atomicgo.dev/keyboard/keys"
	"github.com/pterm/pterm/internal/term"
)

// ErrClosed reports that the input ended, or that reading it failed, before
// a listener stopped.
var ErrClosed = errors.New("pterm: input closed")

// A Source reads key presses from one input for any number of listeners,
// one after another. Input that a listener read but did not take, such as
// keys typed ahead for the next prompt, goes to the next listener.
//
// The terminal on os.Stdin is read through the keyboard module, which
// switches it to raw mode while a listener runs and restores it before
// Listen returns. There an Escape key press arrives after 50 milliseconds
// without more input. Every other reader is decoded without timing, as a
// script: a lone ESC is the Escape key only at the end of the input, so a
// script writes "\x1b[27u" for an Escape that more keys follow.
//
// A reader that implements [Script] has its keys handled strictly in
// order, see [Turn.InOrder].
//
// A read of a reader that is no terminal cannot be interrupted. When a
// listener ends while such a read blocks, the read stays in flight on its
// goroutine until the reader returns, and its result goes to the next
// listener.
type Source struct {
	// turn is held by the running listener, so listeners take turns.
	turn chan struct{}

	// reader decodes a script; it is nil for the terminal on os.Stdin.
	reader *keyboard.Reader

	// inOrder is set for a Script that asks for it.
	inOrder bool

	// rest holds key presses that a listener read and did not take: the
	// rest of a run of characters it stopped in the middle of, and what it
	// handed back with [Turn.Unread]. Only the holder of the turn uses it.
	rest []Key
}

// stdin is the one source of the terminal on os.Stdin. The keyboard module
// reads that terminal through one reader for the whole process, so two
// sources of it would compete for each key press.
var stdin = sync.OnceValue(func() *Source {
	return &Source{turn: make(chan struct{}, 1)}
})

// NewSource returns a source that reads key presses from r. Every call for
// the terminal on os.Stdin returns the same source, so that listeners of
// any number of outputs take turns on it.
func NewSource(r io.Reader) *Source {
	if stdinTerminal(r) {
		return stdin()
	}

	sc, ok := r.(Script)

	return &Source{turn: make(chan struct{}, 1), reader: keyboard.NewReader(r), inOrder: ok && sc.InOrder()}
}

// A Script is a reader of key presses that were all written ahead, such as
// the keys of a test. InOrder returns true for one whose keys must be
// handled strictly in order, see [Turn.InOrder].
type Script interface {
	io.Reader
	InOrder() bool
}

// stdinTerminal is isStdinTerminal. Tests replace it.
var stdinTerminal = isStdinTerminal

// isStdinTerminal reports whether r is os.Stdin and a terminal, the one
// input that the keyboard module reads in raw mode.
func isStdinTerminal(r io.Reader) bool {
	f, ok := r.(*os.File)

	return ok && f != nil && f.Fd() == os.Stdin.Fd() && term.IsTerminal(f)
}

// A Turn is the right of one listener to read a source. While it is held,
// every other listener of the source waits in [Source.Take] or
// [Source.Listen].
type Turn struct {
	s *Source

	// released is set by the first Release.
	released atomic.Bool
}

// Take waits until no other listener holds the turn of the source and
// returns the turn, or ctx.Err() if ctx is done first. The caller must
// call [Turn.Release].
func (s *Source) Take(ctx context.Context) (*Turn, error) {
	select {
	case s.turn <- struct{}{}:
	case <-ctx.Done():
		return nil, ctx.Err()
	}

	// A done context loses against a free turn in the select above.
	if err := ctx.Err(); err != nil {
		<-s.turn

		return nil, err
	}

	return &Turn{s: s}, nil
}

// Release hands the turn to the next listener. Later calls do nothing.
func (t *Turn) Release() {
	if t.released.Swap(true) {
		return
	}

	<-t.s.turn
}

// InOrder reports whether the keys of the source must be handled strictly
// in the order they were read. A listener that acts on some keys at once,
// such as a prompt on Ctrl+C while it still handles earlier keys, waits
// for the keys before them instead: in a script, an Escape and a Ctrl+C
// after it are meant for two prompts.
func (t *Turn) InOrder() bool {
	return t.s.inOrder
}

// Unread hands keys back to the source, in front of every key that it has
// not delivered yet, so that the next listener gets them first. A listener
// that took keys it did not use gives them back this way before it
// releases its turn.
func (t *Turn) Unread(keys ...Key) {
	if len(keys) == 0 {
		return
	}

	s := t.s
	s.rest = append(slices.Clip(keys), s.rest...)
}

// Listen calls onKey for every key press until onKey stops it or returns
// an error, or ctx is done. It waits while another listener of the source
// runs. It is [Source.Take], [Turn.Listen] and [Turn.Release] in one.
//
// Listen returns nil when onKey stops it, the error of onKey, ctx.Err()
// when ctx is done, and [ErrClosed] when the input ends first.
func (s *Source) Listen(ctx context.Context, onKey func(k Key) (stop bool, err error)) error {
	t, err := s.Take(ctx)
	if err != nil {
		return err
	}

	defer t.Release()

	return t.Listen(ctx, onKey)
}

// Listen calls onKey for every key press until onKey stops it or returns
// an error, or ctx is done. The keys that a former listener left come
// first. A key press that onKey stops at counts as taken. Listen may be
// called again on the same turn.
//
// Listen returns nil when onKey stops it, the error of onKey, ctx.Err()
// when ctx is done, and [ErrClosed] when the input ends first.
func (t *Turn) Listen(ctx context.Context, onKey func(k Key) (stop bool, err error)) error {
	s := t.s

	if err := ctx.Err(); err != nil {
		return err
	}

	stopped := false

	deliver := func(pressed []Key) (bool, error) {
		for i, k := range pressed {
			stop, err := onKey(k)
			if err != nil || stop {
				s.rest = append(s.rest, pressed[i+1:]...)
				stopped = true

				return true, err
			}
		}

		return false, nil
	}

	if rest := s.rest; len(rest) > 0 {
		s.rest = nil

		if stop, err := deliver(rest); stop {
			return err
		}
	}

	callback := func(k keys.Key) (bool, error) { return deliver(keysOf(k)) }

	var err error
	if s.reader == nil {
		err = keyboard.ListenContext(ctx, callback)
	} else {
		err = s.reader.Listen(ctx, callback)
	}

	switch {
	case stopped || err == nil:
		return err
	case errors.Is(err, context.Canceled), errors.Is(err, context.DeadlineExceeded):
		if ctx.Err() != nil {
			return ctx.Err()
		}

		return err

	case errors.Is(err, keyboard.ErrAlreadyListening):
		return err
	}

	return ErrClosed
}
