//go:build linux || darwin

package main

import (
	"io"
	"os"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/creack/pty"
	"golang.org/x/sys/unix"
)

// TestForwardReplies checks that a reply reaches a program that reads in raw
// mode, and that one is dropped once the pty echoes again or the program has
// exited, where the pty would echo it into the screenshot.
func TestForwardReplies(t *testing.T) {
	tests := []struct {
		name   string
		echo   bool
		exited bool
		want   bool
	}{
		{"echo off, running", false, false, true},
		{"echo on, running", true, false, false},
		{"echo off, exited", false, true, false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ptmx, tty, err := pty.Open()
			if err != nil {
				t.Skipf("no pty: %v", err)
			}

			defer func() { _ = ptmx.Close() }()
			defer func() { _ = tty.Close() }()

			setMode(t, tty, tt.echo)

			var exited atomic.Bool

			exited.Store(tt.exited)

			replies, write := io.Pipe()
			done := make(chan struct{})

			go func() {
				defer close(done)

				forwardReplies(ptmx, replies, &exited)
			}()

			const reply = "\x1b]11;rgb:fafa/fafa/fafa\a"

			if _, err := io.WriteString(write, reply); err != nil {
				t.Fatal(err)
			}

			_ = write.Close() // ends forwardReplies

			<-done

			got := readAvailable(t, tty)
			if forwarded := strings.Contains(got, "11;rgb"); forwarded != tt.want {
				t.Errorf("forwardReplies(%s) forwarded = %v (input %q); want %v", tt.name, forwarded, got, tt.want)
			}
		})
	}
}

// setMode switches off canonical mode, so input is readable byte by byte,
// and sets the echo. A program waiting for an answer has the echo off.
func setMode(t *testing.T, tty *os.File, echo bool) {
	t.Helper()

	termios, err := unix.IoctlGetTermios(int(tty.Fd()), ioctlGetTermios)
	if err != nil {
		t.Fatal(err)
	}

	termios.Lflag &^= unix.ECHO | unix.ICANON
	if echo {
		termios.Lflag |= unix.ECHO
	}

	termios.Cc[unix.VMIN], termios.Cc[unix.VTIME] = 0, 0

	if err := unix.IoctlSetTermios(int(tty.Fd()), ioctlSetTermios, termios); err != nil {
		t.Fatal(err)
	}
}

// readAvailable returns the input that is waiting on tty, without blocking
// for more than a moment.
func readAvailable(t *testing.T, tty *os.File) string {
	t.Helper()

	if err := tty.SetReadDeadline(time.Now().Add(200 * time.Millisecond)); err != nil {
		t.Skipf("no read deadline on the pty: %v", err)
	}

	buf := make([]byte, 256)
	n, _ := tty.Read(buf) // a deadline error means nothing was forwarded

	return string(buf[:n])
}
