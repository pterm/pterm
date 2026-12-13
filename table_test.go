package pterm

import (
	"bytes"
	"errors"
	"io"
	"strings"
	"testing"
	"time"

	"atomicgo.dev/color"
	"github.com/pterm/pterm/internal/layout"
	"github.com/pterm/pterm/internal/vttest"
)

// services is the table of the style guide. The status cells are toned by
// the caller, as every cell color is.
func services(c Canvas) [][]string {
	return [][]string{
		{"Name", "Status", "Region", "Replicas", "CPU", "Age"},
		{"api", c.Sprint(ToneSuccess, "running"), "eu-central-1", "5", "41%", "4d"},
		{"worker", c.Sprint(ToneSuccess, "running"), "eu-central-1", "3", "67%", "4d"},
		{"scheduler", c.Sprint(ToneWarning, "degraded"), "eu-west-1", "1", "93%", "12h"},
		{"billing", c.Sprint(ToneFaint, "stopped"), "us-east-1", "0", "0%", "31d"},
	}
}

func TestTableSnapshots(t *testing.T) {
	snapshot(t, "services", func(out *Output) {
		out.Println(NewTable(services(out.Canvas())).WithHeader(true))
	})

	snapshot(t, "bordered", func(out *Output) {
		out.Println(NewTable(services(out.Canvas())).WithHeader(true).WithBorder(BorderRounded).WithStripes(true))
	})

	changes := [][]string{
		{"Kind", "Target", "Size", "Why"},
		{"link", "~/.config/acme/profiles/production/settings.json", "1.2 kB", "The file moved to the shared config in the last release."},
		{"copy", "~/.local/share/acme/cache/index.db", "48 MB", "Rebuilt from the registry."},
	}

	snapshotView(t, "fit", NewTable(changes).
		WithHeader(true).
		WithColumnShrink(1, ShrinkStart).
		WithColumnOptional(3, true))

	snapshotView(t, "wrapped", NewTable(changes).
		WithHeader(true).
		WithRowLines(true).
		WithColumnMaxWidth(1, 24).
		WithColumnMaxWidth(3, 30))
}

