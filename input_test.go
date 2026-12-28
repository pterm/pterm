package pterm

import (
	"errors"
	"runtime"
	"strconv"
	"strings"
	"testing"
	"testing/synctest"

	"github.com/pterm/pterm/internal/input"
	"github.com/pterm/pterm/internal/screen"
	"github.com/pterm/pterm/internal/vttest"
)

// typed returns the key presses that type s.
func typed(s string) []vttest.Keys {
	presses := make([]vttest.Keys, 0, len(s))

	for _, r := range s {
		presses = append(presses, vttest.Keys(string(r)))
	}

	return presses
}

// keys joins groups of key presses.
func keys(groups ...[]vttest.Keys) []vttest.Keys {
	var all []vttest.Keys

	for _, g := range groups {
		all = append(all, g...)
	}

	return all
}

// notEmpty is a validator that wants text.
func notEmpty(s string) error {
	if s == "" {
		return errors.New("a project needs a name")
	}

	return nil
}

func TestInputEndings(t *testing.T) {
	enter := []vttest.Keys{vttest.Enter}

	tests := []struct {
		name       string
		input      Input
		keys       []vttest.Keys
		want       string
		wantErr    error
		wantScreen string
	}{
		{"typed", NewInput("Project name"), keys(typed("acme"), enter), "acme", nil, "✓ Project name  acme"},
		{"empty", NewInput("Project name"), enter, "", nil, "✓ Project name"},
		{"empty takes the default", NewInput("Project name").WithDefault("demo"), enter, "demo", nil, "✓ Project name  demo"},
		{"placeholder is no answer", NewInput("Project name").WithPlaceholder("my-app"), enter, "", nil, "✓ Project name"},
		{"initial text", NewInput("Rename").WithInitial("acme-api"), keys([]vttest.Keys{vttest.Backspace, vttest.Backspace, vttest.Backspace}, typed("web"), enter), "acme-web", nil, "✓ Rename  acme-web"},
		{"initial text deleted", NewInput("Rename").WithInitial("ab"), []vttest.Keys{vttest.Ctrl('u'), vttest.Enter}, "", nil, "✓ Rename"},
		{"editing", NewInput("Q"), keys(typed("one three"), []vttest.Keys{vttest.Alt("b")}, typed("two "), []vttest.Keys{vttest.End, "!", vttest.Home, vttest.Delete, vttest.Enter}), "ne two three!", nil, "✓ Q  ne two three!"},
		{"wide characters and emoji", NewInput("Q"), keys(typed("日本👩‍👩‍👧x"), []vttest.Keys{vttest.Left, vttest.Left, vttest.Backspace, vttest.Enter}), "日👩‍👩‍👧x", nil, "✓ Q  日👩‍👩‍👧x"},
		{"secret", NewInput("API token").WithSecret(true), keys(typed("hunter2"), enter), "hunter2", nil, "✓ API token  ••••••••"},
		{"secret and empty", NewInput("API token").WithSecret(true), enter, "", nil, "✓ API token  ••••••••"},
		{"esc", NewInput("Project name").WithDefault("demo"), keys(typed("ab"), []vttest.Keys{escKey}), "demo", ErrCanceled, "▲ Project name  canceled"},
		{"ctrl+c", NewInput("Project name"), []vttest.Keys{vttest.CtrlC}, "", ErrInterrupted, "▲ Project name  canceled"},
		{"input closed", NewInput("Project name"), typed("ab"), "", ErrInputClosed, ""},
		{"validation", NewInput("Project name").WithValidate(notEmpty), keys(enter, typed("x"), enter), "x", nil, "✓ Project name  x"},
		{"validation gets the default", NewInput("Project name").WithDefault("demo").WithValidate(notEmpty), enter, "demo", nil, "✓ Project name  demo"},
		{"multiline", NewInput("Notes").WithMultiline(true), keys(typed("Fix the flaky login test"), enter, typed("Add --dry-run"), []vttest.Keys{vttest.CtrlD}), "Fix the flaky login test\nAdd --dry-run", nil, "✓ Notes  Fix the flaky login t…  +1 line"},
		{"multiline, three lines", NewInput("Notes").WithMultiline(true), keys(typed("a"), enter, enter, typed("c"), []vttest.Keys{vttest.Up, "b", vttest.CtrlD}), "a\nb\nc", nil, "✓ Notes  a  +2 lines"},
		{"multiline, one line", NewInput("Notes").WithMultiline(true), keys(typed("a"), []vttest.Keys{vttest.CtrlD}), "a", nil, "✓ Notes  a"},
		{"multiline with own keys", NewInput("Notes").WithMultiline(true).WithKeyMap(NewKeyMap().WithBinding(ActionNewline, "alt+enter")), keys(typed("a"), []vttest.Keys{vttest.Alt(vttest.Enter), "b", vttest.Enter}), "a\nb", nil, "✓ Notes  a  +1 line"},
		{"single line ignores newline", NewInput("Q"), keys(typed("a"), enter), "a", nil, "✓ Q  a"},
		{"bound character is no text", NewInput("Q").WithKeyMap(NewKeyMap().WithBinding(ActionCancel, "q")), keys(typed("aq")), "", ErrCanceled, "▲ Q  canceled"},
		{"select all key is text here", NewInput("Q"), keys(typed("an"), enter), "an", nil, "✓ Q  an"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				got := scripted(t, tt.keys, func(out *Output) {
					answer, err := tt.input.WithOutput(out).Show()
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

func TestInputOpen(t *testing.T) {
	tests := []struct {
		name    string
		input   Input
		keys    []vttest.Keys
		want    string
		wantCur string
	}{
		{"placeholder", NewInput("Project name").WithPlaceholder("my-app"), nil, "? Project name  my-app", "16,0"},
		{"default", NewInput("Project name").WithDefault("demo"), nil, "? Project name  demo", "16,0"},
		{"placeholder before default", NewInput("Q").WithDefault("demo").WithPlaceholder("e.g. acme"), nil, "? Q  e.g. acme", "5,0"},
		{"secret default", NewInput("API token").WithSecret(true).WithDefault("hunter2"), nil, "? API token  ••••••••", "13,0"},
		{"typing", NewInput("Project name"), typed("My App"), "? Project name  My App", "22,0"},
		{"secret typing", NewInput("API token").WithSecret(true), typed("hunter2"), "? API token  •••••••", "20,0"},
		{"validation message", NewInput("Project name").WithValidate(notEmpty), []vttest.Keys{vttest.Enter}, "? Project name\n  ✗ a project needs a name", "16,0"},
		{"message goes with the next key", NewInput("Project name").WithValidate(notEmpty), []vttest.Keys{vttest.Enter, "a"}, "? Project name  a", "17,0"},
		{"long text scrolls", NewInput("Q"), typed(strings.Repeat("abcdefghij", 5)), "? Q  ghijabcdefghijabcdefghijabcdefghij", "39,0"},
		{"multiline", NewInput("Release notes").WithMultiline(true), keys(typed("Fix it"), []vttest.Keys{vttest.Enter}, typed("Add")), "? Release notes  ctrl+d to finish\n  Fix it\n  Add", "5,2"},
		{"multiline, empty", NewInput("Notes").WithMultiline(true).WithPlaceholder("what changed"), nil, "? Notes  ctrl+d to finish\n  what changed", "2,1"},
		{"multiline without a submit key", NewInput("Notes").WithMultiline(true).WithKeyMap(NewKeyMap().WithBinding(ActionSubmit, "enter")), nil, "? Notes\n", "2,1"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				out, vt := promptOutput(t, 40, 6)

				go func() {
					_, _ = tt.input.WithOutput(out).Show() // ends with the input
				}()

				synctest.Wait()
				vt.Send(tt.keys...)

				if got := frame(vt); got != strings.TrimRight(tt.want, "\n") {
					t.Errorf("open prompt:\n%s\nwant:\n%s", got, tt.want)
				}

				if cur := vt.Cursor(); !cur.Visible || strconv.Itoa(cur.X)+","+strconv.Itoa(cur.Y) != tt.wantCur {
					t.Errorf("cursor = %v; want %s visible", cur, tt.wantCur)
				}

				vt.CloseInput()
				synctest.Wait()
			})
		})
	}
}

func TestInputControlCharacters(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		out, vt := promptOutput(t, 40, 5)

		answer := make(chan string)

		go func() {
			text, _ := NewInput("Q").WithOutput(out).Show()
			answer <- text
		}()

		synctest.Wait()
		vt.Send(vttest.Paste("a\x1b[2J\tb\r\nc\n"))

		if got := frame(vt); got != "? Q  a^[[2J^Ib^M^Jc" {
			t.Errorf("open prompt with control characters:\n%s\nwant them in caret notation", got)
		}

		vt.Send(vttest.Enter)

		if got := <-answer; got != "a\x1b[2J\tb\r\nc" {
			t.Errorf("answer = %q; want the text as it was pasted, without the line break at its end", got)
		}

		if got := frame(vt); got != "✓ Q  a^[[2J^Ib^M^Jc" {
			t.Errorf("answered:\n%s\nwant the control characters in caret notation", got)
		}
	})
}

