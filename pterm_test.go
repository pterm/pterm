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

// failing is a writer that takes nothing.
type failing struct{ err error }

func (f failing) Write([]byte) (int, error) { return 0, f.err }

// fixedViewer renders as its text, whatever the canvas.
type fixedViewer string

func (f fixedViewer) View(Canvas) string { return string(f) }

func TestPrint(t *testing.T) {
	table := NewTable([][]string{{"a", "1"}, {"bb", "22"}})

	tests := []struct {
		name  string
		print func(out *Output)
		want  string
	}{
		{"Print spaces operands like fmt", func(o *Output) { o.Print("a", 1, 2, "b") }, "a1 2b"},
		{"Println", func(o *Output) { o.Println("a", 1) }, "a 1\n"},
		{"Printf", func(o *Output) { o.Printf("%d of %d\n", 1, 2) }, "1 of 2\n"},
		{"Println renders a Viewer", func(o *Output) { o.Println(table) }, "a     1\nbb   22\n"},
		{"Print renders a Viewer", func(o *Output) { o.Print(fixedViewer("x"), "y") }, "xy"},
		{"Printf renders a Viewer", func(o *Output) { o.Printf("<%v|%s>", fixedViewer("x"), fixedViewer("y")) }, "<x|y>"},
		{"a spinner is no content", func(o *Output) { o.Println(NewSpinner("x")) }, "%!v(pterm.Spinner is not a Viewer)\n"},
		{"a status is no content", func(o *Output) { o.Println(&Success) }, "%!v(pterm.Status is not a Viewer)\n"},
		{"a record prints like fmt", func(o *Output) { o.Println(Pair{Key: "k"}) }, fmt.Sprintln(Pair{Key: "k"})},
		{"an error prints its text", func(o *Output) { o.Println(errors.New("boom")) }, "boom\n"},
		{"nil prints like fmt", func(o *Output) { o.Println(nil) }, "<nil>\n"},
		{"a nil pointer prints like fmt", func(o *Output) { o.Println((*Table)(nil), (*Spinner)(nil)) }, "<nil> <nil>\n"},
		{"a status prints a nil pointer like fmt", func(o *Output) { Info.WithOutput(o).Println((*Box)(nil)) }, "● <nil>\n"},
		{"Write passes bytes on", func(o *Output) { fmt.Fprint(o, "raw\ttext\n") }, "raw\ttext\n"},
		{"styles go where the output has none", func(o *Output) { o.Println("\x1b[1mbold\x1b[0m") }, "bold\n"},
		{"quiet prints nothing", func(o *Output) {
			q := o.WithQuiet(true)
			q.Print("a")
			q.Println(table)
			q.Printf("%d", 1)
			fmt.Fprint(q, "raw")
			Info.WithOutput(q).Println("info")
			Success.WithOutput(q).Println("ok")
			NewStatus(GlyphPending).WithOutput(q).Println("pending")
			NewSpinner("spin").WithOutput(q).Start().Success()
			_, _ = table.WriteTo(q)
		}, ""},
		{"quiet keeps what needs attention", func(o *Output) {
			Warning.WithOutput(o.WithQuiet(true)).Println("careful")
		}, "▲ careful\n"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var buf bytes.Buffer

			tt.print(pinned(&buf))

			if got := buf.String(); got != tt.want {
				t.Errorf("printed %q; want %q", got, tt.want)
			}
		})
	}
}

func TestPackagePrint(t *testing.T) {
	got := captureStdout(t, func() {
		Print("a", 1)
		Println()
		Printf("%s\n", "b")
		Println(NewTable([][]string{{"c"}}))
	})

	if want := "a1\nb\nc\n"; got != want {
		t.Errorf("package Print functions printed %q; want %q", got, want)
	}
}