func TestTableLayout(t *testing.T) {
	rows := [][]string{
		{"Name", "Count", "Note"},
		{"alpha", "5", "first"},
		{"beta", "1,284", "second"},
	}

	tests := []struct {
		name  string
		table Table
		width int
		want  string
	}{
		{"no rows", NewTable(nil), 80, ""},
		{"rows without cells", NewTable([][]string{{}, {}}), 80, ""},
		{"an empty row at the end", NewTable([][]string{{"a"}, {}}), 80, "a"},
		{"an empty row after a header", NewTable([][]string{{"a"}, {}}).WithHeader(true), 80, "A\n─"},
		{"no header, no rule", NewTable(rows[1:]), 80, "alpha       5   first\nbeta    1,284   second"},
		{
			"header in capitals over a rule as wide as the table", NewTable(rows).WithHeader(true), 80,
			"NAME    COUNT   NOTE\n──────────────────────\nalpha       5   first\nbeta    1,284   second",
		},
		{"a header alone", NewTable(rows[:1]).WithHeader(true), 80, "NAME   COUNT   NOTE\n───────────────────"},
		{
			"ragged rows", NewTable([][]string{{"a"}, {"b", "c", "d"}, {}, {"e", "f"}}), 80,
			"a\nb   c   d\n\ne   f",
		},
		{
			"a column of numbers aligns right, an empty cell does not count",
			NewTable([][]string{{"N"}, {"5"}, {""}, {"-3.2"}, {"41%"}, {"1.2 GB"}}).WithHeader(true), 80,
			"     N\n──────\n     5\n\n  -3.2\n   41%\n1.2 GB",
		},
		{
			"one cell that is no number aligns the column left",
			NewTable([][]string{{"N"}, {"5"}, {"n/a"}}).WithHeader(true), 80,
			"N\n───\n5\nn/a",
		},
		{
			"alignment by option", NewTable(rows[1:]).WithColumnAlign(0, AlignRight).WithColumnAlign(1, AlignLeft).
				WithColumnAlign(2, AlignCenter).WithColumnAlign(9, AlignRight).WithColumnAlign(0, Alignment(7)), 80,
			"alpha   5       first\n beta   1,284   second",
		},
		{
			"a minimum width pads the column", NewTable(rows[1:]).WithColumnMinWidth(0, 8), 80,
			"alpha          5   first\nbeta       1,284   second",
		},
		{
			"a maximum width wraps the cells", NewTable([][]string{{"one two three", "x"}}).WithColumnMaxWidth(0, 7), 80,
			"one two   x\nthree",
		},
		{
			"cells of several lines", NewTable([][]string{{"a\nb", "1"}, {"c", "2\n3\n4"}}), 80,
			"a   1\nb\nc   2\n    3\n    4",
		},
		{
			"row lines", NewTable(rows).WithHeader(true).WithRowLines(true), 80,
			"NAME    COUNT   NOTE\n──────────────────────\nalpha       5   first\n──────────────────────\nbeta    1,284   second",
		},
		{
			"wide characters", NewTable([][]string{{"日本語", "x"}, {"ab", "y"}}), 80,
			"日本語   x\nab       y",
		},
		{
			"cells are cleaned once, tabs and all", NewTable([][]string{{"a\tb", "c\x1b[2K\rd"}}), 80,
			"a       b   cd",
		},
		{
			"an own width holds where the canvas has none", NewTable(rows[1:]).WithWidth(12), 0,
			"a…    5   f…\nb…   1…   s…",
		},
		{
			"an own width never passes the canvas", NewTable(rows[1:]).WithWidth(200), 12,
			"a…    5   f…\nb…   1…   s…",
		},
		{
			"a negative own width is none", NewTable(rows[1:]).WithWidth(-5), 0,
			"alpha       5   first\nbeta    1,284   second",
		},
		{
			"square border", NewTable(rows[1:]).WithBorder(BorderSquare), 80,
			"┌───────┬───────┬────────┐\n│ alpha │     5 │ first  │\n│ beta  │ 1,284 │ second │\n└───────┴───────┴────────┘",
		},
		{
			"heavy border with a header", NewTable(rows[:2]).WithHeader(true).WithBorder(BorderHeavy), 80,
			"┏━━━━━━━┳━━━━━━━┳━━━━━━━┓\n┃ NAME  ┃ COUNT ┃ NOTE  ┃\n┣━━━━━━━╋━━━━━━━╋━━━━━━━┫\n┃ alpha ┃     5 ┃ first ┃\n┗━━━━━━━┻━━━━━━━┻━━━━━━━┛",
		},
		{
			"double border", NewTable([][]string{{"a"}}).WithBorder(BorderDouble).WithBorder(Border(9)), 80,
			"╔═══╗\n║ a ║\n╚═══╝",
		},
		{
			"a border that is none", NewTable([][]string{{"a"}}).WithBorder(BorderDouble).WithBorder(BorderNone), 80, "a",
		},
		{
			"a frame cut at a canvas it cannot fit", NewTable([][]string{{"abc"}}).WithBorder(BorderSquare), 3,
			"┌──\n│ …\n└──",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := tt.table.View(Canvas{}.WithWidth(tt.width)); got != tt.want {
				t.Errorf("View at width %d:\n%s\nwant:\n%s", tt.width, got, tt.want)
			}
		})
	}

	ascii := pinned(io.Discard).WithGlyphs(GlyphsASCII()).Canvas()
	want := "+-------+-------+--------+\n| alpha |     5 | first  |\n| beta  | 1,284 | second |\n+-------+-------+--------+"

	if got := NewTable(rows[1:]).WithBorder(BorderDouble).View(ascii); got != want {
		t.Errorf("a border in ASCII:\n%s\nwant:\n%s", got, want)
	}
}

