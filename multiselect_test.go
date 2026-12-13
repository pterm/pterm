package pterm

import (
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"testing"
	"testing/synctest"

	"atomicgo.dev/color"
	"github.com/pterm/pterm/internal/vttest"
)

// caches are the options of most multi select tests.
var caches = []string{"npm", "pnpm", "go build", "docker"}

// between is a validator that wants from least to most ticked options.
func between(least, most int) func([]string) error {
	return func(picked []string) error {
		switch {
		case len(picked) < least:
			return errors.New("pick at least " + strconv.Itoa(least))
		case len(picked) > most:
			return errors.New("pick at most " + strconv.Itoa(most))
		}

		return nil
	}
}

func TestMultiSelectEndings(t *testing.T) {
	enter := []vttest.Keys{vttest.Enter}
	space, down := vttest.Space, vttest.Down
	isGo := func(s string) bool { return s == "go build" }
	allOrNone := NewKeyMap().WithBinding(ActionSelectAll, "a").WithBinding(ActionSelectNone, "a")

	// The answered line takes the 40 columns of the terminal exactly.
	fits := strings.Repeat("x", 35)

	tests := []struct {
		name       string
		sel        MultiSelect[string]
		keys       []vttest.Keys
		want       []string
		wantErr    error
		wantScreen string
	}{
		{"nothing ticked", NewMultiSelect("Clean up", caches), enter, []string{}, nil, "✓ Clean up  none"},
		{"tick", NewMultiSelect("Clean up", caches), []vttest.Keys{down, space, vttest.Enter}, []string{"pnpm"}, nil, "✓ Clean up  pnpm"},
		{"tick and untick", NewMultiSelect("Clean up", caches), []vttest.Keys{space, space, vttest.Enter}, []string{}, nil, "✓ Clean up  none"},
		{"in the order of the list", NewMultiSelect("Clean up", caches), []vttest.Keys{down, down, space, vttest.Up, vttest.Up, space, vttest.Enter}, []string{"npm", "go build"}, nil, "✓ Clean up  npm, go build"},
		{"all", NewMultiSelect("Clean up", caches), keys(typed("a"), enter), caches, nil, "✓ Clean up  npm, pnpm, go build, docker"},
		{"all and none", NewMultiSelect("Clean up", caches), keys(typed("an"), enter), []string{}, nil, "✓ Clean up  none"},
		{"all skips disabled", NewMultiSelect("Clean up", caches).WithOptionDisabled(isGo), keys(typed("a"), enter), []string{"npm", "pnpm", "docker"}, nil, "✓ Clean up  npm, pnpm, docker"},
		{"default", NewMultiSelect("Clean up", caches).WithDefault([]string{"docker", "npm"}), enter, []string{"npm", "docker"}, nil, "✓ Clean up  npm, docker"},
		{"default leaves out what is not there", NewMultiSelect("Clean up", caches).WithDefault([]string{"yarn", "pnpm"}), enter, []string{"pnpm"}, nil, "✓ Clean up  pnpm"},
		{"default leaves out disabled", NewMultiSelect("Clean up", caches).WithDefault(caches).WithOptionDisabled(isGo), enter, []string{"npm", "pnpm", "docker"}, nil, "✓ Clean up  npm, pnpm, docker"},
		{"disabled is skipped", NewMultiSelect("Q", caches).WithOptionDisabled(isGo), []vttest.Keys{down, down, space, vttest.Enter}, []string{"docker"}, nil, "✓ Q  docker"},
		{"too many labels", NewMultiSelect("Which caches should be cleaned?", numbered(8)), keys(typed("a"), enter), numbered(8), nil, "✓ Which caches should be cleaned?  8 of\n  8 selected"},
		{"esc", NewMultiSelect("Q", caches).WithDefault(caches[:1]), []vttest.Keys{space, escKey}, []string{"npm"}, ErrCanceled, "▲ Q  canceled"},
		{"ctrl+c", NewMultiSelect("Q", caches), []vttest.Keys{vttest.CtrlC}, nil, ErrInterrupted, "▲ Q  canceled"},
		{"input closed", NewMultiSelect("Q", caches), []vttest.Keys{space}, nil, ErrInputClosed, ""},
		{"at least", NewMultiSelect("Q", caches).WithValidate(between(2, 3)), []vttest.Keys{space, vttest.Enter, down, space, vttest.Enter}, []string{"npm", "pnpm"}, nil, "✓ Q  npm, pnpm"},
		{"at most", NewMultiSelect("Q", caches).WithValidate(between(0, 2)), keys(typed("a"), enter, typed("n"), enter), []string{}, nil, "✓ Q  none"},
		{"typing while the filter is off", NewMultiSelect("Q", caches), keys(typed("go"), enter), []string{}, nil, "✓ Q  none"},
		{"filter", NewMultiSelect("Q", caches).WithFilter(true), keys(typed("go"), []vttest.Keys{space, vttest.Enter}), []string{"go build"}, nil, "✓ Q  go build"},
		{"filter takes a and n as text", NewMultiSelect("Q", caches).WithFilter(true), keys(typed("np"), []vttest.Keys{space, vttest.Enter}), []string{"npm"}, nil, "✓ Q  npm"},
		{"filter keeps the ticks", NewMultiSelect("Q", caches).WithFilter(true), keys([]vttest.Keys{space}, typed("dock"), []vttest.Keys{space, vttest.Enter}), []string{"npm", "docker"}, nil, "✓ Q  npm, docker"},
		{
			"all of the matches with own keys", NewMultiSelect("Q", caches).WithFilter(true).
				WithKeyMap(NewKeyMap().WithBinding(ActionSelectAll, "ctrl+a").WithBinding(ActionSelectNone, "ctrl+n")),
			keys(typed("pm"), []vttest.Keys{vttest.Ctrl('a'), vttest.Enter}), []string{"npm", "pnpm"}, nil, "✓ Q  npm, pnpm",
		},
		{"filter text", NewMultiSelect("Q", caches).WithFilter(true).WithOptionFilterText(func(s string) string { return "cache " + s }), keys(typed("cdock"), []vttest.Keys{space, vttest.Enter}), []string{"docker"}, nil, "✓ Q  docker"},
		{"no match ignores the keys", NewMultiSelect("Q", caches).WithFilter(true), keys(typed("xyz"), []vttest.Keys{space, vttest.Up, vttest.Enter}), []string{}, nil, "✓ Q  none"},
		{"own toggle key", NewMultiSelect("Q", caches).WithKeyMap(NewKeyMap().WithBinding(ActionToggle, "x")), keys(typed(" x"), enter), []string{"npm"}, nil, "✓ Q  npm"},
		{"one key for all", NewMultiSelect("Q", caches).WithKeyMap(allOrNone), keys(typed("a"), enter), caches, nil, "✓ Q  npm, pnpm, go build, docker"},
		{"one key for all, then none", NewMultiSelect("Q", caches).WithKeyMap(allOrNone), keys(typed("aa"), enter), []string{}, nil, "✓ Q  none"},
		{"one key for all with some ticked", NewMultiSelect("Q", caches).WithKeyMap(allOrNone).WithDefault(caches[:1]), keys(typed("a"), enter), caches, nil, "✓ Q  npm, pnpm, go build, docker"},
		{"one key for all skips disabled", NewMultiSelect("Q", caches).WithKeyMap(allOrNone).WithOptionDisabled(isGo), keys(typed("aa"), enter), []string{}, nil, "✓ Q  none"},
		// Space ticks what is under the cursor and types nothing.
		{"space ticks while filtering", NewMultiSelect("Q", caches).WithFilter(true), keys(typed("pn"), []vttest.Keys{space}, typed("m"), enter), []string{"pnpm"}, nil, "✓ Q  pnpm"},
		{"answer that fits exactly", NewMultiSelect("Q", []string{fits}), keys(typed("a"), enter), []string{fits}, nil, "✓ Q  " + fits},
		{"answer one cell too wide", NewMultiSelect("Q", []string{fits + "x"}), keys(typed("a"), enter), []string{fits + "x"}, nil, "✓ Q  1 of 1 selected"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				got := scripted(t, tt.keys, func(out *Output) {
					answer, err := tt.sel.WithOutput(out).Show()
					if !slices.Equal(answer, tt.want) || (answer == nil) != (tt.want == nil) || !errors.Is(err, tt.wantErr) {
						t.Errorf("Show after %q = %#v, %v; want %#v, %v", tt.keys, answer, err, tt.want, tt.wantErr)
					}
				})

				if got != tt.wantScreen {
					t.Errorf("screen after %q:\n%s\nwant:\n%s", tt.keys, got, tt.wantScreen)
				}
			})
		})
	}
}

