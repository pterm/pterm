package main

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/exec"
	"regexp"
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
	redrawsFile := fs.String("redraws", "", "file to write whether the program redrew its output, as live printers do: true or false")
	framesFile := fs.String("frames", "", "file to write every screen the program showed to, with its time, as JSON")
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

	got, err := capture(fs.Args(), p, captureOptions{
		cols: *cols, rows: *rows, timeout: *timeout, keys: keys, screenOnly: *screenOnly, record: *framesFile != "",
	})

	// The screen is written even when the program failed: a partial render is
	// what explains the failure.
	if writeErr := writeOutput(*out, got.screen); writeErr != nil {
		return writeErr
	}

	// A non-zero exit is output like any other, a Fatal log line exits with 1
	// on purpose, so it is reported rather than treated as a failure.
	if *statusFile != "" {
		if writeErr := os.WriteFile(*statusFile, []byte(strconv.Itoa(got.code)+"\n"), 0o600); writeErr != nil {
			return writeErr
		}
	}

	if *redrawsFile != "" {
		if writeErr := os.WriteFile(*redrawsFile, []byte(strconv.FormatBool(got.redrew)+"\n"), 0o600); writeErr != nil {
			return writeErr
		}
	}

	if *framesFile != "" {
		if writeErr := writeOutput(*framesFile, got.frames); writeErr != nil {
			return writeErr
		}
	}

	return err
}

type captureOptions struct {
	cols, rows int
	timeout    time.Duration
	keys       []keyStep
	screenOnly bool // leave out the lines that scrolled off the screen
	record     bool // keep every screen, not only the last
}

type captured struct {
	screen string // the final screen
	code   int    // the exit code of the program
	redrew bool   // the program redrew its output, as a live printer does
	frames string // the screencast as JSON, empty without captureOptions.record
}

// capture runs a program in a terminal and returns what it showed. The error
// is set only when the program could not start or ran into the timeout.
func capture(argv []string, p *palette, o captureOptions) (captured, error) {
	cmd := exec.Command(argv[0], argv[1:]...) //nolint:gosec // running the given command is the point

	ptmx, err := pty.StartWithSize(cmd, &pty.Winsize{Cols: uint16(o.cols), Rows: uint16(o.rows)}) //nolint:gosec // sizes are small flag values
	if err != nil {
		return captured{code: -1}, fmt.Errorf("start %s: %w", argv[0], err)
	}
	// The program is gone by the time this runs, so a close error has no one
	// left to matter to.
	defer func() { _ = ptmx.Close() }()

	term := cvt.NewEmulator(o.cols, o.rows)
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
	go typeKeys(ptmx, o.keys)

	var (
		mu        sync.Mutex
		lastShown string
		seen      redraws
		rec       *recorder
	)

	if o.record {
		rec = newRecorder(term, &mu)
	}

	output := make(chan struct{})

	go func() {
		defer close(output)

		buf := make([]byte, 32*1024)

		for {
			n, err := ptmx.Read(buf)
			if n > 0 {
				seen.scan(buf[:n])

				mu.Lock()
				_, _ = term.Write(buf[:n]) // writes to an open emulator do not fail

				rec.wrote()

				// Only the main screen counts: what a program draws on the
				// alternate screen is gone once it switches back.
				if !term.IsAltScreen() {
					if shown := renderLines(screenLines(term, !o.screenOnly), nil, 0); shown != "" {
						lastShown = shown
					}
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
		got    captured
	)

	select {
	case err := <-waited:
		exited.Store(true)

		var exitErr *exec.ExitError

		switch {
		case errors.As(err, &exitErr):
			got.code = exitErr.ExitCode()
		case err != nil:
			runErr = fmt.Errorf("%s: %w", argv[0], err)
		}

	case <-time.After(o.timeout):
		// The process may have exited in the meantime; the wait settles it.
		_ = cmd.Process.Signal(syscall.SIGKILL)

		<-waited //nolint:errcheck // the timeout is the error worth reporting
		exited.Store(true)

		got.code = -1
		runErr = fmt.Errorf("%s: timed out after %s", argv[0], o.timeout)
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
	// cycles through pages, leaves nothing to show. The last main screen that
	// held something stands in for it. A program that drew only on the
	// alternate screen leaves an empty terminal, and that is what is shown.
	got.screen, got.redrew = lastShown, seen.seen

	if rec != nil {
		if got.frames, err = rec.encode(); err != nil {
			return got, err
		}
	}

	return got, runErr
}

// redrawSeq matches the sequences that rewrite output already on the screen,
// as the screen package does for a live region: a move to a line above (CUU,
// CSI n A, or CPL, CSI n F), or a carriage return that erases the line it
// returns to (CSI J or CSI K right after it). Output that only appends has
// neither: the pty turns each of its newlines into CR LF.
var redrawSeq = regexp.MustCompile(`\x1b\[[0-9]*[AF]|\r\x1b\[[0-2]?[JK]`)

// redraws watches program output for a redraw. A sequence can be split
// between two reads, so the end of the last read is kept.
type redraws struct {
	tail []byte
	seen bool
}

func (m *redraws) scan(chunk []byte) {
	if m.seen {
		return
	}

	data := append(append([]byte(nil), m.tail...), chunk...)
	m.seen = redrawSeq.Match(data)
	m.tail = data[max(len(data)-8, 0):]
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