// The order in which a table that is too wide gives width up.
func TestTableFit(t *testing.T) {
	rows := [][]string{
		{"Kind", "Target", "Size", "Reason"},
		{"link", "~/.config/acme/settings.json", "1.2 kB", "moved to the shared config"},
	}
	table := NewTable(rows).WithHeader(true)

	tests := []struct {
		name  string
		table Table
		width int
		want  string
	}{
		{"it fits", table, 80, "link   ~/.config/acme/settings.json   1.2 kB   moved to the shared config"},
		{"an unknown width fits nothing", table.WithColumnOptional(3, true), 0, "link   ~/.config/acme/settings.json   1.2 kB   moved to the shared config"},
		{
			"1: an optional column is dropped before anything narrows",
			table.WithColumnOptional(3, true).WithColumnShrink(1, ShrinkEnd), 70,
			"link   ~/.config/acme/settings.json   1.2 kB",
		},
		{
			"1: of several optional columns the rightmost goes first",
			table.WithColumnOptional(3, true).WithColumnOptional(2, true), 72,
			"link   ~/.config/acme/settings.json   1.2 kB",
		},
		{
			"1: an optional column that still fits stays",
			table.WithColumnOptional(3, true).WithColumnOptional(2, true), 73,
			"link   ~/.config/acme/settings.json   1.2 kB   moved to the shared config",
		},
		{
			"2: a column marked to shrink narrows, the others stay whole",
			table.WithColumnShrink(1, ShrinkEnd), 60,
			"link   ~/.config/acme…   1.2 kB   moved to the shared config",
		},
		{
			"2: a path is cut at the start",
			table.WithColumnShrink(1, ShrinkStart), 60,
			"link   …/settings.json   1.2 kB   moved to the shared config",
		},
		{
			"2: a column shrinks to 12 cells and no further",
			table.WithColumnShrink(1, ShrinkEnd), 57,
			"link   ~/.config/a…   1.2 kB   moved to the shared config",
		},
		{
			"2: its own minimum replaces the 12",
			table.WithColumnShrink(1, ShrinkEnd).WithColumnMinWidth(1, 20), 58,
			"link   ~/.config/acme/sett…   1.2 kB   moved to the share…",
		},
		{
			"3: then every other column narrows, the widest first",
			table.WithColumnShrink(1, ShrinkEnd), 50,
			"link   ~/.config/a…   1.2 kB   moved to the share…",
		},
		{
			"3: without marks the widest columns give way",
			table, 50,
			"link   ~/.config/acme/…   1.2 kB   moved to the s…",
		},
		{
			"3: down to one character and the ellipsis",
			table, 17,
			"l…   ~…   1…   m…",
		},
		{
			"4: then columns leave from the right",
			table, 16,
			"link   ~/…   1.…",
		},
		{
			"4: the first column always stays",
			table.WithColumnOptional(0, true), 4,
			"link",
		},
		{
			"4: and narrows as far as it must",
			table, 3,
			"li…",
		},
		{"4: down to one cell", table, 1, "…"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := tt.table.View(Canvas{}.WithWidth(tt.width))
			row := got[strings.LastIndex(got, "\n")+1:]

			if row != tt.want {
				t.Errorf("row at width %d = %q; want %q", tt.width, row, tt.want)
			}

			if w := (layout.Ruler{}).Width(got); tt.width > 0 && w > tt.width {
				t.Errorf("table is %d cells wide at width %d:\n%s", w, tt.width, got)
			}
		})
	}
}

func TestIsNumber(t *testing.T) {
	numbers := []string{"5", "0", "-3.2", "+7", "−7", "1,284", "1_000", "41%", "12h", "4d", "1.2 GB", "850ms", "3 req/s", "20°"}
	others := []string{"", "-", "#1284", "v1.4.2", "3f9a2c1", "2024-01-01", "1m 12s", "1e5", "n/a", ".5", "1.", "5 minutes", "12:30", "running"}

	for _, s := range numbers {
		if !isNumber(s) {
			t.Errorf("isNumber(%q) = false; want true", s)
		}
	}

	for _, s := range others {
		if isNumber(s) {
			t.Errorf("isNumber(%q) = true; want false", s)
		}
	}

	// A number stays a number when the caller tones it.
	styled := NewTable([][]string{{"\x1b[32m12\x1b[0m"}, {"7"}}).View(Canvas{}.WithWidth(80))
	if want := "12\n 7"; styled != want {
		t.Errorf("a column of styled numbers = %q; want %q", styled, want)
	}
}

