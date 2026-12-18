package pterm

import (
	"context"
	"errors"
	"fmt"
	"io"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"
	"unicode"

	"atomicgo.dev/color"
	"github.com/pterm/pterm/internal/vttest"
)

// regionNames are the options of most select tests.
var regionNames = []string{"eu-central-1", "eu-west-1", "us-east-1", "us-west-2", "ap-south-1"}

// cities are the hints of regionNames.
var cities = map[string]string{
	"eu-central-1": "Frankfurt", "eu-west-1": "Ireland", "us-east-1": "N. Virginia",
	"us-west-2": "Oregon", "ap-south-1": "Mumbai",
}

// city is the hint function of the region tests.
func city(r string) string { return cities[r] }

// numbered returns n options named "option 1" to "option n".
func numbered(n int) []string {
	options := make([]string, n)
	for i := range options {
		options[i] = "option " + strconv.Itoa(i+1)
	}

	return options
}

func TestSelectEndings(t *testing.T) {
	enter := []vttest.Keys{vttest.Enter}
	down := vttest.Down
	isB := func(s string) bool { return s == "b" }

	tests := []struct {
		name       string
		sel        Select[string]
		keys       []vttest.Keys
		want       string
		wantErr    error
		wantScreen string
	}{
		{"enter takes the first", NewSelect("Deploy to", []string{"staging", "production"}), enter, "staging", nil, "✓ Deploy to  staging"},
		{"down", NewSelect("Deploy to", []string{"staging", "production"}), []vttest.Keys{down, vttest.Enter}, "production", nil, "✓ Deploy to  production"},
		{"the cursor stops at the end", NewSelect("Q", []string{"a", "b"}), []vttest.Keys{down, down, down, vttest.Enter}, "b", nil, "✓ Q  b"},
		{"the cursor stops at the top", NewSelect("Q", []string{"a", "b"}), []vttest.Keys{vttest.Up, vttest.Enter}, "a", nil, "✓ Q  a"},
		{"default", NewSelect("Q", []string{"a", "b", "c"}).WithDefault("c"), enter, "c", nil, "✓ Q  c"},
		{"default not among the options", NewSelect("Q", []string{"a", "b"}).WithDefault("x"), enter, "a", nil, "✓ Q  a"},
		{"default is disabled", NewSelect("Q", []string{"a", "b", "c"}).WithDefault("b").WithOptionDisabled(isB), enter, "a", nil, "✓ Q  a"},
		{"disabled is skipped", NewSelect("Q", []string{"a", "b", "c"}).WithOptionDisabled(isB), []vttest.Keys{down, vttest.Enter}, "c", nil, "✓ Q  c"},
		{"first is disabled", NewSelect("Q", []string{"b", "a"}).WithOptionDisabled(isB), enter, "a", nil, "✓ Q  a"},
		{"filter", NewSelect("Q", regionNames), keys(typed("west"), enter), "eu-west-1", nil, "✓ Q  eu-west-1"},
		{"filter puts the best match first", NewSelect("Q", regionNames), keys(typed("us"), enter), "us-east-1", nil, "✓ Q  us-east-1"},
		{"filter and move", NewSelect("Q", regionNames), keys(typed("us"), []vttest.Keys{down, vttest.Enter}), "us-west-2", nil, "✓ Q  us-west-2"},
		{"pasted filter", NewSelect("Q", regionNames), []vttest.Keys{vttest.Paste("south"), vttest.Enter}, "ap-south-1", nil, "✓ Q  ap-south-1"},
		{"no match takes no enter", NewSelect("Q", regionNames), keys(typed("xyz"), enter, []vttest.Keys{vttest.Ctrl('u'), vttest.Enter}), "eu-central-1", nil, "✓ Q  eu-central-1"},
		{"esc clears the filter first", NewSelect("Q", regionNames).WithDefault("us-west-2"), keys(typed("xyz"), []vttest.Keys{escKey, vttest.Enter}), "us-west-2", nil, "✓ Q  us-west-2"},
		{"esc", NewSelect("Q", regionNames).WithDefault("us-west-2"), []vttest.Keys{escKey}, "us-west-2", ErrCanceled, "▲ Q  canceled"},
		{"esc twice with a filter", NewSelect("Q", regionNames), keys(typed("us"), []vttest.Keys{escKey, escKey}), "", ErrCanceled, "▲ Q  canceled"},
		{"ctrl+c", NewSelect("Q", regionNames), []vttest.Keys{vttest.CtrlC}, "", ErrInterrupted, "▲ Q  canceled"},
		{"input closed", NewSelect("Q", regionNames), nil, "", ErrInputClosed, ""},
		{"typing while the filter is off", NewSelect("Q", regionNames).WithFilter(false), keys(typed("us"), enter), "eu-central-1", nil, "✓ Q  eu-central-1"},
		{"bound characters move", NewSelect("Q", regionNames).WithKeyMap(NewKeyMap().WithBinding(ActionDown, "down", "j")), keys(typed("jj"), enter), "us-east-1", nil, "✓ Q  us-east-1"},
		{"page down", NewSelect("Q", numbered(20)).WithMaxRows(5), []vttest.Keys{vttest.PageDown, vttest.Enter}, "option 6", nil, "✓ Q  option 6"},
		{"page up", NewSelect("Q", numbered(20)).WithMaxRows(5).WithDefault("option 20"), []vttest.Keys{vttest.PageUp, vttest.Enter}, "option 15", nil, "✓ Q  option 15"},
		{"page down over disabled", NewSelect("Q", numbered(10)).WithMaxRows(3).WithOptionDisabled(func(s string) bool { return s == "option 4" }), []vttest.Keys{vttest.PageDown, vttest.Enter}, "option 5", nil, "✓ Q  option 5"},
		{"page up over disabled", NewSelect("Q", numbered(10)).WithMaxRows(3).WithDefault("option 8").WithOptionDisabled(func(s string) bool { return s == "option 6" }), []vttest.Keys{vttest.PageUp, vttest.Enter}, "option 4", nil, "✓ Q  option 4"},
		{"control characters in a label", NewSelect("Q", []string{"a\x1b[2Jb"}), enter, "a\x1b[2Jb", nil, "✓ Q  a^[[2Jb"},
		{"styled label", NewSelect("Q", []string{"\x1b[31mred\x1b[0m"}), enter, "\x1b[31mred\x1b[0m", nil, "✓ Q  red"},
		{"wide characters", NewSelect("Q", []string{"東京", "日本語"}), keys(typed("日"), enter), "日本語", nil, "✓ Q  日本語"},
		{"filter text", NewSelect("Q", regionNames).WithOptionFilterText(city), keys(typed("oregon"), enter), "us-west-2", nil, "✓ Q  us-west-2"},
		{"ctrl+d submits", NewSelect("Q", regionNames), []vttest.Keys{vttest.CtrlD}, "eu-central-1", nil, "✓ Q  eu-central-1"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				got := scripted(t, tt.keys, func(out *Output) {
					answer, err := tt.sel.WithOutput(out).Show()
					if answer != tt.want || !errors.Is(err, tt.wantErr) {
						t.Errorf("Show after %q = %q, %v; want %q, %v", tt.keys, answer, err, tt.want, tt.wantErr)
					}
				})

				if got != tt.wantScreen {
					t.Errorf("screen after %q:\n%s\nwant:\n%s", tt.keys, got, tt.wantScreen)
				}
			})
		})
	}
}

