package pterm

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"math"
	"slices"
	"strings"
	"testing"
	"time"
	"unicode"
	"unsafe"

	"atomicgo.dev/color"
	"github.com/pterm/pterm/internal/layout"
)

type inspectLimits struct {
	CPU    string
	Memory string
}

type inspectConfig struct {
	Name    string
	Port    int
	Timeout time.Duration
	Limits  inspectLimits
	Tags    []string
	Env     map[string]string
	Token   string `pterm:"-"`
	region  string
}

type inspectLink struct {
	Name string
	Next *inspectLink
}

type inspectSelf *inspectSelf

type panicStringer struct{ Name string }

func (panicStringer) String() string { panic("boom") }

type panicViewer struct{}

func (panicViewer) View(Canvas) string { panic("boom") }

type nilError struct{}

func (*nilError) Error() string { return "never called on nil" }

type hidden struct {
	a int
	b map[string]any
}

func TestInspectSnapshots(t *testing.T) {
	config := inspectConfig{
		Name: "api", Port: 8080, Timeout: 30 * time.Second, Limits: inspectLimits{"2", "512 MB"},
		Tags: []string{"web", "public"}, Env: map[string]string{"REGION": "eu-central-1", "LOG": "json"},
	}

	snapshot(t, "values", func(out *Output) {
		out.Inspect(config)
		out.Inspect([]inspectLimits{{"2", "512 MB"}, {"4", "1 GB"}})
		out.Inspect(fmt.Errorf("could not read config.yaml: %w", errors.New("permission denied")))
		out.Inspect([]int{1, 2, 3})
	})
}

