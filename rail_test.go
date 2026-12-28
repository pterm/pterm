package pterm

import (
	"bufio"
	"context"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"testing"
	"time"

	"github.com/pterm/pterm/internal/term"
)

// sameDestChild makes the test binary report whether its standard output
// and standard error are one destination, for TestSameDestStdio. It is a
// flag and not a variable of the environment, which TestMain clears.
var sameDestChild = flag.Bool("pterm.same-dest-child", false, "report whether stdout and stderr are one destination")

func TestSameDest(t *testing.T) {
	dir, err := os.OpenRoot(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}

	defer dir.Close()

	// The files are only written to, so closing them fails with nothing
	// that the test needs to know.
	open := func(name string, flag int) *os.File {
		f, openErr := dir.OpenFile(name, flag, 0o600)
		if openErr != nil {
			t.Fatal(openErr)
		}

		t.Cleanup(func() { _ = f.Close() })

		return f
	}

	pipe := func() (r, w *os.File) {
		r, w, pipeErr := os.Pipe()
		if pipeErr != nil {
			t.Fatal(pipeErr)
		}

		t.Cleanup(func() {
			_ = r.Close()
			_ = w.Close()
		})

		return r, w
	}

	log := open("log", os.O_CREATE|os.O_WRONLY)
	logAgain := open("log", os.O_WRONLY)
	other := open("other", os.O_CREATE|os.O_WRONLY)

	_, onePipe := pipe()
	_, otherPipe := pipe()

	null, err := os.OpenFile(os.DevNull, os.O_WRONLY, 0)
	if err != nil {
		t.Fatal(err)
	}

	defer null.Close()

	nullAgain, err := os.OpenFile(os.DevNull, os.O_WRONLY, 0)
	if err != nil {
		t.Fatal(err)
	}

	defer nullAgain.Close()

	tests := []struct {
		name string
		a, b *os.File
		want bool
	}{
		{"one handle of a file", log, log, true},
		{"two handles of a file", log, logAgain, true},
		{"two files", log, other, false},
		{"one pipe", onePipe, onePipe, true},
		{"two pipes", onePipe, otherPipe, false},
		{"a file and a pipe", log, onePipe, false},
		{"two handles of the null device", null, nullAgain, false},
		{"the null device and a pipe", null, onePipe, false},
	}

	for _, tt := range tests {
		if got := sameDest(tt.a, tt.b); got != tt.want {
			t.Errorf("sameDest of %s = %t; want %t", tt.name, got, tt.want)
		}
	}
}

// TestSameDestStdio runs the test binary with its standard output and
// standard error on two pipes, on one pipe and in one file, as a program
// runs in CI and with 2>&1, and asks it whether they are one destination.
// It runs on every system, which is how Windows and macOS are covered.
func TestSameDestStdio(t *testing.T) {
	if *sameDestChild {
		fmt.Fprintln(os.Stdout, sameDest(os.Stdout, os.Stderr))
		os.Exit(0)
	}

	if term.IsTerminal(os.Stdout) && term.IsTerminal(os.Stderr) {
		// Run by hand in a terminal or a console, the binary checks that
		// too.
		if !sameDest(os.Stdout, os.Stderr) {
			t.Error("sameDest of stdout and stderr on one terminal = false; want true")
		}
	}

	dir := t.TempDir()

	tests := []struct {
		name  string
		setup func(cmd *exec.Cmd) (read func() string)
		want  string
	}{
		{"two pipes", func(cmd *exec.Cmd) func() string {
			var out, errOut strings.Builder

			cmd.Stdout, cmd.Stderr = &out, &errOut

			return out.String
		}, "false"},
		{"one pipe", func(cmd *exec.Cmd) func() string {
			var out strings.Builder

			cmd.Stdout, cmd.Stderr = &out, &out

			return out.String
		}, "true"},
		{"one file", func(cmd *exec.Cmd) func() string {
			root, err := os.OpenRoot(dir)
			if err != nil {
				t.Fatal(err)
			}

			t.Cleanup(func() { _ = root.Close() })

			f, err := root.Create("log")
			if err != nil {
				t.Fatal(err)
			}

			// Read closes the file first; a second close fails harmlessly.
			t.Cleanup(func() { _ = f.Close() })

			cmd.Stdout, cmd.Stderr = f, f

			return func() string {
				_ = f.Close()

				data, err := root.ReadFile("log")
				if err != nil {
					t.Fatal(err)
				}

				return string(data)
			}
		}, "true"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
			defer cancel()

			// Windows runs no program that a relative name finds.
			self, err := os.Executable()
			if err != nil {
				t.Fatal(err)
			}

			cmd := exec.CommandContext(ctx, self, "-test.run=^TestSameDestStdio$", "-pterm.same-dest-child") //nolint:gosec // the test binary runs itself

			read := tt.setup(cmd)

			if err = cmd.Run(); err != nil {
				t.Fatalf("child: %v", err)
			}

			got, _, _ := bufio.NewReader(strings.NewReader(read())).ReadLine()
			if string(got) != tt.want {
				t.Errorf("sameDest of stdout and stderr on %s = %s; want %s", tt.name, got, tt.want)
			}
		})
	}
}