func TestInputLongPaste(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		out, vt := promptOutput(t, 40, 5)

		long := strings.Repeat("0123456789", 10_000)
		answer := make(chan string)

		go func() {
			text, _ := NewInput("Key").WithOutput(out).Show()
			answer <- text
		}()

		synctest.Wait()
		vt.Send(vttest.Paste(long))

		got := frame(vt)
		if want := "? Key  " + long[len(long)-32:]; got != want {
			t.Errorf("after a paste of %d bytes:\n%s\nwant:\n%s", len(long), got, want)
		}

		vt.Send(vttest.Enter)

		if got := <-answer; got != long {
			t.Errorf("answer has %d bytes; want the %d pasted", len(got), len(long))
		}
	})
}

func TestInputResize(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		out, vt := promptOutput(t, 40, 5)

		go func() {
			_, _ = NewInput("Project name").WithOutput(out).Show() // ends with the input
		}()

		synctest.Wait()
		vt.Send(typed("a-rather-long-project-name")...)
		frame(vt)

		vt.Resize(20, 5)
		vt.Send(vttest.Left)

		lines := strings.Split(frame(vt), "\n")
		if got, want := lines[len(lines)-1], "? Projec…  ject-name"; got != want {
			t.Errorf("after the resize:\n%s\nwant:\n%s", got, want)
		}

		if cur := vt.Cursor(); cur.X > 19 {
			t.Errorf("cursor at %v after the resize; want it inside 20 columns", cur)
		}

		vt.CloseInput()
		synctest.Wait()
	})
}