// Inspect prints any value without a panic, and bounds what it prints.
func TestInspectHostileValues(t *testing.T) {
	link := &inspectLink{Name: "a"}
	link.Next = &inspectLink{Name: "b", Next: link}

	selfMap := map[string]any{"x": 1}
	selfMap["self"] = selfMap

	selfSlice := []any{1, nil}
	selfSlice[1] = selfSlice

	var self inspectSelf
	self = &self

	deep := &inspectLink{Name: "0"}
	for k := range 100 {
		deep = &inspectLink{Name: fmt.Sprint(k + 1), Next: deep}
	}

	var nilErr error = (*nilError)(nil)

	tests := []struct {
		name string
		v    any
		want string // the whole output, or with a trailing "…" its start
	}{
		{"nil", nil, "<nil>"},
		{"a nil pointer", (*inspectConfig)(nil), "<nil>"},
		{"a nil pointer to a Viewer", (*Table)(nil), "<nil>"},
		{"a nil map", map[string]int(nil), "map[]"},
		{"a nil slice", []int(nil), "[]"},
		{"a nil error of a pointer type", nilErr, "<nil>"},
		{"a number", 42, "42"},
		{"a string", "hi\tthere", "hi      there"},
		{"a float", math.NaN(), "NaN"},
		{"a duration", 30 * time.Hour, "1d 6h"},
		{"a Stringer", time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC), "2026-01-02 03:04:05 +0000 UTC"},
		{"a Stringer that panics", panicStringer{}, "%!v(PANIC=String method: boom)"},
		{"a Viewer", fixedViewer("viewed"), "viewed"},
		{"a Viewer that panics", panicViewer{}, "%!v(PANIC=Inspect: boom)"},
		{"a channel", make(chan int), "0x…"},
		{"a nil channel", (chan int)(nil), "<nil>"},
		{"a func", func() {}, "0x…"},
		{"an unsafe pointer", unsafe.Pointer(nil), "<nil>"}, //nolint:gosec // a nil unsafe.Pointer is one of the values Inspect must take
		{"a pointer to a number", new(7), "7"},
		{"a pointer that points to itself", self, "<cycle>"},
		{"a slice of numbers", []int{1, 2, 3}, "[1 2 3]"},
		{"an array", [2]string{"a", "b"}, "[a b]"},
		{"a large slice", make([]int, 1000), "[0 0 0 …"},
		{"a slice of slices", [][]int{{1, 2}, {3}}, "[[1 2] [3]]"},
		{"only unexported fields print like fmt", hidden{a: 1, b: map[string]any{"z": 2, "y": 1}}, "{1 map[y:1 z:2]}"},
		{"unexported fields that refer back", hidden{a: 1, b: selfMap}, "{1 map[self:<cycle> x:1]}"},
		{"a slice that holds itself", selfSlice, "[1 <cycle>]"},
		{"pointers in a slice show what they point to", []*int{new(7), nil}, "[7 <nil>]"},
		{"pointers to structs in a slice", []*hidden{{a: 1}}, "[&{1 map[]}]"},
		{"pointers further down show their address", [][]*int{{new(7)}}, "[[0x…"},
		{"a field that is a Viewer", struct{ Status fixedViewer }{"healthy"}, "Status   healthy"},
		{"a field that is a nil Viewer", struct{ Status Viewer }{nil}, "Status   <nil>"},
		{"a struct", struct {
			Name  string
			Admin bool
		}{"ada", true}, "Name    ada\nAdmin   true"},
		{"a pointer to a struct", &struct{ Name string }{"ada"}, "Name   ada"},
		{"a map sorted by key", map[string]int{"timeout": 30, "retries": 3}, "retries   3\ntimeout   30"},
		{"numeric keys by value", map[int]string{10: "ten", 9: "nine", -1: "minus"}, "-1   minus\n9    nine\n10   ten"},
		{"keys of mixed kinds", map[any]int{"b": 1, 2: 2, "a": 3, 1.5: 4}, "1.5   4\n2     2\na     3\nb     1"},
		{"keys that are NaN", map[float64]int{math.NaN(): 1, 1: 2}, "NaN   1\n1     2"},
		{"a slice of structs", []struct {
			Name  string
			Admin bool
		}{{"ada", true}, {"grace", false}}, "NAME    ADMIN\n─────────────\nada     true\ngrace   false"},
		{"a slice of struct pointers with a nil", []*struct{ Name string }{{"ada"}, nil}, "NAME\n─────\nada\n<nil>"},
		{"text in a table stays left", []struct{ A, B string }{{"2 cores", "512 MB"}}, "A         B\n────────────────\n2 cores   512 MB"},
		{"an empty field is an empty value", struct{ Address, N string }{"", "x"}, "Address\nN         x"},
		{"an empty map value is an empty value", map[string]string{"a": "", "bb": "x"}, "a\nbb   x"},
		{"a string ends without a line break", "one\n", "one"},
		{"an error", fmt.Errorf("could not read: %w", errors.New("permission denied")), "┃ ✗ Error\n┃ could not read\n┃ caused by: permission denied"},
		{
			"nested data", inspectConfig{
				Name: "api", Port: 8080, Timeout: 30 * time.Second, Limits: inspectLimits{"2", "512 MB"},
				Tags: []string{"a", "b"}, Env: map[string]string{"B": "2", "A": "1"}, Token: "secret", region: "eu",
			},
			"inspectConfig\n├─ Name      api\n├─ Port      8080\n├─ Timeout   30s\n├─ Limits\n│  ├─ CPU      2\n│  └─ Memory   512 MB\n" +
				"├─ Tags      [a b]\n└─ Env\n   ├─ A   1\n   └─ B   2",
		},
		{"a cycle of pointers", link, "inspectLink\n├─ Name   a\n└─ Next\n   ├─ Name   b\n   └─ Next   <cycle>"},
		{"a map that holds itself", selfMap, "map[string]interface {}\n├─ self   <cycle>\n└─ x      1"},
		{"a slice of maps", []map[string]int{{"a": 1}, nil}, "[]map[string]int\n├─ 0\n│  └─ a   1\n└─ 1   map[]"},
		{
			"labels are one line", map[string]any{"a\nb": map[string]string{"c\nd": "e", "f": "g"}},
			"map[string]interface {}\n└─ a b\n   ├─ c d   e\n   └─ f     g",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := inspection{v: tt.v}.View(Canvas{}.WithWidth(80))

			if start, ok := strings.CutSuffix(tt.want, "…"); ok {
				if !strings.HasPrefix(got, start) {
					t.Errorf("Inspect(%s) = %q; want it to start with %q", tt.name, got, start)
				}

				return
			}

			if got != tt.want {
				t.Errorf("Inspect(%s):\n%q\nwant:\n%q", tt.name, got, tt.want)
			}
		})
	}

	// Deep data stops at the depth bound of 32 levels, two lines each,
	// behind the root and before the line that marks the cut. The lines fit
	// the width.
	got := (inspection{v: deep}).View(Canvas{}.WithWidth(80))
	if lines := strings.Count(got, "\n") + 1; !strings.HasSuffix(got, "…") || lines != 66 {
		t.Errorf("Inspect of a list 101 levels deep has %d lines; want it cut after 32 levels, in 66 lines:\n%s", lines, got)
	}

	for line := range strings.SplitSeq(got, "\n") {
		if w := (layout.Ruler{}).Width(line); w > 80 {
			t.Fatalf("a line of %d cells at width 80: %q", w, line)
		}
	}
}