func TestSelectStructs(t *testing.T) {
	type region struct {
		ID, City string
		Clusters int
	}

	options := []region{{"eu-central-1", "Frankfurt", 3}, {"eu-west-1", "Ireland", 1}}

	synctest.Test(t, func(t *testing.T) {
		got := scripted(t, []vttest.Keys{vttest.Down, vttest.Enter}, func(out *Output) {
			r, err := NewSelect("Which region?", options).
				WithOptionLabel(func(r region) string { return r.ID }).
				WithOptionHint(func(r region) string { return r.City }).
				WithDefault(region{"nowhere", "", 0}).
				WithOutput(out).Show()
			if r != options[1] || err != nil {
				t.Errorf("Show = %+v, %v; want %+v, nil", r, err, options[1])
			}
		})

		if want := "✓ Which region?  eu-west-1"; got != want {
			t.Errorf("screen:\n%s\nwant:\n%s", got, want)
		}
	})
}

func TestSelectInterfaceOptions(t *testing.T) {
	// A slice in an any cannot be compared; it equals nothing and does not
	// panic.
	options := []any{[]int{1}, "x", map[string]int{}}

	tests := []struct {
		name string
		def  any
		want string
	}{
		{"slice default", []int{1}, "[1]"},
		{"string default", "x", "x"},
		{"map default", map[string]int{}, "[1]"},
	}

	for _, tt := range tests {
		synctest.Test(t, func(t *testing.T) {
			scripted(t, []vttest.Keys{vttest.Enter}, func(out *Output) {
				answer, err := NewSelect("Q", options).WithDefault(tt.def).WithOutput(out).Show()
				if got := fmt.Sprint(answer); got != tt.want || err != nil {
					t.Errorf("%s: Show = %s, %v; want %s, nil", tt.name, got, err, tt.want)
				}
			})
		})
	}

	var buf strings.Builder

	got, err := NewMultiSelect("Q", options).WithDefault([]any{[]int{1}, "x", "x"}).WithOutput(pinned(&buf)).Show()
	if fmt.Sprint(got) != "[x]" || err != nil {
		t.Errorf("static MultiSelect with slices in the default = %v, %v; want [x], nil", got, err)
	}
}

func TestSafe(t *testing.T) {
	type plain struct{ A, B string }
	type holder struct{ V any }

	tests := []struct {
		name string
		ok   bool
	}{
		{"plain struct", safe(plain{"a", "b"})},
		{"string in an interface", safe[any]("x")},
		{"struct that holds a string", safe(holder{"x"})},
		{"array that holds a number", safe([2]any{1, 2})},
		{"slice in an interface", !safe[any]([]int{1})},
		{"struct that holds a map", !safe(holder{map[string]int{}})},
		{"array that holds a func", !safe([1]any{func() {}})},
	}

	for _, tt := range tests {
		if !tt.ok {
			t.Errorf("safe of a %s is wrong", tt.name)
		}
	}
}

func TestUnderlineStyledLabel(t *testing.T) {
	c := pinned(io.Discard).WithColorLevel(color.LevelTrueColor).Canvas()
	label := "\x1b[31mab\x1b[0mc"

	got := underline(c, label, []int{1, 2})
	if want := "\x1b[31ma" + c.SprintStyle(Style{underline: true}, "b") + "\x1b[0m" + c.SprintStyle(Style{underline: true}, "c"); got != want {
		t.Errorf("underline(%q, [1 2]) = %q; want %q", label, got, want)
	}
}

