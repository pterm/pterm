package pterm

import (
	"fmt"
	"io"
	"math"
	"testing"

	"atomicgo.dev/color"
)

func TestColumnsSnapshots(t *testing.T) {
	snapshotView(t, "before-after", NewColumns(
		NewBox("replicas: 2\nimage: api:1.4").WithTitle("Before").WithExpand(true),
		NewBox("replicas: 3\nimage: api:1.5\nstrategy: rolling").WithTitle("After").WithExpand(true),
	).WithEqualWidth(true))

	snapshot(t, "mixed", func(out *Output) {
		c := out.Canvas()

		out.Println(NewColumns(
			NewStack(
				Success.WithOutput(out).Sprint("api"),
				Success.WithOutput(out).Sprint("worker"),
				Warning.WithOutput(out).Sprint("scheduler"),
			),
			NewTable([][]string{
				{"Name", "Replicas"},
				{"api", "5"},
				{"worker", "3"},
				{"scheduler", "1"},
			}).WithHeader(true),
			c.Sprint(ToneFaint, "Rollouts stop at the first failed health check, so a broken image never reaches every replica."),
		))
	})
}

func TestColumnsLayout(t *testing.T) {
	tests := []struct {
		name    string
		columns Columns
		width   int
		want    string
	}{
		{"no cells", NewColumns(), 80, ""},
		{"one cell", NewColumns("a\nb"), 80, "a\nb"},
		{"cells side by side, four columns apart", NewColumns("a", "b", "c"), 80, "a    b    c"},
		{"ragged lines and heights line up", NewColumns("one\ntwo\nthree", "x", "y\nz").WithGap(2), 80, "one    x  y\ntwo       z\nthree"},
		{"a gap", NewColumns("a", "b").WithGap(1), 80, "a b"},
		{"a negative gap is none", NewColumns("a", "b").WithGap(-2), 80, "ab"},
		{"a fixed width pads the cell", NewColumns("a", "b").WithWidths(3), 80, "a      b"},
		{"a fixed width of 0 is the content", NewColumns("a", "b", "c").WithWidths(0, 3), 80, "a    b      c"},
		{"a negative fixed width is the content", NewColumns("a", "b").WithWidths(-3), 80, "a    b"},
		{"a fixed width wraps its cell", NewColumns("one two", "x").WithWidths(4).WithGap(1), 80, "one  x\ntwo"},
		{"equal widths", NewColumns("a", "bbbb", "cc").WithEqualWidth(true).WithGap(1), 14, "a    bbbb cc"},
		{"fixed widths win over equal widths", NewColumns("a", "b", "c").WithEqualWidth(true).WithWidths(2).WithGap(1), 12, "a  b    c"},
		{"equal widths on an unknown width are the widest", NewColumns("a", "bbbb", "cc").WithEqualWidth(true).WithGap(1), 0, "a    bbbb cc"},
		{"a fixed width on an unknown width", NewColumns("a", "bbbb").WithWidths(3), 0, "a      bbbb"},
		{"an unknown width fits nothing", NewColumns("one two three", "four five six").WithGap(1), 0, "one two three four five six"},
		{
			"the widest cell gives way first", NewColumns("aaaa", "bbbbbbbbbbbbbbbbbbbb").WithGap(1), 18,
			"aaaa bbbbbbbbbbbbb\n     bbbbbbb",
		},
		{
			"wide cells share the width", NewColumns("aaaaaaaaaaaaaaaaaaaa", "bbbbbbbbbbbbbbbbbbbbbbbb"), 30,
			"aaaaaaaaaaaaa    bbbbbbbbbbbbb\naaaaaaa          bbbbbbbbbbb",
		},
		{"cells that would get too narrow stack", NewColumns("aaaaaaaaaaaaaaa", "bbbbbbbbbbbbbbb"), 20, "aaaaaaaaaaaaaaa\n\nbbbbbbbbbbbbbbb"},
		{"fixed widths that do not fit stack", NewColumns("a", "bbbb").WithWidths(30), 20, "a\n\nbbbb"},
		{"equal widths that would get too narrow stack", NewColumns("aaaaaaaa", "b").WithEqualWidth(true), 10, "aaaaaaaa\n\nb"},
		{"gaps wider than the width stack", NewColumns("a", "b", "c").WithGap(9), 10, "a\n\nb\n\nc"},
		{"stacked cells wrap to the whole width", NewColumns("one two three", "x").WithWidths(20), 9, "one two\nthree\n\nx"},
		{"an own width holds where the canvas has none", NewColumns("aaaaaaaaaaaaaaa", "bbbbbbbbbbbbbbb").WithWidth(20), 0, "aaaaaaaaaaaaaaa\n\nbbbbbbbbbbbbbbb"},
		{"an own width never passes the canvas", NewColumns("aaaaaaaaaaaaaaa", "bbbbbbbbbbbbbbb").WithWidth(80), 20, "aaaaaaaaaaaaaaa\n\nbbbbbbbbbbbbbbb"},
		{"wide characters", NewColumns("日本\n語", "x").WithGap(1), 80, "日本 x\n語"},
		{
			"a centered stack is as wide as its content", NewColumns(NewStack("abcde", "a").WithAlign(AlignCenter), "x").WithGap(1), 40,
			"abcde x\n  a",
		},
		{"a cell that is no content says so", NewColumns(NewSpinner("x"), "b"), 80, "%!v(pterm.Spinner is not a Viewer)    b"},
		{
			"a box gives way next to a table", NewColumns(NewTable([][]string{{"alpha", "beta"}}), NewBox("one two three four")), 30,
			"alpha   beta    ╭────────────╮\n                │ one two    │\n                │ three four │\n                ╰────────────╯",
		},
		{"a Viewer that renders nothing takes no cell", NewColumns("a", NewTable(nil), "b"), 0, "a    b"},
		{"a Viewer that renders nothing takes no fixed width", NewColumns("a", NewTable(nil), "b").WithWidths(1, 9, 3), 80, "a    b"},
		{
			"a Viewer that renders nothing takes no line when stacked", NewColumns("aaaaaaaaaaaaaaa", NewTable(nil), "bbbbbbbbbbbbbbb"), 20,
			"aaaaaaaaaaaaaaa\n\nbbbbbbbbbbbbbbb",
		},
		{"only Viewers that render nothing", NewColumns(NewTable(nil), NewTable(nil)), 80, ""},
		{"one cell is cut to fit at width 1", NewColumns("ab"), 1, "a\nb"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := tt.columns.View(Canvas{}.WithWidth(tt.width)); got != tt.want {
				t.Errorf("View at width %d:\n%q\nwant:\n%q", tt.width, got, tt.want)
			}
		})
	}
}