func TestNewTableFromCSV(t *testing.T) {
	table, err := NewTableFromCSV(strings.NewReader("name,replicas\napi,3\n\"worker, big\",12,extra\n"))
	if err != nil {
		t.Fatalf("NewTableFromCSV error = %v; want nil", err)
	}

	want := "NAME          REPLICAS\n──────────────────────────────\napi                  3\nworker, big         12   extra"
	if got := table.WithHeader(true).View(Canvas{}); got != want {
		t.Errorf("table from CSV:\n%s\nwant:\n%s", got, want)
	}

	if _, err := NewTableFromCSV(strings.NewReader("a,\"b\n")); err == nil || !strings.HasPrefix(err.Error(), "pterm: ") {
		t.Errorf("NewTableFromCSV(broken quote) error = %v; want an error that starts with pterm:", err)
	}

	boom := errors.New("boom")
	if _, err := NewTableFromCSV(failingReader{boom}); !errors.Is(err, boom) {
		t.Errorf("NewTableFromCSV(failing reader) error = %v; want the error of the reader", err)
	}

	if table, err := NewTableFromCSV(nil); err != nil || table.String() != "" {
		t.Errorf("NewTableFromCSV(nil) = %q, %v; want an empty table", table.String(), err)
	}
}

type failingReader struct{ err error }

func (f failingReader) Read([]byte) (int, error) { return 0, f.err }

func TestNewTableFromStructs(t *testing.T) {
	type service struct {
		Name   string
		Uptime time.Duration `pterm:"Up for"`
		Port   int           `pterm:""`
		Secret string        `pterm:"-"`
		hidden int
	}

	services := []service{{Name: "api", Uptime: 102 * time.Hour, Port: 8080, hidden: 1}, {Name: "worker", Uptime: 5 * time.Minute, Port: 9090}}

	want := "NAME     UP FOR   PORT\n──────────────────────\napi      4d 6h    8080\nworker   5m       9090"
	if got := NewTableFromStructs(services).View(Canvas{}); got != want {
		t.Errorf("table from structs:\n%s\nwant:\n%s", got, want)
	}

	// A nil pointer is a row of empty cells, which is an empty line.
	pointers := []*service{{Name: "api", Uptime: time.Hour, Port: 1}, nil, {Name: "db", Port: 2}}
	if got, want := NewTableFromStructs(pointers).View(Canvas{}), "NAME   UP FOR   PORT\n────────────────────\napi        1h      1\n\ndb         0s      2"; got != want {
		t.Errorf("table from pointers with a nil one:\n%q\nwant:\n%q", got, want)
	}

	if got, want := NewTableFromStructs([]service(nil)).View(Canvas{}), "NAME   UP FOR   PORT\n────────────────────"; got != want {
		t.Errorf("table from no structs:\n%s\nwant the header:\n%s", got, want)
	}

	if got, want := NewTableFromStructs([]int{3, 14}).View(Canvas{}), "VALUE\n─────\n    3\n   14"; got != want {
		t.Errorf("table from values that are no structs:\n%s\nwant:\n%s", got, want)
	}

	durations := []time.Duration{12 * time.Hour, 72 * time.Second, 0}
	if got, want := NewTableFromStructs(durations).View(Canvas{}), "VALUE\n──────\n12h\n1m 12s\n0s"; got != want {
		t.Errorf("table from durations:\n%s\nwant:\n%s", got, want)
	}

	if got := NewTableFromStructs([]struct{ a int }{{1}}).View(Canvas{}); got != "" {
		t.Errorf("table from structs without exported fields = %q; want nothing", got)
	}
}

