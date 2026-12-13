package pterm

import (
	"bytes"
	"io"
	"os"
	"testing"

	"atomicgo.dev/color"
	"github.com/pterm/pterm/internal/vttest"
)

func TestMain(m *testing.M) {
	// Tests and godoc examples that print on the default output get the
	// same output on every machine: nothing is detected, and what goes to
	// stderr lands in the captured stdout of an example.
	SetDefault(Default().
		WithColorLevel(color.LevelNone).
		WithTheme(ThemeDark()).
		WithGlyphs(GlyphsUnicode()).
		WithEnvLook(false).
		WithMode(ModeStatic).
		WithWidth(80).
		WithStderr(currentStdout{}))

	os.Exit(vttest.VerifyNoLeaks(m))
}

// currentStdout writes to what os.Stdout is at the time of the write, which
// is the pipe of a godoc example while one runs.
type currentStdout struct{}

func (currentStdout) Write(p []byte) (int, error) { return os.Stdout.Write(p) }

// levels maps the color level of a snapshot variant to that of the color
// module.
var levels = map[int]color.Level{
	vttest.NoColor:   color.LevelNone,
	vttest.Colors16:  color.Level16,
	vttest.Colors256: color.Level256,
	vttest.TrueColor: color.LevelTrueColor,
}

// variantOutput returns a static output on w that is pinned to the snapshot
// variant v.
func variantOutput(w io.Writer, v vttest.Variant) *Output {
	theme, glyphs := ThemeDark(), GlyphsUnicode()
	if v.Light {
		theme = ThemeLight()
	}

	if v.ASCII {
		glyphs = GlyphsASCII()
	}

	return New(w).
		WithColorLevel(levels[v.Colors]).
		WithTheme(theme).
		WithGlyphs(glyphs).
		WithEnvLook(false).
		WithMode(ModeStatic).
		WithDebug(true).
		WithWidth(v.Width)
}

// snapshot runs show on an output of every variant of the standard matrix
// and compares what arrived with the golden files of the case name. It is
// the snapshot test of a printer: show calls the printer the way a program
// does.
func snapshot(t *testing.T, name string, show func(out *Output)) {
	t.Helper()

	vttest.Matrix(t, name, func(_ *testing.T, v vttest.Variant) string {
		var buf bytes.Buffer

		show(variantOutput(&buf, v))

		return buf.String()
	})
}

// snapshotView is [snapshot] for a [Viewer].
func snapshotView(t *testing.T, name string, v Viewer) {
	t.Helper()

	snapshot(t, name, func(out *Output) { out.Println(v) })
}

// pinned returns a static output on w without colors, 80 columns wide.
func pinned(w io.Writer) *Output {
	return variantOutput(w, vttest.Variant{Width: 80})
}

// captureStdout returns what f writes to os.Stdout.
func captureStdout(t *testing.T, f func()) string {
	t.Helper()

	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}

	old := os.Stdout
	os.Stdout = w

	f()

	os.Stdout = old

	if err = w.Close(); err != nil {
		t.Fatal(err)
	}

	out, err := io.ReadAll(r)
	if err != nil {
		t.Fatal(err)
	}

	return string(out)
}