func TestStreams(t *testing.T) {
	var stdout, stderr bytes.Buffer

	out := pinned(io.Discard).WithStdout(&stdout).WithStderr(&stderr)

	out.Println("normal")
	Info.WithOutput(out).Println("info")
	Success.WithOutput(out).Println("success")
	Debug.WithOutput(out).Println("debug")
	Warning.WithOutput(out).Println("warning")
	Error.WithOutput(out).Println("error")

	if got, want := stdout.String(), "normal\n● info\n✓ success\n○ debug\n"; got != want {
		t.Errorf("stdout got %q; want %q", got, want)
	}

	if got, want := stderr.String(), "▲ warning\n┃ ✗ Error\n┃ error\n"; got != want {
		t.Errorf("stderr got %q; want %q", got, want)
	}

	// New sends both streams to its writer, and a nil writer drops them.
	var both bytes.Buffer

	Warning.WithOutput(pinned(&both)).Println("w")

	if got, want := both.String(), "▲ w\n"; got != want {
		t.Errorf("New(w): a warning arrived as %q; want %q", got, want)
	}

	silent := New(nil).WithStderr(nil)
	silent.Println("dropped")
	Warning.WithOutput(silent).Println("dropped")

	if err := silent.Err(); err != nil {
		t.Errorf("Err() of an output without writers = %v; want nil", err)
	}
}

func TestLiveOnStderr(t *testing.T) {
	var stdout, stderr bytes.Buffer

	out := pinned(io.Discard).WithStdout(&stdout).WithStderr(&stderr).WithLiveOnStderr(true)

	NewSpinner("Syncing").WithOutput(out).Start().Success()

	if stdout.Len() != 0 {
		t.Errorf("stdout got %q; want nothing of a live printer", stdout.String())
	}

	if got, want := stderr.String(), "○ Syncing\n✓ Syncing\n"; got != want {
		t.Errorf("stderr got %q; want %q", got, want)
	}

	// Whether the output is interactive is asked of the stream that live
	// printers draw on.
	if out.WithMode(ModeAuto).Interactive() {
		t.Errorf("Interactive() with live printers on a buffer = true; want false")
	}
}

func TestErr(t *testing.T) {
	first, second := errors.New("first"), errors.New("second")

	out := pinned(failing{first})
	if err := out.Err(); err != nil {
		t.Fatalf("Err() before a write = %v; want nil", err)
	}

	out.Println("a")

	derived := out.WithStderr(failing{second}).WithWidth(20)
	Warning.WithOutput(derived).Println("b")

	if n, err := derived.Write([]byte("c")); !errors.Is(err, first) {
		t.Errorf("Write on a failing writer = %d, %v; want the error of the writer", n, err)
	}

	if _, err := NewTable([][]string{{"x"}}).WriteTo(out); !errors.Is(err, first) {
		t.Errorf("WriteTo(output on a failing writer) error = %v; want the error of the writer", err)
	}

	if err := derived.Err(); !errors.Is(err, first) {
		t.Errorf("Err() of a derived output = %v; want the first error, %v", err, first)
	}
}

func TestDefault(t *testing.T) {
	old := Default()

	t.Cleanup(func() { SetDefault(old) })

	var buf bytes.Buffer

	out := pinned(&buf)
	SetDefault(out)

	if Default() != out {
		t.Errorf("Default() after SetDefault(out) is another output")
	}

	// Printers pick the default output when they print.
	Println("text")
	Info.Println("status")
	NewTable([][]string{{"cell"}}).Render()

	var nilOutput *Output

	nilOutput.Println("nil is the default output")
	Success.WithOutput(nil).Println("as an argument too")

	want := "text\n● status\ncell\nnil is the default output\n✓ as an argument too\n"
	if got := buf.String(); got != want {
		t.Errorf("the default output got %q; want %q", got, want)
	}

	SetDefault(nil)

	if set, sh := Default().state(); sh != &builtin || set.hasStdout {
		t.Errorf("Default() after SetDefault(nil) is not the built-in output")
	}
}

// Options return a new output and leave the receiver alone.
func TestOptionsDoNotModify(t *testing.T) {
	var buf bytes.Buffer

	base := pinned(&buf)
	_ = base.WithWidth(10).WithQuiet(true).WithDebug(false).WithGlyphs(GlyphsASCII()).
		WithColorLevel(color.LevelTrueColor).WithEastAsianWidth(true).WithKeyMap(KeyMap{}).
		WithStdin(strings.NewReader("")).WithHeight(5).WithExit(func(int) {}).WithSignalReraise(false)

	if base.Width() != 80 || base.ColorLevel() != color.LevelNone || base.Canvas().Glyph(GlyphSuccess) != "✓" {
		t.Errorf("deriving an output changed the output it came from")
	}

	Debug.WithOutput(base).Println("still on")

	if got, want := buf.String(), "○ still on\n"; got != want {
		t.Errorf("the base output printed %q; want %q", got, want)
	}
}