func TestInputNarrow(t *testing.T) {
	for cols := 1; cols <= 14; cols++ {
		synctest.Test(t, func(t *testing.T) {
			out, vt := promptOutput(t, cols, 6)

			go func() {
				_, _ = NewInput("Project name").WithValidate(notEmpty).WithOutput(out).Show() // ends with the input
			}()

			synctest.Wait()
			vt.Send(vttest.Enter)
			frame(vt)
			vt.Send(typed("日本語 text")...)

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

func TestInputMultilineFitsTheRows(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		out, vt := promptOutput(t, 40, 4)

		go func() {
			_, _ = NewInput("Notes").WithMultiline(true).WithOutput(out).Show() // ends with the input
		}()

		synctest.Wait()

		for i := 1; i <= 6; i++ {
			vt.Send(typed("line " + strconv.Itoa(i))...)
			vt.Send(vttest.Enter)
		}

		vt.Send(typed("line 7")...)

		if got, want := frame(vt), "? Notes  ctrl+d to finish\n  line 5\n  line 6\n  line 7"; got != want {
			t.Errorf("seven lines on four rows:\n%s\nwant:\n%s", got, want)
		}

		vt.CloseInput()
		synctest.Wait()
	})
}

func TestInputStatic(t *testing.T) {
	tests := []struct {
		name  string
		input Input
		want  string
	}{
		{"default", NewInput("Project name").WithDefault("demo"), "✓ Project name  demo  default\n"},
		{"secret default", NewInput("API token").WithSecret(true).WithDefault("hunter2"), "✓ API token  ••••••••  default\n"},
		{"empty default", NewInput("Project name").WithDefault(""), "✓ Project name  default\n"},
		{"multiline default", NewInput("Notes").WithMultiline(true).WithDefault("a\nb"), "✓ Notes  a  +1 line  default\n"},
	}

	for _, tt := range tests {
		var buf strings.Builder

		answer, err := tt.input.WithOutput(pinned(&buf)).Show()
		if err != nil || buf.String() != tt.want {
			t.Errorf("%s: Show on a static output = %q, %v, printed %q; want %q", tt.name, answer, err, buf.String(), tt.want)
		}
	}

	var buf strings.Builder

	if _, err := NewInput("Q").WithInitial("x").WithOutput(pinned(&buf)).Show(); !errors.Is(err, ErrNotInteractive) {
		t.Errorf("static Input with only an initial text = %v; want ErrNotInteractive", err)
	}

	snapshot(t, "TestInputStatic", func(out *Output) {
		_, _ = NewInput("Project name").WithDefault("acme-api").WithOutput(out).Show() // the default is the answer
	})
}

func TestInputLongAnswerIsCut(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		out, vt := promptOutput(t, 40, 5)

		long := strings.Repeat("0123456789", 10_000)
		answer := make(chan string)

		go func() {
			text, _ := NewInput("Key").WithOutput(out).Show()
			answer <- text
		}()

		synctest.Wait()
		vt.Send(vttest.Paste(long))
		frame(vt)
		vt.Send(vttest.Enter)

		if got := <-answer; got != long {
			t.Errorf("answer has %d bytes; want the %d pasted", len(got), len(long))
		}

		if got, want := frame(vt), "✓ Key  01234567890123456789012345678901…"; got != want {
			t.Errorf("answered line:\n%s\nwant:\n%s", got, want)
		}

		if n := len(vt.Output()); n > 4096 {
			t.Errorf("a paste of %d bytes wrote %d bytes to the terminal; want the visible part only", len(long), n)
		}
	})
}

