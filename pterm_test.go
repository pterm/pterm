package pterm

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"strings"
	"testing"

	"atomicgo.dev/color"
	"github.com/pterm/pterm/internal/vttest"
)

func TestEastAsianWidth(t *testing.T) {
	out := pinned(io.Discard)

	if got := out.Canvas().Cells("─"); got != 1 {
		t.Errorf("Cells(%q) = %d; want 1", "─", got)
	}

	if got := out.WithEastAsianWidth(true).Canvas().Cells("─"); got != 2 {
		t.Errorf("Cells(%q) with East Asian width = %d; want 2", "─", got)
	}
}

func TestCanvas(t *testing.T) {
	c := pinned(io.Discard).WithColorLevel(color.LevelTrueColor).Canvas()

	if c.Width() != 80 || c.WithWidth(-1).Width() != 0 || c.WithWidth(12).Width() != 12 {
		t.Errorf("Canvas widths = %d, %d, %d; want 80, 0, 12", c.Width(), c.WithWidth(-1).Width(), c.WithWidth(12).Width())
	}

	if c.Level() != 1 || c.WithLevel(3).Level() != 3 || c.WithLevel(-2).Level() != 1 {
		t.Errorf("Canvas levels = %d, %d, %d; want 1, 3, 1", c.Level(), c.WithLevel(3).Level(), c.WithLevel(-2).Level())
	}

	tests := []struct {
		s       string
		columns int
		want    string
	}{
		{"fits", 10, "fits"},
		{"no limit", 0, "no limit"},
		{"a long title", 7, "a long…"},
		{"one\ntwo lines", 5, "one\ntwo …"},
		{"日本語のサービス", 5, "日本…"},
	}

	for _, tt := range tests {
		if got := c.Truncate(tt.s, tt.columns); got != tt.want {
			t.Errorf("Truncate(%q, %d) = %q; want %q", tt.s, tt.columns, got, tt.want)
		}
	}

	if got := c.Truncate(c.Sprint(ToneAccent, "styled text"), 7); c.Cells(got) != 7 || !strings.Contains(got, "\x1b[38;2;35;206;197m") {
		t.Errorf("Truncate of styled text = %q; want 7 cells that keep the color", got)
	}

	if got := c.Cells("a\x1b[1m日本\x1b[0m"); got != 5 {
		t.Errorf("Cells of styled wide text = %d; want 5", got)
	}

	for s, want := range map[Space]int{SpaceIndent: 2, SpaceColumnGap: 3, SpaceBlockGap: 4, SpacePadding: 1, Space(0): 0, Space(9): 0} {
		if got := c.Space(s); got != want {
			t.Errorf("Space(%v) = %d; want %d", s, got, want)
		}
	}
}

// The physical size of a writer that is no file comes from its Size method.
func TestSizedWriter(t *testing.T) {
	vt := vttest.NewTerminal(t, 33, 7)

	if cols, rows := physical(vt); cols != 33 || rows != 7 {
		t.Errorf("physical(virtual terminal) = %d, %d; want 33, 7", cols, rows)
	}

	if cols, rows := physical(&bytes.Buffer{}); cols != 0 || rows != 0 {
		t.Errorf("physical(buffer) = %d, %d; want 0, 0", cols, rows)
	}
}

// An output without an input has nobody to answer, and reading from it ends
// at once.
func TestNoInput(t *testing.T) {
	set, _ := pinned(io.Discard).WithStdin(nil).state()

	if n, err := set.reader().Read(make([]byte, 1)); n != 0 || !errors.Is(err, io.EOF) {
		t.Errorf("Read from the input of WithStdin(nil) = %d, %v; want 0, io.EOF", n, err)
	}

	in := strings.NewReader("x")
	if set, _ := pinned(io.Discard).WithStdin(in).state(); set.reader() != in {
		t.Errorf("the input of WithStdin(r) is not r")
	}
}

// The marker for the lines of a region that the terminal has no rows for.
func TestMoreMarker(t *testing.T) {
	target := pinned(io.Discard).target(streamOut)
	cfg := target.config(io.Discard, strings.NewReader(""), func(string) (string, bool) { return "", false })

	if got, want := cfg.More(4), "… 4 more"; got != want {
		t.Errorf("More(4) = %q; want %q", got, want)
	}

	if cfg.WatchSize != nil {
		t.Errorf("a writer that is no terminal has a size watcher")
	}

	if got := cfg.Wrap("one two", 3); got != "one\ntwo" {
		t.Errorf("Wrap seam = %q; want %q", got, "one\ntwo")
	}
}

func TestErrorWithHint(t *testing.T) {
	if err := ErrorWithHint(nil, "hint"); err != nil {
		t.Errorf("ErrorWithHint(nil, hint) = %v; want nil", err)
	}

	base := errors.New("base")
	err := ErrorWithHint(base, "do this")

	if err.Error() != "base" || !errors.Is(err, base) {
		t.Errorf("ErrorWithHint(base) = %q, wraps base: %t; want the text of base and a chain to it", err, errors.Is(err, base))
	}

	if got := hintOf(fmt.Errorf("outer: %w", ErrorWithHint(ErrorWithHint(base, "inner"), "outer"))); got != "outer" {
		t.Errorf("hintOf = %q; want the outermost hint", got)
	}

	if got := hintOf(base); got != "" {
		t.Errorf("hintOf(error without a hint) = %q; want nothing", got)
	}
}