func TestEastAsianWidth(t *testing.T) {
	out := pinned(io.Discard)

	if got := out.Canvas().Cells("─"); got != 1 {
		t.Errorf("Cells(%q) = %d; want 1", "─", got)
	}

	if got := out.WithEastAsianWidth(true).Canvas().Cells("─"); got != 2 {
		t.Errorf("Cells(%q) with East Asian width = %d; want 2", "─", got)
	}
}

func TestFatalExits(t *testing.T) {
	var (
		buf   bytes.Buffer
		codes []int
	)

	out := pinned(&buf).WithExit(func(code int) { codes = append(codes, code) })

	Fatal.WithOutput(out).Println("no database configured")

	if got, want := buf.String(), "┃ ✗ Fatal\n┃ no database configured\n"; got != want {
		t.Errorf("Fatal printed %q; want %q", got, want)
	}

	if len(codes) != 1 || codes[0] != 1 {
		t.Errorf("Fatal called exit with %v; want one call with 1", codes)
	}

	// Formatting does not exit, and a quiet output still does.
	_ = Fatal.WithOutput(out).Sprint("x")
	_ = Fatal.WithOutput(out).Sprintf("%d", 1)
	Fatal.WithOutput(out.WithQuiet(true)).Print("again")

	if len(codes) != 2 {
		t.Errorf("exit calls after Sprint, Sprintf and a quiet Print = %d; want 2", len(codes))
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

func TestEnumStrings(t *testing.T) {
	tests := []struct {
		got  fmt.Stringer
		want string
	}{
		{ModeAuto, "auto"}, {ModeInteractive, "interactive"}, {ModeStatic, "static"}, {Mode(42), "Mode(42)"},
		{SpaceIndent, "indent"}, {SpaceColumnGap, "column_gap"}, {SpacePadding, "padding"}, {Space(0), "Space(0)"},
		{GlyphSuccess, "success"}, {GlyphSwatch, "swatch"}, {Glyph(0), "Glyph(0)"}, {Glyph(99), "Glyph(99)"},
		{ShrinkNever, "never"}, {ShrinkEnd, "end"}, {ShrinkStart, "start"}, {Shrink(7), "Shrink(7)"},
		{ToneDefault, "default"}, {ToneAccent, "accent"}, {ToneBadgeText, "badge_text"},
		{FixedTone(color.Hex(0x7C5CFF)), "#7c5cff"}, {FixedTone(color.None), "default"},
	}

	for _, tt := range tests {
		if got := tt.got.String(); got != tt.want {
			t.Errorf("%T.String() = %q; want %q", tt.got, got, tt.want)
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

// Caller text styles nothing after it: every line of it closes the styles
// and the hyperlink it leaves open.
func TestCleanClosesStyles(t *testing.T) {
	lk := pinned(io.Discard).WithColorLevel(color.LevelTrueColor).Canvas().lk()

	tests := []struct{ in, want string }{
		{"hint\x1b[1m", "hint\x1b[1m\x1b[0m"},
		{"\x1b[4ma\nb", "\x1b[4ma\x1b[0m\n\x1b[4mb\x1b[0m"},
		{"\x1b]8;;http://example.com\x1b\\docs", "\x1b]8;;http://example.com\x1b\\docs\x1b]8;;\x1b\\"},
		{"\x1b[31mred\x1b[0m", "\x1b[31mred\x1b[0m"},
	}

	for _, tt := range tests {
		if got := lk.clean(tt.in); got != tt.want {
			t.Errorf("clean(%q) = %q; want %q", tt.in, got, tt.want)
		}
	}

	if got, want := lk.cleanLine("a\x1b[1m\nb"), "a\x1b[1m b\x1b[0m"; got != want {
		t.Errorf("cleanLine(%q) = %q; want %q", "a\x1b[1m\nb", got, want)
	}
}