func TestInspectBounds(t *testing.T) {
	large := make([]int, 1234)
	if got := (inspection{v: large}).View(Canvas{}); !strings.HasSuffix(got, " … 1,134 more]") {
		t.Errorf("Inspect of 1234 numbers ends in %q; want the count of what it left out", got[max(len(got)-20, 0):])
	}

	type row struct{ N int }

	rows := make([]row, 250)
	if got := (inspection{v: rows}).View(Canvas{}); strings.Count(got, "\n") != 2+inspectItems || !strings.HasSuffix(got, "… 150 more") {
		t.Errorf("Inspect of 250 rows has %d lines; want the header, %d rows and a line for the rest", strings.Count(got, "\n")+1, inspectItems)
	}

	keys := map[int]int{}
	for k := range 150 {
		keys[k] = k
	}

	if got := (inspection{v: keys}).View(Canvas{}); !strings.HasPrefix(got, "0    0\n1    1") || !strings.HasSuffix(got, "99   99\n… 50 more") {
		t.Errorf("Inspect of 150 keys:\n%s\nwant the first 100 in order and a line for the rest", got)
	}

	// Data both wide and deep shows no more than the budget.
	wide := make([][][]map[string]int, 50)
	for a := range wide {
		wide[a] = make([][]map[string]int, 50)
		for b := range wide[a] {
			wide[a][b] = []map[string]int{{"x": 1}}
		}
	}

	if got := (inspection{v: wide}).View(Canvas{}); strings.Count(got, "\n") > 2000 || !strings.Contains(got, "…") {
		t.Errorf("Inspect of 2500 nested maps printed %d lines; want at most 2000, the budget", strings.Count(got, "\n"))
	}
}

// inspectNest is a slice type whose elements are slices of the same type.
type inspectNest []inspectNest

// Slices that share their elements are looked at once per level, not once
// per path, which would take 2^32 steps here.
func TestInspectSharedElements(t *testing.T) {
	a := inspectNest{}
	for range 40 {
		a = inspectNest{a, a}
	}

	b := []any{}
	for range 20 {
		b = []any{b, b, b, b, b, b, b, b, b, b}
	}

	for name, v := range map[string]any{"two of the same slice": a, "ten of the same []any": b} {
		done := make(chan string, 1)

		go func() { done <- inspection{v: v}.View(Canvas{}.WithWidth(80)) }()

		// The deadline turns a hang into a failure instead of a test that
		// runs until the binary times out.
		select {
		case got := <-done:
			if !strings.Contains(got, "…") {
				t.Errorf("Inspect(%s) shows no cut: %q", name, got)
			}

		case <-time.After(30 * time.Second):
			t.Fatalf("Inspect(%s) did not return", name)
		}
	}
}

