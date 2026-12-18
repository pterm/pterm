package main

import (
	"io"
	"time"

	"github.com/pterm/pterm"
)

// A player sets the pace of the show. It also types the answers into the
// prompts, unless a person answers them.
//
// The typing uses only the public API. A prompt reads its keys from the
// stdin of its output, and Output.WithStdin replaces that with a pipe.
// With ModeInteractive the prompts read from the pipe as they read from
// the keyboard, and the script writes into it at the speed of a person.
// In your own tests, package ptermtest does the same in one line.
type player struct {
	// speed scales every pause. With 0 there are no pauses.
	speed float64

	// keys is where the script types. It is nil when a person answers the
	// prompts. It is also nil on a static output, where nobody can answer.
	keys *io.PipeWriter
}

func newPlayer(speed float64, interactive bool) player {
	// In a pipe, in CI or under a coding agent nothing moves, and the
	// prompts take their defaults at once. A pause would only make the
	// run slower.
	if !pterm.Default().Interactive() {
		return player{}
	}

	p := player{speed: max(speed, 0)}
	if interactive {
		return p
	}

	r, w := io.Pipe()
	p.keys = w

	pterm.SetDefault(pterm.Default().WithStdin(r).WithMode(pterm.ModeInteractive))

	return p
}

// close ends the input of the script. A prompt that still waits for it
// returns pterm.ErrInputClosed.
func (p player) close() {
	if p.keys != nil {
		_ = p.keys.Close() // closing a pipe never fails
	}
}

// pace is how much faster the show plays than the pauses in the chapters
// say. The pauses are long round numbers. Change the speed of the whole
// show here.
const pace = 1.6

// wait pauses the show for seconds, shortened by the pace and the speed.
func (p player) wait(seconds float64) {
	if p.speed == 0 {
		return
	}

	time.Sleep(time.Duration(seconds / (pace * p.speed) * float64(time.Second)))
}

// tick pauses for real seconds, for a clock that counts them. Only the
// speed flag makes it shorter.
func (p player) tick(seconds float64) {
	if p.speed == 0 {
		return
	}

	time.Sleep(time.Duration(seconds / p.speed * float64(time.Second)))
}

// keySequences are the bytes a terminal sends for the named keys.
var keySequences = map[string]string{
	"enter": "\r",
	"space": " ",
	"up":    "\x1b[A",
	"down":  "\x1b[B",
}

// answer types into the prompt that opens next. A name from keySequences
// presses that key. Other text is typed one character at a time. Call it
// right before Show. It returns at once, and the goroutine that types ends
// after the last key.
func (p player) answer(keys ...string) {
	if p.keys == nil {
		return
	}

	go func() {
		p.wait(2) // time to read the question

		for _, key := range keys {
			if seq, ok := keySequences[key]; ok {
				p.press(seq)
				p.wait(0.7)

				continue
			}

			for _, r := range key {
				p.press(string(r))
				p.wait(0.12)
			}

			p.wait(0.7)
		}
	}()
}

func (p player) press(s string) {
	// A write fails only after close, when the show has ended.
	_, _ = io.WriteString(p.keys, s)
}
