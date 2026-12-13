package main

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"time"

	"charm.land/cvt"
	uv "github.com/charmbracelet/ultraviolet"
	"github.com/charmbracelet/x/ansi"
	"github.com/creack/pty"
)

func runCommand(args []string) error {
	fs := flag.NewFlagSet("run", flag.ExitOnError)
	cols := fs.Int("cols", 100, "terminal width in columns")
	rows := fs.Int("rows", 40, "terminal height in rows")
	timeout := fs.Duration("timeout", 2*time.Minute, "kill the program after this long")
	keysFile := fs.String("keys", "", "VHS tape whose key commands are typed into the program")
	out := fs.String("out", "", "file to write the final screen to (default stdout)")
	screenOnly := fs.Bool("screen-only", false, "leave out the lines that scrolled off the screen")
	statusFile := fs.String("status", "", "file to write the program's exit code to")
	paletteName := fs.String("palette", "dark", "palette whose default colors the terminal reports: dark or light")

	if err := fs.Parse(args); err != nil {
		return err
	}

	if fs.NArg() == 0 {
		return errors.New("run: missing command")
	}

	p, err := lookupPalette(*paletteName)
	if err != nil {
		return err
	}

	var keys []keyStep

	if *keysFile != "" {
		if keys, err = parseTape(*keysFile); err != nil {
			return err
		}
	}

	screen, code, err := capture(fs.Args(), p, *cols, *rows, *timeout, keys, *screenOnly)

	// The screen is written even when the program failed: a partial render is
	// what explains the failure.
	if writeErr := writeOutput(*out, screen); writeErr != nil {
		return writeErr
	}

	// A non-zero exit is output like any other, a Fatal log line exits with 1
	// on purpose, so it is reported rather than treated as a failure.
	if *statusFile != "" {
		if writeErr := os.WriteFile(*statusFile, []byte(strconv.Itoa(code)+"\n"), 0o600); writeErr != nil {
			return writeErr
		}
	}

	return err
}

// capture returns the final screen and the program's exit code. The error is
// set only when the program could not start or ran into the timeout.
func capture(argv []string, p *palette, cols, rows int, timeout time.Duration, keys []keyStep, screenOnly bool) (string, int, error) {
	cmd := exec.Command(argv[0], argv[1:]...) //nolint:gosec // running the given command is the point

	ptmx, err := pty.StartWithSize(cmd, &pty.Winsize{Cols: uint16(cols), Rows: uint16(rows)}) //nolint:gosec // sizes are small flag values
	if err != nil {
		return "", -1, fmt.Errorf("start %s: %w", argv[0], err)
	}
	// The program is gone by the time this runs, so a close error has no one
	// left to matter to.
	defer func() { _ = ptmx.Close() }()

	term := cvt.NewEmulator(cols, rows)
	term.SetScrollbackSize(10000)

	// The terminal reports the default colors of the palette it is painted
	// with, so a program that asks for the background (OSC 11) picks the
	// theme it would pick in a real terminal of that palette.
	term.SetDefaultForegroundColor(hexColor(p.foreground))
	term.SetDefaultBackgroundColor(hexColor(p.background))
	term.SetDefaultCursorColor(hexColor(p.cursor))

	// Closing the emulator ends its Read, which ends the reply goroutine below.
	defer func() { _ = term.Close() }()

	var exited atomic.Bool

	// Replies to queries such as a cursor position request go back to the
	// program, which may block until it gets one.
	go forwardReplies(ptmx, term, &exited)

	// typeKeys returns after the last key or at the first failed write.
	go typeKeys(ptmx, keys)

	var (
		mu        sync.Mutex
		lastShown string
	)

	output := make(chan struct{})

	go func() {
		defer close(output)

		buf := make([]byte, 32*1024)

		for {
			n, err := ptmx.Read(buf)
			if n > 0 {
				mu.Lock()
				_, _ = term.Write(buf[:n]) // writes to an open emulator do not fail

				if shown := renderLines(screenLines(term, !screenOnly), nil, 0); shown != "" {
					lastShown = shown
				}
				mu.Unlock()
			}

			// The read ends with EIO once every process holding the terminal
			// has exited, which is the normal end and not an error.
			if err != nil {
				return
			}
		}
	}()

	waited := make(chan error, 1)

	go func() { waited <- cmd.Wait() }()

	var (
		runErr error
		code   int
	)

	select {
	case err := <-waited:
		exited.Store(true)

		var exitErr *exec.ExitError

		switch {
		case errors.As(err, &exitErr):
			code = exitErr.ExitCode()
		case err != nil:
			runErr = fmt.Errorf("%s: %w", argv[0], err)
		}

	case <-time.After(timeout):
		// The process may have exited in the meantime; the wait settles it.
		_ = cmd.Process.Signal(syscall.SIGKILL)

		<-waited //nolint:errcheck // the timeout is the error worth reporting
		exited.Store(true)

		code = -1
		runErr = fmt.Errorf("%s: timed out after %s", argv[0], timeout)
	}

	// A background child can keep the terminal open after the program exits,
	// so the drain gets a deadline of its own.
	select {
	case <-output:
	case <-time.After(2 * time.Second):
	}

	mu.Lock()
	defer mu.Unlock()

	// A program that clears the screen as its last act, like a demo that
	// cycles through pages, leaves nothing to show. The last screen that held
	// something stands in for it.
	return lastShown, code, runErr
}