func TestInspectFits(t *testing.T) {
	tests := []struct {
		name  string
		v     any
		width int
		want  string
	}{
		{"a string wraps at the width", "one two three four five", 10, "one two\nthree four\nfive"},
		{"a string wraps beyond the reading width", strings.Repeat("word ", 20), 120, strings.TrimSpace(strings.Repeat("word ", 20))},
		{"an error is cut to the width", errors.New("x"), 1, strings.TrimSuffix(strings.Repeat("┃\n", 7), "\n")},
		{"a panic wraps at the width", panicViewer{}, 10, "%!v(PANIC=\nInspect:\nboom)"},
	}

	for _, tt := range tests {
		if got := (inspection{v: tt.v}).View(Canvas{}.WithWidth(tt.width)); got != tt.want {
			t.Errorf("Inspect(%s) at width %d = %q; want %q", tt.name, tt.width, got, tt.want)
		}
	}
}

// hostileViewer panics with text that holds control characters.
type hostileViewer struct{}

func (hostileViewer) View(Canvas) string { panic(hostile) }

func TestInspectCleansCallerText(t *testing.T) {
	values := map[string]any{
		"a string":     hostile,
		"a panic":      hostileViewer{},
		"a struct":     struct{ A string }{hostile},
		"a map":        map[string]string{hostile: hostile},
		"a nested map": map[string]any{hostile: map[string]any{hostile: []string{hostile}}},
		"a table":      []struct{ A string }{{hostile}},
		"an error":     fmt.Errorf("%s: %w", hostile, errors.New(hostile)),
	}

	for name, v := range values {
		noControls(t, name, inspection{v: v}.View(Canvas{}))
		noControls(t, name+" at width 20", inspection{v: v}.View(Canvas{}.WithWidth(20)))
	}
}

// Where the output draws ASCII glyphs, every mark of Inspect is ASCII.
func TestInspectASCII(t *testing.T) {
	ascii := New(io.Discard).WithGlyphs(GlyphsASCII()).WithColorLevel(color.LevelNone).Canvas()

	type row struct{ N int }

	keys := map[int]int{}
	for k := range 150 {
		keys[k] = k
	}

	deep := &inspectLink{Name: "0"}
	for k := range 40 {
		deep = &inspectLink{Name: fmt.Sprint(k + 1), Next: deep}
	}

	wide := make([][]map[string]int, 50)
	for a := range wide {
		wide[a] = make([]map[string]int, 50)
	}

	values := map[string]any{
		"a long slice": make([]int, 300), "a long table": make([]row, 250), "a large map": keys,
		"deep data": deep, "wide data": wide, "a deep slice": deepSlice(40),
	}

	for name, v := range values {
		got := inspection{v: v}.View(ascii)

		for _, r := range got {
			if r > unicode.MaxASCII {
				t.Errorf("Inspect(%s) in ASCII holds %q", name, r)

				break
			}
		}
	}
}

// deepSlice returns a slice that holds a slice, depth levels deep.
func deepSlice(depth int) any {
	var v any = []int{1}
	for range depth {
		v = []any{v}
	}

	return v
}

func TestInspectPrints(t *testing.T) {
	var buf bytes.Buffer

	pinned(&buf).Inspect(map[string]int{"b": 2, "a": 1})

	if got, want := buf.String(), "a   1\nb   2\n"; got != want {
		t.Errorf("Output.Inspect printed %q; want %q", got, want)
	}

	if got, want := captureStdout(t, func() { Inspect(42) }), "42\n"; got != want {
		t.Errorf("Inspect(42) printed %q; want %q", got, want)
	}

	// A nil output is the default output.
	var nilOutput *Output

	if got, want := captureStdout(t, func() { nilOutput.Inspect("x") }), "x\n"; got != want {
		t.Errorf("a nil Output.Inspect printed %q; want %q", got, want)
	}
}

