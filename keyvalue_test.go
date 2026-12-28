package pterm

import (
	"math"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/pterm/pterm/internal/layout"
	"github.com/pterm/pterm/internal/vttest"
)

// release is the key-value list of the style guide.
func release(c Canvas) KeyValue {
	return NewKeyValue([]Pair{
		{Key: "Version", Value: c.Sprint(ToneAccent, "1.4.2"), Hint: "released 2 hours ago"},
		{Key: "Commit", Value: "3f9a2c1"},
		{Key: "Image", Value: "ghcr.io/acme/api:1.4.2"},
		{Key: "Region", Value: "eu-central-1"},
		{Key: "Replicas", Value: 5, Hint: "3 minimum"},
		{Key: "Uptime", Value: 102 * time.Hour},
		{Key: "Notes", Value: "Rolled out one replica at a time; the health check passed on every one of them."},
	})
}

func TestKeyValueSnapshots(t *testing.T) {
	snapshot(t, "release", func(out *Output) { out.Println(release(out.Canvas())) })

	snapshotView(t, "notes", NewKeyValue([]Pair{
		{Key: "Name", Value: "api"},
		{Key: "Configured in ~/.config/acme"},
		{Key: "Port", Value: 8080},
		{},
		{Value: "Restart the service to apply changes."},
	}))
}

func TestKeyValueLayout(t *testing.T) {
	pairs := []Pair{{Key: "Name", Value: "api"}, {Key: "Replicas", Value: 5, Hint: "3 minimum"}}

	tests := []struct {
		name  string
		kv    KeyValue
		width int
		want  string
	}{
		{"no pairs", NewKeyValue(nil), 80, ""},
		{"labels padded to the longest", NewKeyValue(pairs), 80, "Name       api\nReplicas   5  3 minimum"},
		{"one pair", NewKeyValue(pairs[:1]), 80, "Name   api"},
		{"an empty row", NewKeyValue([]Pair{{Key: "a", Value: 1}, {}, {Key: "b", Value: 2}}), 80, "a   1\n\nb   2"},
		{"a key alone is a note", NewKeyValue([]Pair{{Key: "a", Value: 1}, {Key: "a long note"}}), 80, "a   1\na long note"},
		{"a note does not widen the labels", NewKeyValue([]Pair{{Key: "a", Value: 1}, {Key: "note", Value: ""}}), 80, "a   1\nnote"},
		{"a value alone is plain text", NewKeyValue([]Pair{{Key: "a", Value: 1}, {Value: "text", Hint: "h"}}), 80, "a   1\ntext  h"},
		{"a nil value is not set", NewKeyValue([]Pair{{Key: "a", Value: nil}}), 80, "a"},
		{"a hint alone has no gap in front", NewKeyValue([]Pair{{Hint: "h"}}), 80, "h"},
		{"a nil pointer Viewer reads <nil>", NewKeyValue([]Pair{{Key: "a", Value: (*widthViewer)(nil)}}), 80, "a   <nil>"},
		{
			"the narrowest value column stays beside its label",
			NewKeyValue([]Pair{{Key: "Description", Value: "one two three"}}), 26,
			"Description   one two\n              three",
		},
		{
			"one column less moves the value under its label",
			NewKeyValue([]Pair{{Key: "Description", Value: "one two three"}}), 25,
			"Description\n  one two three",
		},
		{
			"a long value wraps under the value column",
			NewKeyValue([]Pair{{Key: "Note", Value: "one two three four five six"}}), 20,
			"Note   one two three\n       four five six",
		},
		{
			"the hint wraps with its value",
			NewKeyValue([]Pair{{Key: "Note", Value: "one two three", Hint: "four five"}}), 20,
			"Note   one two three\n       four five",
		},
		{
			"lines of a value stay under the value column",
			NewKeyValue([]Pair{{Key: "Note", Value: "one\ntwo\n\nthree"}}), 80,
			"Note   one\n       two\n\n       three",
		},
		{
			"too little room puts the value under its label",
			NewKeyValue([]Pair{{Key: "Description", Value: "one two three four"}}), 20,
			"Description\n  one two three four",
		},
		{"an unknown width wraps nothing", NewKeyValue([]Pair{{Key: "a", Value: strings.Repeat("x ", 50)}}), 0, "a   " + strings.TrimSpace(strings.Repeat("x ", 50))},
		{"a Viewer gets the value column", NewKeyValue([]Pair{{Key: "Disk", Value: widthViewer{}}}), 30, "Disk   [23]"},
		{"a Viewer of unknown width", NewKeyValue([]Pair{{Key: "Disk", Value: widthViewer{}}}), 0, "Disk   [0]"},
		{"a Viewer under its label", NewKeyValue([]Pair{{Key: "Disk usage", Value: widthViewer{}}}), 20, "Disk usage\n  [18]"},
		{"a duration", NewKeyValue([]Pair{{Key: "Up", Value: 96 * time.Hour}}), 80, "Up   4d"},
		{"wide characters", NewKeyValue([]Pair{{Key: "日本", Value: 1}, {Key: "abc", Value: 2}}), 80, "日本   1\nabc    2"},
		{"labels are one line", NewKeyValue([]Pair{{Key: "a\nb", Value: 1}}), 80, "a b   1"},
		{"text is cleaned", NewKeyValue([]Pair{{Key: "a\x1b[2K", Value: "b\x07\tc"}}), 80, "a   b       c"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := tt.kv.View(Canvas{}.WithWidth(tt.width)); got != tt.want {
				t.Errorf("View at width %d:\n%q\nwant:\n%q", tt.width, got, tt.want)
			}
		})
	}
}