// The styles of a cell end with the cell, so they reach neither the gap nor
// the cell to its right.
func TestColumnsStyles(t *testing.T) {
	c := pinned(io.Discard).WithColorLevel(color.Level16).Canvas()

	got := NewColumns("\x1b[32mgreen\nlines", "\x1b[1mbold").View(c)
	want := "\x1b[32mgreen\x1b[0m    \x1b[1mbold\x1b[0m\n\x1b[32mlines\x1b[0m"

	if got != want {
		t.Errorf("styled cells on 16 colors:\n%q\nwant:\n%q", got, want)
	}
}

func TestColumnsIsImmutable(t *testing.T) {
	widths := []int{5}
	base := NewColumns("a", "b").WithWidths(widths...)
	widths[0] = 9
	_ = base.WithGap(1).WithEqualWidth(true).WithWidths(1, 2).WithWidth(3)

	if got, want := base.View(Canvas{}.WithWidth(80)), "a        b"; got != want {
		t.Errorf("the base columns after options on copies = %q; want %q", got, want)
	}
}

func FuzzColumns(f *testing.F) {
	f.Add("one two three", "日本語のテキスト", "x", 40, 4, 0, false)
	f.Add("\x1b[31mred\nlines\x1b[0m", "\t\x00\xff", "", 1, 0, 3, true)
	f.Add("a", "b", "c", 0, 1, 1, false)

	f.Fuzz(func(t *testing.T, a, b, cell string, width, gap, fixed int, equal bool) {
		width = min(max(width, 0), 120)
		columns := NewColumns(a, NewBox(b).WithExpand(equal), NewTable([][]string{{a, cell}}), cell).
			WithGap(gap%8).WithWidths(fixed%30, 0, fixed%7).WithEqualWidth(equal)

		for _, c := range fuzzCanvases(width) {
			checkView(t, c, columns.View(c))
		}
	})
}

func TestColumnsCleansCallerText(t *testing.T) {
	for _, c := range fuzzCanvases(80) {
		checkView(t, c, NewColumns(hostileText, NewStack(hostileText)).WithGap(1).View(c))
	}
}

func TestColumnsHugeArguments(t *testing.T) {
	for _, n := range hugeArguments {
		for _, width := range []int{0, 80} {
			c := Canvas{}.WithWidth(width)

			bounded(t, fmt.Sprintf("WithGap(%d) at width %d", n, width), func() string {
				return NewColumns("a", "b", "c").WithGap(n).View(c)
			})
			bounded(t, fmt.Sprintf("WithWidths(%d, %d) at width %d", n, n, width), func() string {
				return NewColumns("a", "b").WithWidths(n, n).View(c)
			})
			bounded(t, fmt.Sprintf("WithWidth(%d) at width %d", n, width), func() string {
				return NewColumns(NewBox("a").WithExpand(true), "b").WithWidth(n).WithEqualWidth(true).View(c)
			})
		}
	}

	// Widths that overflow an int when summed do not fit 80 columns.
	if got, want := NewColumns("a", "b").WithWidths(math.MaxInt, math.MaxInt).View(Canvas{}.WithWidth(80)), "a\n\nb"; got != want {
		t.Errorf("WithWidths(MaxInt, MaxInt) at width 80 = %q; want %q", got, want)
	}
}

// Columns render a cell once where it fits its share, so nested columns
// cost the same at every level.
func TestColumnsRenderCellsOnce(t *testing.T) {
	for _, width := range []int{0, 120} {
		calls := 0

		var v Viewer = countingViewer{text: "abc", calls: &calls}
		for range 12 {
			v = NewColumns(v, "x")
		}

		_ = v.View(Canvas{}.WithWidth(width))

		if calls != 1 {
			t.Errorf("12 nested columns at width %d rendered their first cell %d times; want 1", width, calls)
		}
	}
}