// fuzzValue builds a value for Inspect from data: strings with any bytes,
// slices, maps, structs and pointers, where a later step can make a
// pointer or a slice element refer to any value built before, itself
// included.
func fuzzValue(data []byte) any {
	type record struct {
		Name  string
		Value any
		Next  *record
	}

	pool := []any{"", 0}

	pick := func(b byte) any { return pool[int(b)%len(pool)] }

	// name returns a string of the pool as a name, or a name made from b:
	// fmt would never finish the text of a cycle.
	name := func(b byte) string {
		if s, ok := pick(b).(string); ok {
			return s
		}

		return fmt.Sprint("k", b)
	}

	for len(data) >= 2 && len(pool) < 64 {
		op, arg := data[0], data[1]
		data = data[2:]

		switch op % 7 {
		case 0:
			n := min(int(arg%24), len(data))
			pool, data = append(pool, string(data[:n])), data[n:]
		case 1:
			items := make([]any, int(arg%5))
			for k := range items {
				items[k] = pool[(int(arg)+k)%len(pool)]
			}

			pool = append(pool, items)

		case 2:
			m := map[string]any{}
			for k := range int(arg%5) + 1 {
				m[name(arg+byte(k))] = pool[(int(arg)*7+k)%len(pool)]
			}

			pool = append(pool, m)

		case 3:
			v := pick(arg)
			pool = append(pool, &v)

		case 4:
			// An element of a slice built before now refers to a value of
			// the pool, which may be the slice itself.
			for _, v := range slices.Backward(pool) {
				if s, ok := v.([]any); ok && len(s) > 0 {
					s[int(arg)%len(s)] = pick(arg / 3)

					break
				}
			}

		case 5:
			r := &record{Name: name(arg), Value: pick(arg / 2)}

			r.Next = r
			if arg%2 == 0 {
				r.Next = nil
			}

			pool = append(pool, *r, r)

		case 6:
			pool = append(pool, []record{{Name: name(arg), Value: pick(arg / 5)}}, time.Duration(arg)*time.Second)
		}
	}

	return pool[len(pool)-1]
}

func FuzzInspect(f *testing.F) {
	f.Add([]byte{0, 5, 'a', '\a', '\r', 0x1b, '[', 1, 1, 3, 3, 4, 4}, 40)
	f.Add([]byte{1, 2, 1, 3, 4, 7, 2, 3, 5, 1, 3, 4, 6, 9}, 1)
	f.Add([]byte{0, 3, 0xc2, 0x9b, 'x', 2, 4, 3, 1, 4, 0, 5, 2}, 0)
	f.Add([]byte{6, 6, 5, 5, 1, 4, 1, 4, 1, 4, 4, 1, 4, 2}, 120)

	f.Fuzz(func(t *testing.T, data []byte, width int) {
		if len(data) > 512 {
			return
		}

		width = min(max(width, 0), 200)
		v := fuzzValue(data)

		canvases := map[string]Canvas{
			"plain": Canvas{}.WithWidth(width),
			"ascii": New(io.Discard).WithGlyphs(GlyphsASCII()).WithColorLevel(color.LevelNone).WithWidth(width).Canvas(),
			"color": New(io.Discard).WithColorLevel(color.LevelTrueColor).WithWidth(width).Canvas(),
		}

		for name, c := range canvases {
			done := make(chan string, 1)

			// View without its recover, so that a panic fails the run.
			go func() { done <- finish(c, inspection{v: v}.view(c), c.Width()) }()

			var got string

			// The deadline turns a hang into a failure instead of a fuzz
			// run that stops without saying why.
			select {
			case got = <-done:
			case <-time.After(10 * time.Second):
				t.Fatalf("%s: Inspect did not return", name)
			}

			if len(got) > 1<<20 {
				t.Fatalf("%s: Inspect wrote %d bytes; want the bounds to hold", name, len(got))
			}

			if name != "color" {
				noControls(t, name, got)
			}

			if width == 0 {
				continue
			}

			for line := range strings.SplitSeq(got, "\n") {
				if w := (layout.Ruler{}).Width(line); w > width {
					t.Fatalf("%s: a line of %d cells at width %d: %q", name, w, width, line)
				}
			}
		}
	})
}