func TestInputPasteIsLinear(t *testing.T) {
	// A paste of 1 MiB is one edit: the cost follows its length.
	const n = 1 << 20

	var buf strings.Builder

	out := pinned(&buf)
	s := session{t: out.target(streamOut)}
	c := s.t.canvas()

	m := &inputModel{cfg: NewInput("Q"), s: s, c: c, question: "Q", field: newField(c, false)}

	got := allocated(func() {
		m.Key(input.Key{Text: strings.Repeat("7", n), Paste: true})
		m.View(screenSize(80, 10))
	})

	if m.field.ed.Len() != n {
		t.Fatalf("field holds %d characters after a paste of %d", m.field.ed.Len(), n)
	}

	if limit := uint64(n) * 1024; got > limit {
		t.Errorf("a paste of %d bytes allocated %d bytes; want at most %d", n, got, limit)
	}
}

func BenchmarkInputPaste(b *testing.B) {
	var buf strings.Builder

	out := pinned(&buf)
	s := session{t: out.target(streamOut)}
	c := s.t.canvas()
	paste := input.Key{Text: strings.Repeat("7", 1<<20), Paste: true}

	for b.Loop() {
		m := &inputModel{cfg: NewInput("Q"), s: s, c: c, question: "Q", field: newField(c, false)}
		m.Key(paste)
	}
}

// allocated returns the bytes that f allocates.
func allocated(f func()) uint64 {
	var before, after runtime.MemStats

	runtime.ReadMemStats(&before)
	f()
	runtime.ReadMemStats(&after)

	return after.TotalAlloc - before.TotalAlloc
}

func TestInputMultilineMessageFitsTheRows(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		out, vt := promptOutput(t, 40, 4)

		fail := func(string) error { return errors.New("not yet") }

		go func() {
			_, _ = NewInput("Notes").WithMultiline(true).WithValidate(fail).WithOutput(out).Show() // ends with the input
		}()

		synctest.Wait()

		for i := 1; i <= 6; i++ {
			vt.Send(typed("line " + strconv.Itoa(i))...)
			vt.Send(vttest.Enter)
		}

		vt.Send(typed("line 7")...)
		vt.Send(vttest.CtrlD)

		if got, want := frame(vt), "? Notes  ctrl+d to finish\n  line 6\n  line 7\n  ✗ not yet"; got != want {
			t.Errorf("seven lines and a message on four rows:\n%s\nwant:\n%s", got, want)
		}

		vt.CloseInput()
		synctest.Wait()
	})
}