func TestMultiSelectOpen(t *testing.T) {
	paths := map[string]string{"npm": "~/.npm/_cacache", "pnpm": "~/.cache/pnpm", "go build": "~/.cache/go-build", "docker": "every image not in use"}
	sizes := map[string]string{"npm": "1.20 GB", "pnpm": "412 MB", "go build": "2.10 GB", "docker": "8.74 GB"}

	tests := []struct {
		name    string
		sel     MultiSelect[string]
		keys    []vttest.Keys
		want    string
		wantCur string
	}{
		{
			"rows", NewMultiSelect("Which caches?", caches).
				WithOptionHint(func(s string) string { return paths[s] }).
				WithOptionDetail(func(s string) string { return sizes[s] }).
				WithDefault(caches[:2]),
			[]vttest.Keys{vttest.Down},
			"? Which caches?  2 of 4 selected\n" +
				"    ◉ npm        ~/.npm/_cacache          1.20 GB\n" +
				"  ❯ ◉ pnpm       ~/.cache/pnpm             412 MB\n" +
				"    ○ go build   ~/.cache/go-build        2.10 GB\n" +
				"    ○ docker     every image not in use   8.74 GB\n" +
				"\n" +
				"  ↑↓ move · space toggle · a all · n none · enter confirm",
			"hidden",
		},
		{
			"message", NewMultiSelect("Q", caches).WithValidate(between(1, 4)), []vttest.Keys{vttest.Enter},
			"? Q  0 of 4 selected\n" +
				"  ✗ pick at least 1\n" +
				"  ❯ ○ npm\n" +
				"    ○ pnpm\n" +
				"    ○ go build\n" +
				"    ○ docker\n" +
				"\n" +
				"  ↑↓ move · space toggle · a all · n none · enter confirm",
			"hidden",
		},
		{
			"message goes with the next key", NewMultiSelect("Q", caches).WithValidate(between(1, 4)), []vttest.Keys{vttest.Enter, vttest.Down},
			"? Q  0 of 4 selected\n" +
				"    ○ npm\n" +
				"  ❯ ○ pnpm\n" +
				"    ○ go build\n" +
				"    ○ docker\n" +
				"\n" +
				"  ↑↓ move · space toggle · a all · n none · enter confirm",
			"hidden",
		},
		{
			"one key for all and none", NewMultiSelect("Q", caches[:1]).
				WithKeyMap(NewKeyMap().WithBinding(ActionSelectAll, "a").WithBinding(ActionSelectNone, "a")), nil,
			"? Q  0 of 1 selected\n" +
				"  ❯ ○ npm\n" +
				"\n" +
				"  ↑↓ move · space toggle · a all/none · enter confirm",
			"hidden",
		},
		{
			"placeholder and rows", NewMultiSelect("Q", caches).WithFilter(true).WithPlaceholder("search").WithMaxRows(2), nil,
			"? Q  search  0 of 4 selected\n" +
				"  ❯ ○ npm\n" +
				"    ○ pnpm\n" +
				"      … 2 more\n" +
				"\n" +
				"  ↑↓ move · space toggle · enter confirm · esc cancel",
			"5,0",
		},
		{
			"filter", NewMultiSelect("Q", caches).WithFilter(true), keys([]vttest.Keys{vttest.Space}, typed("pm")),
			"? Q  pm  2 of 4 · 1 selected\n" +
				"  ❯ ○ pnpm\n" +
				"    ◉ npm\n" +
				"\n" +
				"  ↑↓ move · space toggle · enter confirm · esc clear",
			"7,0",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				out, vt := promptOutput(t, 60, 12)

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

func TestMultiSelectStyle(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		out, vt := promptOutput(t, 40, 8)
		out = out.WithColorLevel(color.LevelTrueColor)

		go func() {
			_, _ = NewMultiSelect("Q", []string{"npm", "pnpm", "yarn"}).
				WithDefault([]string{"npm"}).
				WithOptionDisabled(func(s string) bool { return s == "yarn" }).
				WithOutput(out).Show() // ends with the input
		}()

		synctest.Wait()
		vt.Send(vttest.Down)
		frame(vt)

		lines := strings.Split(vt.StyledScreen(), "\n")

		want := []string{
			"‹fg=#9891f8 bold›?‹› ‹bold›Q‹›  ‹fg=#93959a›1‹› ‹fg=#93959a›of‹› ‹fg=#93959a›3‹› ‹fg=#93959a›selected‹›",
			"    ‹fg=#23cec5›◉‹› npm",
			"  ‹fg=#9891f8 bold›❯‹› ‹fg=#93959a›○‹› ‹fg=#9891f8 bold›pnpm‹›",
			"    ‹fg=#93959a›○‹› ‹fg=#93959a›yarn‹›",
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

func TestMultiSelectStatic(t *testing.T) {
	tests := []struct {
		name    string
		sel     MultiSelect[string]
		want    []string
		wantErr string
		print   string
	}{
		{"default", NewMultiSelect("Clean up", caches).WithDefault([]string{"go build"}), []string{"go build"}, "<nil>", "✓ Clean up  go build  default\n"},
		{"empty default", NewMultiSelect("Clean up", caches).WithDefault(nil), []string{}, "<nil>", "✓ Clean up  none  default\n"},
		{"no default", NewMultiSelect("Clean up", caches), nil, `pterm: not interactive: "Clean up" has no default answer, set one with WithDefault`, ""},
		{"no options", NewMultiSelect[string]("Clean up", nil).WithDefault(nil), nil, "pterm: select has no options", ""},
		{"zero", MultiSelect[string]{}, nil, "pterm: select has no options", ""},
		{"default partly disabled", NewMultiSelect("Clean up", caches).WithDefault([]string{"npm", "go build"}).WithOptionDisabled(func(s string) bool { return s == "go build" }), []string{"npm"}, "<nil>", "✓ Clean up  npm  default\n"},
		{"too many labels", NewMultiSelect("Clean up", numbered(20)).WithDefault(numbered(20)), numbered(20), "<nil>", "✓ Clean up  20 of 20 selected  default\n"},
	}

	for _, tt := range tests {
		var buf strings.Builder

		got, err := tt.sel.WithOutput(pinned(&buf)).Show()
		if !slices.Equal(got, tt.want) || (got == nil) != (tt.want == nil) || errText(err) != tt.wantErr || buf.String() != tt.print {
			t.Errorf("%s: Show = %#v, %s, printed %q; want %#v, %s, %q", tt.name, got, errText(err), buf.String(), tt.want, tt.wantErr, tt.print)
		}
	}

	def := []string{"npm"}
	sel := NewMultiSelect("Q", caches).WithDefault(def)
	def[0] = "docker"

	if got, _ := sel.WithOutput(pinned(&strings.Builder{})).Show(); !slices.Equal(got, []string{"npm"}) {
		t.Errorf("WithDefault kept the caller's slice: Show = %q; want [npm]", got)
	}

	snapshot(t, "TestMultiSelectStatic", func(out *Output) {
		_, _ = NewMultiSelect("What should be cleaned?", caches).WithDefault(caches[:2]).WithOutput(out).Show() // the default is the answer
	})
}

// The count in the head goes where it does not fit beside the question.
func TestMultiSelectNarrowHead(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		out, vt := promptOutput(t, 16, 8)

		go func() {
			_, _ = NewMultiSelect("Clean", caches).WithOutput(out).Show() // ends with the input
		}()

		if got, _, _ := strings.Cut(frame(vt), "\n"); got != "? Clean" {
			t.Errorf("head at 16 columns = %q; want %q", got, "? Clean")
		}

		vt.CloseInput()
		synctest.Wait()
	})
}

// The rows of the demo at 40 columns keep the sizes and drop the paths.
func TestMultiSelectDemoAt40Columns(t *testing.T) {
	paths := map[string]string{"npm": "~/.npm/_cacache", "pnpm": "~/.cache/pnpm", "go build": "~/.cache/go-build", "docker": "every image not in use"}
	sizes := map[string]string{"npm": "1.20 GB", "pnpm": "412 MB", "go build": "2.10 GB", "docker": "8.74 GB"}

	synctest.Test(t, func(t *testing.T) {
		out, vt := promptOutput(t, 40, 12)

		go func() {
			_, _ = NewMultiSelect("Which caches should be cleaned?", caches).
				WithOptionHint(func(s string) string { return paths[s] }).
				WithOptionDetail(func(s string) string { return sizes[s] }).
				WithDefault(caches[:2]).
				WithOutput(out).Show() // ends with the input
		}()

		want := "? Which caches should be cl…\n" +
			"  ❯ ◉ npm        1.20 GB\n" +
			"    ◉ pnpm        412 MB\n" +
			"    ○ go build   2.10 GB\n" +
			"    ○ docker     8.74 GB\n" +
			"\n" +
			"  ↑↓ move · space toggle · a all"

		if got := frame(vt); got != want {
			t.Errorf("demo at 40 columns:\n%s\nwant:\n%s", got, want)
		}

		vt.CloseInput()
		synctest.Wait()
	})
}

// multiSelectCallbacks are the callback cases of a MultiSelect.
var multiSelectCallbacks = []callbackCase{
	{"label while filtering", typed("9"), func(out *Output, hook func()) error {
		_, err := NewMultiSelect("Q", numbered(20)).WithFilter(true).WithOptionLabel(func(s string) string { hook(); return s }).WithOutput(out).Show()
		return err
	}},
	{"detail while scrolling", []vttest.Keys{vttest.PageDown, vttest.PageDown}, func(out *Output, hook func()) error {
		_, err := NewMultiSelect("Q", numbered(40)).WithOptionDetail(func(string) string { hook(); return "x" }).WithOutput(out).Show()
		return err
	}},
	{"label of an answer out of sight", []vttest.Keys{"a", vttest.Enter}, func(out *Output, hook func()) error {
		_, err := NewMultiSelect("Q", numbered(40)).WithOptionLabel(func(s string) string { hook(); return s }).WithOutput(out).Show()
		return err
	}},
	{"validate", []vttest.Keys{vttest.Enter}, func(out *Output, hook func()) error {
		_, err := NewMultiSelect("Q", numbered(5)).WithValidate(func([]string) error { hook(); return nil }).WithOutput(out).Show()
		return err
	}},
}

func TestMultiSelectBlockingCallback(t *testing.T) {
	testBlockingCallback(t, multiSelectCallbacks)
}

func TestMultiSelectPanickingCallback(t *testing.T) {
	testPanickingCallback(t, multiSelectCallbacks)
}

// On a short terminal the message of a failed check comes after the row
// of the cursor.
func TestMultiSelectShortTerminal(t *testing.T) {
	fail := func([]string) error { return errors.New("pick one") }

	tests := []struct {
		rows int
		want string
	}{
		{4, "? Q  0 of 10 selected\n  ✗ pick one\n  ❯ ○ option 3\n      … 7 more"},
		{3, "? Q  0 of 10 selected\n  ✗ pick one\n  ❯ ○ option 3"},
		{2, "? Q  0 of 10 selected\n  ❯ ○ option 3"},
		{1, "? Q  0 of 10 selected"},
	}

	for _, tt := range tests {
		t.Run(strconv.Itoa(tt.rows)+" rows", func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				out, vt := promptOutput(t, 40, tt.rows)

				go func() {
					_, _ = NewMultiSelect("Q", numbered(10)).WithValidate(fail).WithOutput(out).Show() // ends with the input
				}()

				synctest.Wait()
				vt.Send(vttest.Down, vttest.Down, vttest.Enter)

				if got := frame(vt); got != tt.want {
					t.Errorf("%d rows:\n%s\nwant:\n%s", tt.rows, got, tt.want)
				}

				vt.CloseInput()
				synctest.Wait()
			})
		})
	}
}