// forwardReplies writes what the terminal answers to the program's queries
// into the pty, until the terminal is closed.
//
// A program that asks the terminal something reads the answer with the echo
// off and gives up after a timeout, PTerm after 50ms. An answer that comes
// later finds the echo on again, and the pty echoes it into the screenshot as
// text like ^[]11;rgb:...^G. On a loaded machine the helper can take that
// long, so such an answer is dropped instead, and so is one that comes after
// the program exited. The program then falls back to COLORFGBG, which the
// script sets to match the palette. A dropped answer is reported on stderr.
func forwardReplies(ptmx *os.File, term io.Reader, exited *atomic.Bool) {
	buf := make([]byte, 4096)

	for {
		// Read fails once the emulator is closed, which ends the loop.
		n, err := term.Read(buf)
		if n > 0 {
			if exited.Load() || echoes(ptmx) {
				fmt.Fprintf(os.Stderr, "vtcapture: dropped a late terminal reply %q\n", buf[:n])
			} else if _, werr := ptmx.Write(buf[:n]); werr != nil {
				return
			}
		}

		if err != nil {
			return
		}
	}
}

// screenLines returns copies of the scrollback lines, oldest first, followed
// by the lines of the screen.
func screenLines(term *cvt.Emulator, withScrollback bool) []uv.Line {
	var lines []uv.Line

	if sb := term.Scrollback(); sb != nil && withScrollback {
		for _, line := range sb.Lines() {
			lines = append(lines, append(uv.Line(nil), line...))
		}
	}

	for y := range term.Height() {
		line := uv.NewLine(term.Width())

		for x := range term.Width() {
			if c := term.CellAt(x, y); c != nil {
				line[x] = *c
			}
		}

		lines = append(lines, line)
	}

	return lines
}

// renderLines renders lines as styled text, dropping the blank lines after the
// last one that holds something. With a palette, colors are resolved through
// it and every line is padded to width.
func renderLines(lines []uv.Line, p *palette, width int) string {
	lines = trimBlank(lines)

	var b strings.Builder

	for _, line := range lines {
		if p != nil {
			p.resolve(line)
		}

		rendered := strings.TrimRight(line.Render(), " ")
		b.WriteString(rendered)

		if pad := width - ansi.StringWidth(line.String()); p != nil && pad > 0 {
			// Painted output sets every color explicitly, so the padding gets
			// the default foreground too: some renderers skip unstyled spaces.
			b.WriteString(p.fgSequence() + strings.Repeat(" ", pad))
		}

		b.WriteString("\x1b[0m\n")
	}

	return b.String()
}

// trimBlank drops the blank lines after the last one that holds something.
func trimBlank(lines []uv.Line) []uv.Line {
	for len(lines) > 0 && strings.TrimSpace(lines[len(lines)-1].String()) == "" {
		lines = lines[:len(lines)-1]
	}

	return lines
}