func TestInputCleansCallerText(t *testing.T) {
	tests := []struct {
		name  string
		input Input
		keys  []vttest.Keys
	}{
		{"question and answer", NewInput("Q" + promptHostile), []vttest.Keys{vttest.Paste(promptHostile), vttest.Enter}},
		{"placeholder", NewInput("Q").WithPlaceholder(promptHostile), []vttest.Keys{vttest.Enter}},
		{"default", NewInput("Q").WithDefault(promptHostile), []vttest.Keys{vttest.Enter}},
		{"multiline answer", NewInput("Q").WithMultiline(true), []vttest.Keys{vttest.Paste(promptHostile + "\n" + promptHostile), vttest.CtrlD}},
		{"validator message", NewInput("Q").WithValidate(func(string) error { return errors.New(promptHostile) }), []vttest.Keys{vttest.Enter, escKey}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				out, vt := promptOutput(t, 80, 5)

				done := make(chan struct{})

				go func() {
					defer close(done)

					_, _ = tt.input.WithOutput(out).Show() // every ending is fine here
				}()

				for _, k := range tt.keys {
					synctest.Wait()
					frame(vt)
					vt.Send(k)
				}

				<-done

				checkClean(t, tt.name, vt.Output())
			})
		})
	}

	var buf strings.Builder

	_, _ = NewInput("Q" + promptHostile).WithDefault(promptHostile).WithOutput(pinned(&buf)).Show() // the default answers
	checkClean(t, "static Input", buf.String())
}

func TestPromptsTakeTurns(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		out, vt := promptOutput(t, 40, 6)

		first, second := make(chan string, 1), make(chan string, 1)

		go func() {
			name, _ := NewInput("First").WithOutput(out).Show()
			first <- name
		}()

		synctest.Wait()

		go func() {
			name, _ := NewInput("Second").WithOutput(out).Show()
			second <- name
		}()

		if got := frame(vt); got != "? First" {
			t.Errorf("two prompts on one output:\n%s\nwant only the first, the second waits for its turn", got)
		}

		vt.Send("a", vttest.Enter)

		if got := <-first; got != "a" {
			t.Errorf("first answer = %q; want a", got)
		}

		if got := frame(vt); got != "✓ First  a\n? Second" {
			t.Errorf("after the first answer:\n%s\nwant the second prompt under it", got)
		}

		vt.Send("b", vttest.Enter)

		if got := <-second; got != "b" {
			t.Errorf("second answer = %q; want b", got)
		}
	})
}

func TestPromptPinnedWidth(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		out, vt := promptOutput(t, 40, 5)
		out = out.WithWidth(20)

		go func() {
			_, _ = NewInput("A question that is long").WithDefault("a default that is long too").WithOutput(out).Show() // ends with the input
		}()

		for line := range strings.SplitSeq(frame(vt), "\n") {
			if w := out.Canvas().Cells(line); w > 20 {
				t.Errorf("line %q of an open prompt is %d wide; want at most the pinned 20", line, w)
			}
		}

		vt.CloseInput()
		synctest.Wait()
	})
}

// FuzzInputView types arbitrary text into an open input and checks that no
// line of the prompt is wider than the terminal.
func FuzzInputView(f *testing.F) {
	f.Add("Project name", "acme", uint8(40), false)
	f.Add("日本語の質問", "👩‍👩‍👧\x1b[2J\u0301", uint8(7), true)
	f.Add("", "\t\r\n", uint8(1), false)

	f.Fuzz(func(t *testing.T, question, text string, cols uint8, multiline bool) {
		var buf strings.Builder

		out := pinned(&buf)
		s := session{t: out.target(streamOut)}
		c := s.t.canvas()

		m := &inputModel{cfg: NewInput(question).WithMultiline(multiline), s: s, c: c, question: c.lk().cleanLine(question)}
		m.field = newField(c, multiline)
		m.field.ed.Insert(text)
		m.field.message = "a message that is long enough to be cut"

		width := max(int(cols), 1)
		view := m.View(screenSize(width, 10))

		// The text stands behind the mark, which a terminal of one column
		// cannot hold either.
		room := max(width-c.Cells(view.Mark), 1)

		for line := range strings.SplitSeq(view.Text, "\n") {
			if w := c.Cells(line); w > room {
				t.Fatalf("question %q, text %q: line %q is %d cells in %d columns", question, text, line, w, room)
			}
		}

		if view.Cursor == nil || view.Cursor.Col < 0 {
			t.Fatalf("question %q, text %q: cursor %v", question, text, view.Cursor)
		}
	})
}

// screenSize returns the room of a view.
func screenSize(cols, rows int) screen.Size {
	return screen.Size{Cols: cols, Rows: rows}
}