// Caller text that would act on a terminal reaches it in a visible form
// only, through every text input of the prompt and on both outputs.
func TestMultiSelectCleansCallerText(t *testing.T) {
	for _, h := range []string{promptHostile, plainHostile} {
		synctest.Test(t, func(t *testing.T) {
			out, vt := promptOutput(t, 120, 12)
			done := make(chan struct{})

			go func() {
				defer close(done)

				_, _ = NewMultiSelect("Q"+h, []string{"x" + h, "y" + h}).
					WithOptionHint(func(string) string { return "hint" + h }).
					WithOptionDetail(func(string) string { return "detail" + h }).
					WithPlaceholder("ph" + h).WithFilter(true).
					WithValidate(func([]string) error { return errors.New("msg" + h) }).
					WithOutput(out).Show() // ends with the input
			}()

			frame(vt)
			vt.Send(vttest.Space, vttest.Enter)
			frame(vt)
			vt.CloseInput()
			<-done

			checkClean(t, fmt.Sprintf("MultiSelect with %q", h), vt.Output())
		})

		var buf strings.Builder

		_, _ = NewMultiSelect("Q"+h, []string{"x" + h}).WithDefault([]string{"x" + h}).WithOutput(pinned(&buf)).Show() // the default answers
		checkClean(t, fmt.Sprintf("static MultiSelect with %q", h), buf.String())

		if got := strings.Count(buf.String(), "\n"); got != 1 {
			t.Errorf("static MultiSelect with %q printed %q; want one line", h, buf.String())
		}
	}
}

// An unticked label is muted; a ticked one keeps the default tone.
func TestMultiSelectRowStyles(t *testing.T) {
	testRowStyles(t, []rowStyleCase{
		{
			"unticked", func(out *Output) {
				_, _ = NewMultiSelect("Q", []string{"npm", "pnpm", "yarn"}).WithDefault([]string{"yarn"}).WithOutput(out).Show() // ends with the input
			},
			nil,
			[]string{
				"  ‹fg=#9891f8 bold›❯‹› ‹fg=#93959a›○‹› ‹fg=#9891f8 bold›npm‹›",
				"    ‹fg=#93959a›○‹› ‹fg=#b5b5bb›pnpm‹›",
				"    ‹fg=#23cec5›◉‹› yarn",
			},
		},
	})
}
