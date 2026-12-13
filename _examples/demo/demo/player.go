package main

import (
	"io"
	"time"

	"github.com/pterm/pterm"
)

// A player sets the pace of the show and, unless a person answers, types
// the answers into the prompts.
//
// The typing uses nothing but the public API: a prompt reads its keys from
// the stdin of its output, and Output.WithStdin swaps that for a pipe. With
// ModeInteractive the prompts open on that pipe as they would on the
// keyboard, and the script writes into it at a human pace. Your own tests
// do the same in one line with package ptermtest.
type player struct {
	// speed scales every pause; 0 means no pauses at all.
	speed float64

	// keys is where the script types. It is nil when a person answers the
	// prompts, or when nobody can because the output is static.
	keys *io.PipeWriter
}

func newPlayer(speed float64, interactive bool) player {
	// In a pipe, in CI or under an agent nothing animates and the prompts
	// take their defaults at once, so waiting would only slow the run.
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

// close ends the script input; a prompt still waiting for it returns
// pterm.ErrInputClosed.
func (p player) close() {
	if p.keys != nil {
		_ = p.keys.Close() // closing a pipe never fails
	}
}

// pace is how much faster than written the show plays. The pauses in the
// chapters are generous round numbers; tune the whole show here.
const pace = 1.6

// wait pauses the show for seconds, shortened by the pace and the speed.
func (p player) wait(seconds float64) {
	if p.speed == 0 {
		return
	}

	time.Sleep(time.Duration(seconds / (pace * p.speed) * float64(time.Second)))
}

// tick pauses for real seconds, for a clock that counts in them. Only
// the speed flag shortens it.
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

// answer types into the prompt that opens next: a name from keySequences
// presses that key, any other text is typed one character at a time. Call
// it right before Show. It returns at once; the typing goroutine ends when
// the prompt has read the last key.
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
	// A write fails only after close, when the show is over.
	_, _ = io.WriteString(p.keys, s)
}