func TestKeyValueColors(t *testing.T) {
	c := variantOutput(nil, vttest.Variant{Colors: vttest.TrueColor, Width: 80}).Canvas()
	got := NewKeyValue([]Pair{{Key: "a", Value: "b", Hint: "h"}}).View(c)
	// The layout closes every style at the end of a cell.
	want := c.Sprint(ToneMuted, "a") + "\x1b[0m   b" + hintGap + c.Sprint(ToneFaint, "h")

	if got != want {
		t.Errorf("a colored row = %q; want the label muted and the hint faint, %q", got, want)
	}
}

func TestNewKeyValueFromMap(t *testing.T) {
	if got, want := NewKeyValueFromMap(map[string]int{"b": 2, "a": 1, "c": 3}).View(Canvas{}), "a   1\nb   2\nc   3"; got != want {
		t.Errorf("from a map of strings:\n%s\nwant:\n%s", got, want)
	}

	if got, want := NewKeyValueFromMap(map[int]any{10: widthViewer{}, 9: "x"}).View(Canvas{}), "9    x\n10   [0]"; got != want {
		t.Errorf("from a map of ints:\n%s\nwant:\n%s", got, want)
	}

	if got, want := NewKeyValueFromMap(map[float64]string{math.NaN(): "nan", 1: "one"}).View(Canvas{}), "NaN   nan\n1     one"; got != want {
		t.Errorf("from a map with a NaN key:\n%s\nwant:\n%s", got, want)
	}

	// Values from data are values, even empty ones.
	if got, want := NewKeyValueFromMap(map[string]any{"a": "", "bb": nil, "c": 1}).View(Canvas{}), "a\nbb   <nil>\nc    1"; got != want {
		t.Errorf("from a map with an empty and a nil value:\n%q\nwant:\n%q", got, want)
	}

	if got := NewKeyValueFromMap(map[string]int(nil)).View(Canvas{}); got != "" {
		t.Errorf("from a nil map = %q; want nothing", got)
	}
}

func TestNewKeyValueFromStruct(t *testing.T) {
	type service struct {
		Name   string
		Uptime time.Duration `pterm:"Up for"`
		Port   int           `pterm:""`
		Secret string        `pterm:"-"`
		hidden int
	}

	s := service{Name: "api", Uptime: 96 * time.Hour, Port: 8080, hidden: 1}
	want := "Name     api\nUp for   4d\nPort     8080"

	if got := NewKeyValueFromStruct(s).View(Canvas{}); got != want {
		t.Errorf("from a struct:\n%s\nwant:\n%s", got, want)
	}

	if got := NewKeyValueFromStruct(&s).View(Canvas{}); got != want {
		t.Errorf("from a pointer to a struct:\n%s\nwant:\n%s", got, want)
	}

	// An empty field is a label with an empty value, which counts for the
	// width of the labels.
	if got, want := NewKeyValueFromStruct(struct{ Address, N string }{"", "x"}).View(Canvas{}), "Address\nN         x"; got != want {
		t.Errorf("from a struct with an empty field:\n%q\nwant:\n%q", got, want)
	}

	others := []struct {
		name string
		v    any
		want string
	}{
		{"a nil pointer", (*service)(nil), "<nil>"},
		{"nil", nil, "<nil>"},
		{"a number", 42, "42"},
		{"a pointer to a pointer", new(&s), "0x"},
		{"no exported fields", struct{ a int }{1}, ""},
	}

	for _, tt := range others {
		if got := NewKeyValueFromStruct(tt.v).View(Canvas{}); !strings.HasPrefix(got, tt.want) || (tt.want == "" && got != "") {
			t.Errorf("from %s = %q; want %q", tt.name, got, tt.want)
		}
	}
}

// The labels of a struct are the headers a table of it has.
func TestStructFieldsMatchTable(t *testing.T) {
	type tagged struct {
		A int `pterm:"first"`
		B int `pterm:"-"`
		C int `pterm:""`
		d int
		E string
	}

	_ = tagged{d: 0} // d is the unexported field that gets no row

	typ := reflect.TypeFor[tagged]()
	header := structRows(typ, reflect.ValueOf([]tagged{}))[0]

	names := make([]string, 0, len(header))
	for _, f := range structFields(typ) {
		names = append(names, f.name)
	}

	if !reflect.DeepEqual(names, header) {
		t.Errorf("structFields names = %q; want the table header %q", names, header)
	}
}

func FuzzKeyValue(f *testing.F) {
	f.Add("Version", "1.4.2", "released", "Notes", "a longer value with words", 40)
	f.Add("日本語", "\x1b[31mred\x1b[0m", "", "", "line\nbreak", 12)
	f.Add("\t", "\x1b[2K\r", "\x00", "\xff", "", 1)

	f.Fuzz(func(t *testing.T, k1, v1, h1, k2, v2 string, width int) {
		width = min(max(width, 0), 120)
		kv := NewKeyValue([]Pair{{Key: k1, Value: v1, Hint: h1}, {Key: k2, Value: v2}, {Key: k1, Value: widthViewer{}}})

		got := kv.View(Canvas{}.WithWidth(width))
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