// A table reads its rows when it renders and never writes to them, and an
// option never changes the table it was called on.
func TestTableIsImmutable(t *testing.T) {
	rows := [][]string{{"name\t", "x"}, {"a", "b"}}
	base := NewTable(rows).WithColumnAlign(0, AlignRight)
	_ = base.WithColumnAlign(0, AlignLeft).WithColumnOptional(1, true).WithColumnMinWidth(0, 20).WithColumnShrink(0, ShrinkEnd).
		WithColumnShrink(0, Shrink(9)).WithColumnMaxWidth(-1, 3).WithHeader(true)

	if got, want := base.View(Canvas{}), "name       x\n       a   b"; got != want {
		t.Errorf("the base table after options on copies:\n%q\nwant:\n%q", got, want)
	}

	if rows[0][0] != "name\t" {
		t.Errorf("View changed the rows of the caller: %q", rows[0][0])
	}
}

// The colors a caller put into a cell follow the output the table is
// printed on.
func TestTableReducesCellColors(t *testing.T) {
	rows := [][]string{{"\x1b[38;2;255;0;0mred\x1b[39m"}}

	var buf bytes.Buffer

	pinned(&buf).WithColorLevel(color.Level16).Println(NewTable(rows))

	if got, want := buf.String(), "\x1b[91mred\x1b[39m\x1b[0m\n"; got != want {
		t.Errorf("a 24-bit cell on a 16-color output = %q; want %q", got, want)
	}
}

func FuzzTable(f *testing.F) {
	f.Add("name", "status", "5", "a longer cell with words", 40, true, 1)
	f.Add("日本語", "\x1b[31mred\x1b[0m", "1,284", "line\nbreak", 12, false, 2)
	f.Add("\t", "\x1b[2K\r", "", "\x00\xff", 1, true, 3)
	f.Add("a", "b", "c", "d", 0, false, 0)

	f.Fuzz(func(t *testing.T, a, b, c, d string, width int, header bool, border int) {
		width = min(max(width, 0), 120)
		rows := [][]string{{a, b, c}, {d, a}, {b, c, d, a}}

		table := NewTable(rows).WithHeader(header).WithBorder(Border(border%5)).
			WithColumnShrink(1, ShrinkStart).WithColumnOptional(2, true).WithColumnMaxWidth(3, 9)

		got := table.View(Canvas{}.WithWidth(width))
		vttest.NoEscapes(t, got)

		if width == 0 {
			return
		}

		for line := range strings.SplitSeq(got, "\n") {
			if w := (layout.Ruler{}).Width(line); w > width {
				t.Fatalf("a line of %d cells at width %d: %q", w, width, line)
			}
		}
	})
}

// TestTableHeaderStyles reads the raw bytes of a styled header row: each
// change of style comes once, without a reset behind a close and without a
// style that closes only to open again.
func TestTableHeaderStyles(t *testing.T) {
	rows := [][]string{{"Name", "Age"}, {"api", "4d"}}

	tests := []struct {
		name   string
		level  color.Level
		border Border
		want   string
	}{
		{"16 colors", color.Level16, BorderNone, "\x1b[2mNAME   AGE\x1b[22m"},
		{"16 colors with a border", color.Level16, BorderRounded, "\x1b[2m│ NAME │ AGE │\x1b[22m"},
		{
			"true color with a border", color.LevelTrueColor, BorderRounded,
			"\x1b[38;2;91;94;98m│\x1b[39m \x1b[38;2;147;149;154mNAME\x1b[39m \x1b[38;2;91;94;98m│\x1b[39m " +
				"\x1b[38;2;147;149;154mAGE\x1b[39m \x1b[38;2;91;94;98m│\x1b[39m",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var buf bytes.Buffer

			pinned(&buf).WithColorLevel(tt.level).Println(NewTable(rows).WithHeader(true).WithBorder(tt.border))

			lines := strings.Split(buf.String(), "\n")

			head := lines[0]
			if tt.border != BorderNone {
				head = lines[1]
			}

			if head != tt.want {
				t.Errorf("header row of %v = %q; want %q", rows[0], head, tt.want)
			}
		})
	}
}