func TestSelectDuplicates(t *testing.T) {
	var buf strings.Builder

	got, err := NewMultiSelect("Q", []string{"a", "b", "a"}).
		WithOptionLabel(func(s string) string { return s + "!" }).
		WithDefault([]string{"a"}).
		WithOutput(pinned(&buf)).Show()
	if len(got) != 1 || err != nil || buf.String() != "✓ Q  a!  default\n" {
		t.Errorf("duplicate option in the default: Show = %q, %v, printed %q; want [a] once", got, err, buf.String())
	}

	c := choices[string]{options: []string{"a", "b", "a"}}
	if i := c.index(c.source(Canvas{}), "a"); i != 0 {
		t.Errorf("index of a duplicate = %d; want the first, 0", i)
	}
}

func TestSelectOpen(t *testing.T) {
	tests := []struct {
		name    string
		sel     Select[string]
		keys    []vttest.Keys
		want    string
		wantCur string
	}{
		{
			"hints", NewSelect("Which region?", regionNames).WithOptionHint(city), nil,
			"? Which region?  type to filter\n" +
				"  ❯ eu-central-1   Frankfurt\n" +
				"    eu-west-1      Ireland\n" +
				"    us-east-1      N. Virginia\n" +
				"    us-west-2      Oregon\n" +
				"    ap-south-1     Mumbai\n" +
				"\n" +
				"  ↑↓ move · enter select · esc cancel",
			"17,0",
		},
		{
			"filtered", NewSelect("Which region?", regionNames).WithOptionHint(city), typed("us"),
			"? Which region?  us  3 of 5\n" +
				"  ❯ us-east-1   N. Virginia\n" +
				"    us-west-2   Oregon\n" +
				"    eu-west-1   Ireland\n" +
				"\n" +
				"  ↑↓ move · enter select · esc clear",
			"19,0",
		},
		{
			"no match", NewSelect("Q", regionNames), typed("xyz"),
			"? Q  xyz  0 of 5\n" +
				"  No match for \"xyz\"\n" +
				"\n" +
				"  ↑↓ move · enter select · esc clear",
			"8,0",
		},
		{
			"no match quotes the query as typed", NewSelect("Q", regionNames), typed(`a"b\`),
			"? Q  a\"b\\  0 of 5\n" +
				"  No match for \"a\"b\\\"\n" +
				"\n" +
				"  ↑↓ move · enter select · esc clear",
			"9,0",
		},
		{
			"filter off", NewSelect("Q", []string{"a", "b"}).WithFilter(false), typed("x"),
			"? Q\n  ❯ a\n    b\n\n  ↑↓ move · enter select · esc cancel",
			"hidden",
		},
		{
			"placeholder", NewSelect("Q", []string{"a"}).WithPlaceholder("search \x1b[2Jregions"), nil,
			"? Q  search regions\n  ❯ a\n\n  ↑↓ move · enter select · esc cancel",
			"5,0",
		},
		{
			"detail and disabled", NewSelect("Q", []string{"api", "web", "worker"}).
				WithOptionHint(func(s string) string {
					if s == "web" {
						return "under maintenance"
					}

					return "service"
				}).
				WithOptionDetail(func(s string) string { return strconv.Itoa(len(s)*100) + " MB" }).
				WithOptionDisabled(func(s string) bool { return s == "web" }).
				WithDefault("worker"),
			nil,
			"? Q  type to filter\n" +
				"    api      service             300 MB\n" +
				"    web      under maintenance   300 MB\n" +
				"  ❯ worker   service             600 MB\n" +
				"\n" +
				"  ↑↓ move · enter select · esc cancel",
			"5,0",
		},
		{
			"scrolled", NewSelect("Q", numbered(10)).WithMaxRows(3), []vttest.Keys{vttest.Down, vttest.Down, vttest.Down, vttest.Down},
			"? Q  type to filter\n" +
				"    … 2 more\n" +
				"    option 3\n" +
				"    option 4\n" +
				"  ❯ option 5\n" +
				"    … 5 more\n" +
				"\n" +
				"  ↑↓ move · enter select · esc cancel",
			"5,0",
		},
		{
			"own keys in the hints", NewSelect("Q", []string{"a"}).WithKeyMap(NewKeyMap().
				WithBinding(ActionUp, "k").WithBinding(ActionDown, "j").WithBinding(ActionCancel, "q").WithBinding(ActionSubmit)),
			nil,
			"? Q  type to filter\n  ❯ a\n\n  k j move · q cancel",
			"5,0",
		},
		{
			"control characters in the filter", NewSelect("Q", []string{"a"}), []vttest.Keys{vttest.Paste("\x1b[2J")},
			"? Q  ^[[2J  0 of 1\n  No match for \"^[[2J\"\n\n  ↑↓ move · enter select · esc clear",
			"10,0",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				out, vt := promptOutput(t, 40, 12)

				go func() {
					_, _ = tt.sel.WithOutput(out).Show() // ends with the input
				}()

				synctest.Wait()
				vt.Send(tt.keys...)

				if got := frame(vt); got != tt.want {
					t.Errorf("open prompt:\n%s\nwant:\n%s", got, tt.want)
				}

				cur := vt.Cursor()

				gotCur := "hidden"
				if cur.Visible {
					gotCur = strconv.Itoa(cur.X) + "," + strconv.Itoa(cur.Y)
				}

				if gotCur != tt.wantCur {
					t.Errorf("cursor = %s; want %s", gotCur, tt.wantCur)
				}

				vt.CloseInput()
				synctest.Wait()
			})
		})
	}
}

func TestSelectStyle(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		out, vt := promptOutput(t, 40, 8)
		out = out.WithColorLevel(color.LevelTrueColor)

		go func() {
			_, _ = NewSelect("Q", []string{"us-east-1", "us-west-2"}).WithOptionHint(city).WithOutput(out).Show() // ends with the input
		}()

		synctest.Wait()
		vt.Send(typed("us")...)
		frame(vt)

		lines := strings.Split(vt.StyledScreen(), "\n")

		want := []string{
			"‹fg=#9891f8 bold›?‹› ‹bold›Q‹›  ‹fg=#23cec5 bold›us‹›  ‹fg=#93959a›2‹› ‹fg=#93959a›of‹› ‹fg=#93959a›2‹›",
			"  ‹fg=#9891f8 bold›❯‹› ‹fg=#9891f8 bold underline›us‹fg=#9891f8 bold›-east-1‹›   ‹fg=#93959a›N.‹› ‹fg=#93959a›Virginia‹›",
			"    ‹underline›us‹›-west-2   ‹fg=#93959a›Oregon‹›",
		}

		for i, w := range want {
			if lines[i] != w {
				t.Errorf("line %d:\n%s\nwant:\n%s", i, lines[i], w)
			}
		}

		vt.CloseInput()
		synctest.Wait()
	})
}

func TestSelectStatic(t *testing.T) {
	tests := []struct {
		name    string
		sel     Select[string]
		want    string
		wantErr string
		print   string
	}{
		{"default", NewSelect("Deploy to", []string{"staging", "production"}).WithDefault("production"), "production", "<nil>", "✓ Deploy to  production  default\n"},
		{"no default", NewSelect("Deploy to", []string{"staging"}), "", `pterm: not interactive: "Deploy to" has no default answer, set one with WithDefault`, ""},
		{"default not among the options", NewSelect("Deploy to", []string{"staging"}).WithDefault("qa"), "", `pterm: not interactive: the default of "Deploy to" is not among the options that can be picked`, ""},
		{"default is disabled", NewSelect("Deploy to", []string{"staging", "qa"}).WithDefault("qa").WithOptionDisabled(func(s string) bool { return s == "qa" }), "", `pterm: not interactive: the default of "Deploy to" is not among the options that can be picked`, ""},
		{"no options", NewSelect[string]("Deploy to", nil).WithDefault("qa"), "", "pterm: select has no options", ""},
		{"every option disabled", NewSelect("Q", []string{"a"}).WithOptionDisabled(func(string) bool { return true }), "", "pterm: select has no options", ""},
		{"zero", Select[string]{}, "", "pterm: select has no options", ""},
		{"unknown key", NewSelect("Q", []string{"a"}).WithKeyMap(NewKeyMap().WithBinding(ActionUp, "Up")), "", `pterm: unknown key "Up" in key map`, ""},
	}

	for _, tt := range tests {
		var buf strings.Builder

		got, err := tt.sel.WithOutput(pinned(&buf)).Show()
		if got != tt.want || errText(err) != tt.wantErr || buf.String() != tt.print {
			t.Errorf("%s: Show = %q, %s, printed %q; want %q, %s, %q", tt.name, got, errText(err), buf.String(), tt.want, tt.wantErr, tt.print)
		}
	}

	snapshot(t, "TestSelectStatic", func(out *Output) {
		_, _ = NewSelect("Which region?", regionNames).WithDefault("eu-west-1").WithOutput(out).Show() // the default is the answer
	})
}

func TestSelectNoOptionsInteractive(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		got := scripted(t, nil, func(out *Output) {
			if _, err := NewSelect[string]("Q", nil).WithOutput(out).Show(); !errors.Is(err, ErrNoOptions) {
				t.Errorf("Select without options = %v; want %v", err, ErrNoOptions)
			}

			if _, err := NewMultiSelect[string]("Q", nil).WithOutput(out).Show(); !errors.Is(err, ErrNoOptions) {
				t.Errorf("MultiSelect without options = %v; want %v", err, ErrNoOptions)
			}
		})

		if got != "" {
			t.Errorf("a select without options printed %q; want nothing", got)
		}
	})
}

func TestSelectManyOptions(t *testing.T) {
	options := numbered(100_000)
	labels := 0

	synctest.Test(t, func(t *testing.T) {
		out, vt := promptOutput(t, 40, 12)

		answer := make(chan string)

		go func() {
			got, _ := NewSelect("Q", options).
				WithOptionLabel(func(s string) string { labels++; return s }).
				WithOutput(out).Show()
			answer <- got
		}()

		if got := frame(vt); !strings.Contains(got, "… 99,993 more") {
			t.Errorf("100,000 options:\n%s\nwant the scroll marker", got)
		}

		if labels > 100 {
			t.Errorf("opening called the label function %d times; want only for the options shown", labels)
		}

		vt.Send(typed("99999")...)

		if got := frame(vt); !strings.HasPrefix(got, "? Q  99999  1 of 100,000\n  ❯ option 99999") {
			t.Errorf("filtered:\n%s\nwant option 99999 first", got)
		}

		vt.Send(vttest.Enter)

		if got := <-answer; got != "option 99999" {
			t.Errorf("answer = %q; want option 99999", got)
		}
	})
}

func TestSelectNarrow(t *testing.T) {
	for cols := 1; cols <= 16; cols++ {
		synctest.Test(t, func(t *testing.T) {
			out, vt := promptOutput(t, cols, 12)

			go func() {
				_, _ = NewMultiSelect("Which caches should be cleaned?", []string{"日本語のキャッシュ", "\x1b[31mgo build\x1b[0m"}).
					WithOptionHint(func(string) string { return "a long hint" }).
					WithOptionDetail(func(string) string { return "1.2 GB" }).
					WithFilter(true).
					WithOutput(out).Show() // ends with the input
			}()

			synctest.Wait()
			vt.Send(typed("go")...)

			for line := range strings.SplitSeq(frame(vt), "\n") {
				if w := out.Canvas().Cells(line); w > cols {
					t.Errorf("%d columns: line %q is %d wide", cols, line, w)
				}
			}

			if cur := vt.Cursor(); cur.X >= cols {
				t.Errorf("%d columns: cursor at %v", cols, cur)
			}

			vt.CloseInput()
			synctest.Wait()
		})
	}
}

func TestSelectWideOptions(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		out, vt := promptOutput(t, 30, 8)

		go func() {
			_, _ = NewSelect("Q", []string{"a-very-long-option-label-that-does-not-fit", "short"}).
				WithOptionHint(func(string) string { return "hint" }).
				WithOptionDetail(func(string) string { return "9 MB" }).
				WithOutput(out).Show() // ends with the input
		}()

		// The long label is cut before hint and detail go.
		want := "? Q  type to filter\n" +
			"  ❯ a-very-long…   hint   9 MB\n" +
			"    short          hint   9 MB\n" +
			"\n" +
			"  ↑↓ move · enter select"

		if got := frame(vt); got != want {
			t.Errorf("options wider than the terminal:\n%s\nwant:\n%s", got, want)
		}

		vt.CloseInput()
		synctest.Wait()
	})
}

// On a short terminal the head stays, then the row of the cursor, then a
// scroll marker, then more options; the key hints come last.
func TestSelectShortTerminal(t *testing.T) {
	tests := []struct {
		name string
		rows int
		keys []vttest.Keys
		want string
	}{
		{"hints", 12, nil, "? Q  type to filter\n  ❯ option 1\n    option 2\n    option 3\n    option 4\n    option 5\n    option 6\n    option 7\n    … 3 more\n\n  ↑↓ move · enter select · esc cancel"},
		{"one row short of the hints", 11, nil, "? Q  type to filter\n  ❯ option 1\n    option 2\n    option 3\n    option 4\n    option 5\n    option 6\n    option 7\n    … 3 more"},
		{"fewer options", 6, nil, "? Q  type to filter\n  ❯ option 1\n    option 2\n    option 3\n    option 4\n    … 6 more"},
		{"three rows at the top", 3, nil, "? Q  type to filter\n  ❯ option 1\n    … 9 more"},
		{"three rows in the middle", 3, []vttest.Keys{vttest.Down, vttest.Down, vttest.Down}, "? Q  type to filter\n  ❯ option 4\n    … 6 more"},
		{"three rows at the end", 3, slices.Repeat([]vttest.Keys{vttest.Down}, 9), "? Q  type to filter\n    … 9 more\n  ❯ option 10"},
		{"two rows", 2, []vttest.Keys{vttest.Down}, "? Q  type to filter\n  ❯ option 2"},
		{"one row", 1, []vttest.Keys{vttest.Down}, "? Q  type to filter"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				out, vt := promptOutput(t, 40, tt.rows)

				go func() {
					_, _ = NewSelect("Q", numbered(10)).WithOutput(out).Show() // ends with the input
				}()

				synctest.Wait()
				vt.Send(tt.keys...)

				if got := frame(vt); got != tt.want {
					t.Errorf("%d rows after %q:\n%s\nwant:\n%s", tt.rows, tt.keys, got, tt.want)
				}

				if c := vt.Cursor(); c.Y != 0 {
					t.Errorf("%d rows after %q: cursor at %v; want it in the head line", tt.rows, tt.keys, c)
				}

				vt.CloseInput()
				synctest.Wait()
			})
		})
	}
}

func TestSelectResize(t *testing.T) {
	steps := []struct {
		cols, rows int
		want       string
		cursor     string
	}{
		{40, 3, "? Which region?  type to filter\n  ❯ option 14\n    … 6 more", "17,0 visible"},
		{40, 12, "? Which region?  type to filter\n    … 12 more\n  ❯ option 13\n    option 14\n    option 15\n    option 16\n    option 17\n    option 18\n    option 19\n    … 1 more\n\n  ↑↓ move · enter select · esc cancel", "17,0 visible"},
		{40, 2, "? Which region?  type to filter\n  ❯ option 12", "17,0 visible"},
		{40, 5, "? Which region?  type to filter\n    … 10 more\n  ❯ option 11\n    option 12\n    … 8 more", "17,0 visible"},
		{40, 1, "? Which region?  type to filter", "17,0 visible"},
		{40, 12, "? Which region?  type to filter\n    … 8 more\n  ❯ option 9\n    option 10\n    option 11\n    option 12\n    option 13\n    option 14\n    option 15\n    … 5 more\n\n  ↑↓ move · enter select · esc cancel", "17,0 visible"},
	}

	synctest.Test(t, func(t *testing.T) {
		out, vt := promptOutput(t, 40, 12)

		go func() {
			_, _ = NewSelect("Which region?", numbered(20)).WithOutput(out).Show() // ends with the input
		}()

		frame(vt)
		vt.Send(vttest.PageDown, vttest.PageDown)
		frame(vt)

		for _, step := range steps {
			vt.Resize(step.cols, step.rows)
			vt.Send(vttest.Up)

			if got := frame(vt); got != step.want {
				t.Errorf("after the resize to %dx%d and up:\n%s\nwant:\n%s", step.cols, step.rows, got, step.want)
			}

			if got := vt.Cursor().String(); got != step.cursor {
				t.Errorf("cursor after the resize to %dx%d = %s; want %s", step.cols, step.rows, got, step.cursor)
			}
		}

		vt.CloseInput()
		synctest.Wait()
	})
}

func TestSelectEndingsLeaveNoGoroutine(t *testing.T) {
	// synctest.Test fails for a goroutine of the bubble that outlives it.
	for _, keys := range [][]vttest.Keys{{vttest.Enter}, {escKey}, {vttest.CtrlC}, nil} {
		synctest.Test(t, func(t *testing.T) {
			scripted(t, keys, func(out *Output) {
				_, _ = NewSelect("Q", regionNames).WithOutput(out).Show()                       // every ending is fine here
				_, _ = NewMultiSelect("Q", regionNames).WithFilter(true).WithOutput(out).Show() // every ending is fine here
			})
		})
	}
}

func TestSelectContext(t *testing.T) {
	tests := []struct {
		name       string
		ctx        func() (context.Context, context.CancelFunc)
		wantErr    error
		wantScreen string
	}{
		{"timeout", func() (context.Context, context.CancelFunc) {
			return context.WithTimeout(context.Background(), 30*time.Second)
		}, context.DeadlineExceeded, "▲ Q  timed out\n▲ Q  timed out"},
		{"canceled", func() (context.Context, context.CancelFunc) {
			ctx, cancel := context.WithCancel(context.Background())
			cancel()

			return ctx, cancel
		}, context.Canceled, "▲ Q  canceled\n▲ Q  canceled"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				out, vt := promptOutput(t, 40, 12)

				ctx, cancel := tt.ctx()
				defer cancel()

				got, err := NewSelect("Q", regionNames).WithDefault("us-east-1").WithOutput(out).ShowContext(ctx)
				if got != "us-east-1" || !errors.Is(err, tt.wantErr) {
					t.Errorf("Select.ShowContext = %q, %v; want the default, %v", got, err, tt.wantErr)
				}

				picked, err := NewMultiSelect("Q", regionNames).WithDefault(regionNames[:1]).WithOutput(out).ShowContext(ctx)
				if len(picked) != 1 || !errors.Is(err, tt.wantErr) {
					t.Errorf("MultiSelect.ShowContext = %q, %v; want the default, %v", picked, err, tt.wantErr)
				}

				if got := strings.TrimRight(vt.Screen(), "\n"); got != tt.wantScreen {
					t.Errorf("screen:\n%s\nwant:\n%s", got, tt.wantScreen)
				}
			})
		})
	}
}

// FuzzSelectView fills an open select with arbitrary labels and a filter
// and checks that no line is wider than the terminal.
func FuzzSelectView(f *testing.F) {
	f.Add("Which region?", "eu-central-1", "Frankfurt", "us", uint8(40), uint8(10), true)
	f.Add("日本語の質問", "👩‍👩‍👧\x1b[2J\u0301", "\x1b[31mred\x1b[0m", "👩", uint8(7), uint8(3), false)
	f.Add("", "\t\r\n", "", "\x00", uint8(1), uint8(1), true)
	f.Add("Q", "a\x1b]8;;x\x07b", "\u009b2J", "", uint8(20), uint8(2), true)

	// sgr is a style sequence, the only escape a view may hold.
	sgr := regexp.MustCompile("\x1b\\[[0-9;:]*m")

	f.Fuzz(func(t *testing.T, question, label, hint, query string, cols, rows uint8, multi bool) {
		var buf strings.Builder

		out := pinned(&buf)
		s := session{t: out.target(streamOut)}
		c := s.t.canvas()

		ch := choices[string]{
			options: []string{label, hint, label + hint},
			hint:    func(string) string { return hint },
			detail:  func(string) string { return query },
		}

		m := newMenu(s, ch.source(c), c.lk().cleanLine(question), -1)
		m.multi, m.filtering, m.maxRows = multi, true, 2
		m.ticked = []bool{true, false, true}
		m.placeholder = defaultPlaceholder
		m.query.Insert(query)
		m.refilter()

		width, height := max(int(cols), 1), max(int(rows)%16, 1)
		view := m.View(screenSize(width, height))
		room := max(width-c.Cells(view.Mark), 1)

		for line := range strings.SplitSeq(view.Text, "\n") {
			if w := c.Cells(line); w > room {
				t.Fatalf("label %q, query %q: line %q is %d cells in %d columns", label, query, line, w, room)
			}

			if bare := sgr.ReplaceAllString(line, ""); strings.ContainsFunc(bare, unicode.IsControl) {
				t.Fatalf("label %q, hint %q, query %q: line %q holds a control character other than a style", label, hint, query, line)
			}
		}

		if n := strings.Count(view.Text, "\n") + 1; n > height {
			t.Fatalf("label %q, query %q: %d lines on %d rows:\n%s", label, query, n, height, view.Text)
		}

		if cur := view.Cursor; cur != nil && (cur.Line != 0 || cur.Col > room) {
			t.Fatalf("question %q, query %q: cursor at %+v; want it in the head line of %d cells", question, query, *cur, room)
		}
	})
}

// A callbackCase is a prompt whose label, hint, detail or validate
// function calls hook, and the keys that make it call that function after
// the prompt opened.
type callbackCase struct {
	name string
	keys []vttest.Keys
	show func(out *Output, hook func()) error
}

// selectCallbacks are the callback cases of a Select.
var selectCallbacks = []callbackCase{
	{"label while filtering", typed("9"), func(out *Output, hook func()) error {
		_, err := NewSelect("Q", numbered(20)).WithOptionLabel(func(s string) string { hook(); return s }).WithOutput(out).Show()
		return err
	}},
	{"label while scrolling", []vttest.Keys{vttest.PageDown, vttest.PageDown}, func(out *Output, hook func()) error {
		_, err := NewSelect("Q", numbered(40)).WithOptionLabel(func(s string) string { hook(); return s }).WithOutput(out).Show()
		return err
	}},
	{"hint while scrolling", []vttest.Keys{vttest.PageDown, vttest.PageDown}, func(out *Output, hook func()) error {
		_, err := NewSelect("Q", numbered(40)).WithOptionHint(func(string) string { hook(); return "x" }).WithOutput(out).Show()
		return err
	}},
	{"detail while scrolling", []vttest.Keys{vttest.PageDown, vttest.PageDown}, func(out *Output, hook func()) error {
		_, err := NewSelect("Q", numbered(40)).WithOptionDetail(func(string) string { hook(); return "x" }).WithOutput(out).Show()
		return err
	}},
}

// testBlockingCallback checks that a callback of the caller that blocks
// keeps neither Ctrl+C nor the end of the prompt waiting.
func testBlockingCallback(t *testing.T, cases []callbackCase) {
	t.Helper()

	for _, tt := range cases {
		t.Run(tt.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				out, vt := promptOutput(t, 40, 12)

				var armed atomic.Bool

				gate, entered := make(chan struct{}), make(chan struct{}, 1)
				hook := func() {
					if armed.Load() {
						select {
						case entered <- struct{}{}:
						default:
						}

						<-gate
					}
				}

				done := make(chan error, 1)

				go func() { done <- tt.show(out, hook) }()

				frame(vt)
				armed.Store(true)
				vt.Send(tt.keys...)
				<-entered

				vt.Send(vttest.CtrlC)

				if err := <-done; !errors.Is(err, ErrInterrupted) {
					t.Errorf("Show after Ctrl+C = %v; want %v", err, ErrInterrupted)
				}

				if got, want := frame(vt), "▲ Q  canceled"; got != want {
					t.Errorf("screen after Ctrl+C:\n%s\nwant:\n%s", got, want)
				}

				if c := vt.Cursor(); !c.Visible {
					t.Errorf("cursor after Ctrl+C = %v; want it visible", c)
				}

				close(gate)
				synctest.Wait()
			})
		})
	}
}

// testPanickingCallback checks that a panic in a callback of the caller
// closes the prompt with the terminal restored and goes on in the
// goroutine that called Show.
func testPanickingCallback(t *testing.T, cases []callbackCase) {
	t.Helper()

	for _, tt := range cases {
		t.Run(tt.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				out, vt := promptOutput(t, 40, 12)

				var armed atomic.Bool

				hook := func() {
					if armed.Load() {
						panic("callback failed")
					}
				}

				recovered := make(chan any, 1)

				go func() {
					defer func() { recovered <- recover() }()

					_ = tt.show(out, hook) // the panic ends Show
				}()

				frame(vt)
				armed.Store(true)
				vt.Send(tt.keys...)

				if got := <-recovered; got != "callback failed" {
					t.Errorf("Show recovered %v; want the panic of the callback", got)
				}

				if got := frame(vt); !strings.HasPrefix(got, "? Q") {
					t.Errorf("screen after the panic:\n%s\nwant the last frame of the prompt", got)
				}

				if c := vt.Cursor(); !c.Visible {
					t.Errorf("cursor after the panic = %v; want it visible", c)
				}
			})
		})
	}
}

func TestSelectBlockingCallback(t *testing.T) {
	testBlockingCallback(t, selectCallbacks)
}

func TestSelectPanickingCallback(t *testing.T) {
	testPanickingCallback(t, selectCallbacks)
}

// plainHostile is caller text with controls but no escape sequence, which
// takes another way through the cleaning than promptHostile.
const plainHostile = "a\a\rb\tc\nd\u009be"

// Caller text that would act on a terminal reaches it in a visible form
// only, through every text input of the prompt and on both outputs.
func TestSelectCleansCallerText(t *testing.T) {
	for _, h := range []string{promptHostile, plainHostile} {
		hint := func(string) string { return "hint" + h }
		detail := func(string) string { return "detail" + h }

		synctest.Test(t, func(t *testing.T) {
			out, vt := promptOutput(t, 120, 12)
			done := make(chan struct{})

			go func() {
				defer close(done)

				_, _ = NewSelect("Q"+h, []string{"x" + h, "y" + h}).
					WithOptionHint(hint).WithOptionDetail(detail).WithPlaceholder("ph" + h).
					WithOutput(out).Show() // the answer does not matter
			}()

			frame(vt)
			vt.Send(vttest.Down)
			frame(vt)
			vt.Send(vttest.Enter)
			<-done

			checkClean(t, fmt.Sprintf("Select with %q", h), vt.Output())

			if got := frame(vt); strings.Count(got, "\n") != 0 {
				t.Errorf("answered line of a Select with %q:\n%s\nwant one line", h, got)
			}
		})

		var buf strings.Builder

		_, _ = NewSelect("Q"+h, []string{"x" + h}).WithDefault("x" + h).WithOutput(pinned(&buf)).Show() // the default answers
		checkClean(t, fmt.Sprintf("static Select with %q", h), buf.String())

		if got := strings.Count(buf.String(), "\n"); got != 1 {
			t.Errorf("static Select with %q printed %q; want one line", h, buf.String())
		}

		// The controls show as what they are.
		if visible := "xa^G^Mb^Ic^Jd^[[e"; h == plainHostile && !strings.Contains(buf.String(), visible) {
			t.Errorf("static Select with %q printed %q; want the label as %q", h, buf.String(), visible)
		}
	}
}

// A rowStyleCase is an open prompt and the styled rows it shows under
// the head after keys.
type rowStyleCase struct {
	name string
	show func(out *Output)
	keys []vttest.Keys
	want []string
}

// testRowStyles checks the styled rows of each case at true color.
func testRowStyles(t *testing.T, cases []rowStyleCase) {
	t.Helper()

	for _, tt := range cases {
		t.Run(tt.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				out, vt := promptOutput(t, 40, 8)

				go tt.show(out.WithColorLevel(color.LevelTrueColor))

				synctest.Wait()
				vt.Send(tt.keys...)
				frame(vt)

				lines := strings.Split(vt.StyledScreen(), "\n")
				for i, w := range tt.want {
					if lines[i+1] != w {
						t.Errorf("row %d:\n%s\nwant:\n%s", i, lines[i+1], w)
					}
				}

				vt.CloseInput()
				synctest.Wait()
			})
		})
	}
}

// A disabled row is faint as a whole, styles of the caller included, and
// shows no matches; a label filtered by other text shows none either.
func TestSelectRowStyles(t *testing.T) {
	testRowStyles(t, []rowStyleCase{
		{
			"disabled", func(out *Output) {
				_, _ = NewSelect("Q", []string{"api", "\x1b[32mweb\x1b[0m"}).
					WithOptionHint(func(string) string { return "\x1b[33mh\x1b[0m" }).
					WithOptionDetail(func(string) string { return "\x1b[32m1 GB\x1b[0m" }).
					WithOptionDisabled(func(s string) bool { return s != "api" }).
					WithOutput(out).Show() // ends with the input
			},
			typed("w"),
			[]string{"    ‹fg=#93959a›web‹›   ‹fg=#93959a›h‹›   ‹fg=#93959a›1‹› ‹fg=#93959a›GB‹›"},
		},
		{
			"filter text", func(out *Output) {
				_, _ = NewSelect("Q", []string{"api", "web"}).
					WithOptionFilterText(func(s string) string { return s }).
					WithOutput(out).Show() // ends with the input
			},
			typed("w"),
			[]string{"  ‹fg=#9891f8 bold›❯‹› ‹fg=#9891f8 bold›web‹›"},
		},
	})
}

func TestOptionColumns(t *testing.T) {
	tests := []struct {
		name         string
		labels       []int
		hw, dw       int
		budget       int
		widths       []int
		hint, detail bool
	}{
		{"everything fits", []int{10, 12}, 8, 6, 60, []int{12, 8, 6}, true, true},
		{"no limit", []int{100}, 8, 6, 0, []int{100, 8, 6}, true, true},
		{"no hint and no detail", []int{10, 12}, 0, 0, 60, []int{12, 0, 0}, false, false},
		{"hint goes before the detail", []int{10, 12}, 20, 6, 30, []int{12, 0, 6}, false, true},
		{"both go", []int{20, 24}, 20, 6, 26, []int{24, 0, 0}, false, false},
		{"labels are cut when nothing else is left", []int{20, 40}, 0, 0, 30, []int{30, 0, 0}, false, false},
		// One label of 144 cells among short ones is cut; hint and detail
		// stay on every row.
		{"outlier label", []int{8, 9, 144, 7, 10, 8}, 11, 6, 76, []int{53, 11, 6}, true, true},
		{"outlier label keeps the detail", []int{8, 9, 144, 7, 10, 8}, 60, 6, 76, []int{67, 0, 6}, false, true},
		{"median label decides", []int{60, 64, 8}, 11, 6, 76, []int{64, 0, 6}, false, true},
	}

	for _, tt := range tests {
		widths, dropped := optionColumns(tt.labels, tt.hw, tt.dw, tt.budget)
		if !slices.Equal(widths, tt.widths) || dropped[0] || dropped[1] == tt.hint || dropped[2] == tt.detail {
			t.Errorf("%s: optionColumns(%v, %d, %d, %d) = %v, %v; want %v with hint %t and detail %t",
				tt.name, tt.labels, tt.hw, tt.dw, tt.budget, widths, dropped, tt.widths, tt.hint, tt.detail)
		}
	}
}
