//go:build unix

package term

import (
	"bufio"
	"bytes"
	"os"
	"testing"

	"golang.org/x/sys/unix"
	xterm "golang.org/x/term"
)

// attrs returns the terminal attributes of the pty slave.
func attrs(t *testing.T, slave *os.File) unix.Termios {
	t.Helper()

	got, err := unix.IoctlGetTermios(fdInt(slave.Fd()), ioctlGetTermios)
	if err != nil {
		t.Fatalf("reading the terminal attributes: %v", err)
	}

	return *got
}

// typed sends keys to the pty as if a user typed them, lets the program
// read the line, and returns what the terminal showed for it: the echo, if
// there is one, followed by the mark that the program prints afterwards.
func typed(t *testing.T, master, slave *os.File, keys string) string {
	t.Helper()

	if _, err := master.WriteString(keys); err != nil {
		t.Fatal(err)
	}

	line, err := bufio.NewReader(slave).ReadString('\n')
	if err != nil || line != keys {
		t.Fatalf("line read from the terminal = %q, %v; want %q", line, err, keys)
	}

	if _, err = slave.WriteString("#"); err != nil {
		t.Fatal(err)
	}

	var shown []byte

	buf := make([]byte, 64)

	for !bytes.HasSuffix(shown, []byte("#")) {
		n, err := master.Read(buf)
		if err != nil {
			t.Fatal(err)
		}

		shown = append(shown, buf[:n]...)
	}

	return string(shown)
}

func TestDisableEcho(t *testing.T) {
	master, slave := newPTY(t, 80, 24)

	before := attrs(t, slave)
	if before.Lflag&unix.ECHO == 0 {
		t.Fatal("a new pty does not echo; the test needs one that does")
	}

	if got, want := typed(t, master, slave, "hello\n"), "hello\r\n#"; got != want {
		t.Fatalf("terminal with echo showed %q for a typed line; want %q", got, want)
	}

	restore := DisableEcho(slave)

	during := attrs(t, slave)
	if during.Lflag&unix.ECHO != 0 {
		t.Error("echo is on after DisableEcho; want off")
	}

	// Nothing but the echo changes: the terminal still edits lines, still
	// turns Ctrl+C into a signal and still processes the output.
	want := before
	want.Lflag &^= unix.ECHO

	if during != want {
		t.Errorf("attributes after DisableEcho = %+v; want %+v", during, want)
	}

	if during.Lflag&unix.ICANON == 0 || during.Lflag&unix.ISIG == 0 || during.Oflag&unix.OPOST == 0 {
		t.Errorf("flags after DisableEcho: ICANON %v, ISIG %v, OPOST %v; want all set",
			during.Lflag&unix.ICANON != 0, during.Lflag&unix.ISIG != 0, during.Oflag&unix.OPOST != 0)
	}

	if got, want := typed(t, master, slave, "secret\n"), "#"; got != want {
		t.Errorf("terminal without echo showed %q for a typed line; want %q", got, want)
	}

	restore()

	if got := attrs(t, slave); got != before {
		t.Errorf("attributes after restore = %+v; want %+v", got, before)
	}

	if got, want := typed(t, master, slave, "again\n"), "again\r\n#"; got != want {
		t.Errorf("terminal showed %q for a typed line after restore; want %q", got, want)
	}

	// A second call of restore must not undo what somebody else did since.
	other := DisableEcho(slave)

	restore()

	if got := attrs(t, slave); got.Lflag&unix.ECHO != 0 {
		t.Error("the restore of an earlier call turned the echo on under a later call")
	}

	other()
	other()

	if got := attrs(t, slave); got != before {
		t.Errorf("attributes after the restore of the later call = %+v; want %+v", got, before)
	}
}

// Two users of one input, such as two outputs with live regions, keep the
// echo off until both are done.
func TestDisableEchoTwice(t *testing.T) {
	_, slave := newPTY(t, 80, 24)

	before := attrs(t, slave)

	first := DisableEcho(slave)
	second := DisableEcho(slave)

	first()

	if got := attrs(t, slave); got.Lflag&unix.ECHO != 0 {
		t.Error("echo is on while the second caller still wants it off")
	}

	second()

	if got := attrs(t, slave); got != before {
		t.Errorf("attributes after both restored = %+v; want %+v", got, before)
	}
}

// A key reader that holds the terminal in raw mode has the echo off
// already. DisableEcho then leaves the terminal alone, also when it restores.
func TestDisableEchoInRawMode(t *testing.T) {
	_, slave := newPTY(t, 80, 24)

	cooked := attrs(t, slave)

	state, err := xterm.MakeRaw(fdInt(slave.Fd()))
	if err != nil {
		t.Fatal(err)
	}

	raw := attrs(t, slave)

	restore := DisableEcho(slave)

	if got := attrs(t, slave); got != raw {
		t.Errorf("attributes after DisableEcho in raw mode = %+v; want them unchanged", got)
	}

	restore()

	if got := attrs(t, slave); got != raw {
		t.Errorf("attributes after restore in raw mode = %+v; want them unchanged", got)
	}

	if err = xterm.Restore(fdInt(slave.Fd()), state); err != nil {
		t.Fatal(err)
	}

	if got := attrs(t, slave); got != cooked {
		t.Errorf("attributes after the key reader left raw mode = %+v; want %+v", got, cooked)
	}
}

// A key reader that enters and leaves raw mode while the echo is off gets
// the terminal back without echo, and the restore then turns it on.
func TestDisableEchoAroundRawMode(t *testing.T) {
	_, slave := newPTY(t, 80, 24)

	cooked := attrs(t, slave)

	restore := DisableEcho(slave)

	state, err := xterm.MakeRaw(fdInt(slave.Fd()))
	if err != nil {
		t.Fatal(err)
	}

	if err = xterm.Restore(fdInt(slave.Fd()), state); err != nil {
		t.Fatal(err)
	}

	restore()

	if got := attrs(t, slave); got != cooked {
		t.Errorf("attributes after raw mode inside DisableEcho = %+v; want %+v", got, cooked)
	}
}
