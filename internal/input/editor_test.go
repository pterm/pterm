package input

import (
	"reflect"
	"runtime"
	"strings"
	"testing"

	"github.com/pterm/pterm/internal/layout"
)

// cells measures text as the terminal of the tests draws it.
var cells = layout.Ruler{}.Width

// press applies the named keys to e. A name of the form "text:abc" types
// abc in one piece.
func press(e *Editor, names ...string) {
	for _, name := range names {
		if text, ok := strings.CutPrefix(name, "text:"); ok {
			e.Edit(Key{Text: text})

			continue
		}

		e.Edit(Key{Name: name})
	}
}

func TestEditorEdits(t *testing.T) {
	tests := []struct {
		name       string
		start      string
		keys       []string
		wantText   string
		wantCursor int
	}{
		{"type at the end", "ab", []string{"text:c"}, "abc", 3},
		{"type in the middle", "ac", []string{"left", "text:b"}, "abc", 2},
		{"home and type", "bc", []string{"home", "text:a"}, "abc", 1},
		{"ctrl+a and ctrl+e", "bc", []string{"ctrl+a", "text:a", "ctrl+e", "text:d"}, "abcd", 4},
		{"left stops at the start", "a", []string{"left", "left", "left"}, "a", 0},
		{"right stops at the end", "a", []string{"right", "right"}, "a", 1},
		{"backspace", "abc", []string{"backspace"}, "ab", 2},
		{"backspace at the start", "abc", []string{"home", "backspace"}, "abc", 0},
		{"delete", "abc", []string{"home", "delete"}, "bc", 0},
		{"delete at the end", "abc", []string{"delete"}, "abc", 3},
		{"word left", "one two", []string{"alt+b", "text:_"}, "one _two", 5},
		{"word left over spaces", "one two  ", []string{"ctrl+left", "ctrl+left", "text:_"}, "_one two  ", 1},
		{"word right", "one two", []string{"home", "alt+f", "text:_"}, "one_ two", 4},
		{"delete word left", "one two", []string{"ctrl+w"}, "one ", 4},
		{"delete word left with alt", "one two!", []string{"alt+backspace"}, "one ", 4},
		{"delete word right", "one two", []string{"home", "alt+d"}, " two", 0},
		{"delete to the start", "one two", []string{"left", "ctrl+u"}, "o", 0},
		{"delete to the end", "one two", []string{"home", "right", "ctrl+k"}, "o", 1},
		{"wide characters move as one", "日本", []string{"left", "text:x"}, "日x本", 2},
		{"emoji moves as one", "a👩‍👩‍👧b", []string{"left", "left", "backspace"}, "👩‍👩‍👧b", 0},
		{"combining mark joins its letter", "e", []string{"text:\u0301", "left", "text:x"}, "xe\u0301", 1},
		{"combining mark typed after the cursor moved", "ab", []string{"left", "text:\u0301"}, "a\u0301b", 1},
		{"backspace over a letter with a mark", "ae\u0301", []string{"backspace"}, "a", 1},
		{"control characters stay in the text", "", []string{"text:a\x1b[2Jb"}, "a\x1b[2Jb", 6},
		{"crlf in a single line stays", "", []string{"text:a\r\nb"}, "a\r\nb", 3},
		{"keys that are no edit change nothing", "ab", []string{"up", "f5", "enter"}, "ab", 2},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			e := NewEditor(cells, false)
			e.SetText(tt.start)
			press(e, tt.keys...)

			if got := e.Text(); got != tt.wantText {
				t.Errorf("%q after %v: text %q; want %q", tt.start, tt.keys, got, tt.wantText)
			}

			if got := e.Cursor(); got != tt.wantCursor {
				t.Errorf("%q after %v: cursor %d; want %d", tt.start, tt.keys, got, tt.wantCursor)
			}
		})
	}
}

func TestEditorMultiline(t *testing.T) {
	tests := []struct {
		name     string
		start    string
		keys     []string
		wantText string
	}{
		{"paste with line breaks", "", []string{"text:a\r\nb\rc"}, "a\nb\nc"},
		{"up keeps the column", "abc\nxyz", []string{"left", "up", "text:_"}, "ab_c\nxyz"},
		{"up to a shorter line", "a\nxyz", []string{"up", "text:_"}, "a_\nxyz"},
		{"down", "abc\nxyz", []string{"ctrl+home", "right", "down", "text:_"}, "abc\nx_yz"},
		{"down on the last line", "ab", []string{"home", "down", "text:_"}, "_ab"},
		{"up on the first line", "ab", []string{"up", "text:_"}, "ab_"},
		{"home and end stay on the line", "ab\ncd", []string{"home", "text:<", "end", "text:>"}, "ab\n<cd>"},
		{"backspace joins lines", "ab\ncd", []string{"home", "backspace"}, "abcd"},
		{"ctrl+u stops at the line", "ab\ncd", []string{"ctrl+u"}, "ab\n"},
		{"ctrl+k stops at the line", "ab\ncd", []string{"ctrl+home", "ctrl+k"}, "\ncd"},
		{"wide characters keep the column", "日本\nabcd", []string{"left", "left", "right", "up", "text:_"}, "日_本\nabcd"},
		{"a mark does not join a line break", "a\n", []string{"text:\u0301"}, "a\n\u0301"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			e := NewEditor(cells, true)
			e.SetText(tt.start)
			press(e, tt.keys...)

			if got := e.Text(); got != tt.wantText {
				t.Errorf("%q after %v: text %q; want %q", tt.start, tt.keys, got, tt.wantText)
			}
		})
	}
}

func TestEditorLines(t *testing.T) {
	tests := []struct {
		name      string
		multiline bool
		mask      string
		start     string
		keys      []string
		room      int
		wantLines []string
		wantLine  int
		wantCol   int
	}{
		{"fits", false, "", "abc", nil, 10, []string{"abc"}, 0, 3},
		{"unknown room", false, "", "abcdefghijkl", nil, 0, []string{"abcdefghijkl"}, 0, 12},
		{"scrolls with the cursor at the end", false, "", "abcdefgh", nil, 5, []string{"efgh"}, 0, 4},
		{"shows the start with the cursor there", false, "", "abcdefgh", []string{"home"}, 5, []string{"abcde"}, 0, 0},
		{"wide characters", false, "", "日本語", nil, 5, []string{"本語"}, 0, 4},
		{"control characters in caret notation", false, "", "a\x1bb\x7f", nil, 10, []string{"a^[b^?"}, 0, 6},
		{"c1 control", false, "", "\u009b2J", nil, 10, []string{"^[[2J"}, 0, 5},
		{"bidi control", false, "", "a\u202eb", nil, 20, []string{"a<U+202E>b"}, 0, 10},
		{"mask", false, "•", "pässwörd", nil, 20, []string{"••••••••"}, 0, 8},
		{"lines", true, "", "one\ntwo", nil, 10, []string{"one", "two"}, 1, 3},
		{"cursor on the first line", true, "", "one\ntwo", []string{"up"}, 10, []string{"one", "two"}, 0, 3},
		{"long other lines are cut", true, "", "abcdefgh\nxy", nil, 4, []string{"abcd", "xy"}, 1, 2},
		{"empty", false, "", "", nil, 4, []string{""}, 0, 0},
		{"trailing line break", true, "", "a\n", nil, 4, []string{"a", ""}, 1, 0},
		{"too wide for one cell", false, "", "日", nil, 1, []string{""}, 0, 0},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			e := NewEditor(cells, tt.multiline)
			e.SetMask(tt.mask)
			e.SetText(tt.start)
			press(e, tt.keys...)

			lines, line, col := e.Lines(tt.room)
			if !reflect.DeepEqual(lines, tt.wantLines) || line != tt.wantLine || col != tt.wantCol {
				t.Errorf("Lines(%d) of %q = %q, %d, %d; want %q, %d, %d", tt.room, tt.start, lines, line, col, tt.wantLines, tt.wantLine, tt.wantCol)
			}
		})
	}
}

func TestEditorScrollIsStable(t *testing.T) {
	e := NewEditor(cells, false)
	e.SetText("abcdefghij")

	// Moving left inside the window keeps it where it is.
	e.Lines(5)
	press(e, "left", "left")

	lines, _, col := e.Lines(5)
	if lines[0] != "ghij" || col != 2 {
		t.Errorf("after two lefts: %q, col %d; want \"ghij\", col 2", lines[0], col)
	}

	// Leaving it at the left edge scrolls one cluster at a time.
	press(e, "left", "left", "left")

	lines, _, col = e.Lines(5)
	if lines[0] != "fghij" || col != 0 {
		t.Errorf("after five lefts: %q, col %d; want \"fghij\", col 0", lines[0], col)
	}
}

func TestEditorLongPaste(t *testing.T) {
	e := NewEditor(cells, false)
	long := strings.Repeat("abcdefghij", 10_000)

	e.Insert(long)

	if got := e.Text(); got != long {
		t.Fatalf("text after a paste of %d bytes has %d bytes", len(long), len(got))
	}

	if e.Cursor() != e.Len() || e.Len() != len(long) {
		t.Errorf("cursor %d of %d clusters; want the end of %d", e.Cursor(), e.Len(), len(long))
	}

	lines, _, col := e.Lines(80)
	if got := cells(lines[0]); got != 79 || col != 79 {
		t.Errorf("Lines(80) = %d cells, cursor at %d; want 79 and 79", got, col)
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

func TestEditorKeyCostDoesNotGrowWithTheText(t *testing.T) {
	// A terminal without bracketed paste delivers a paste as one key per
	// character. Each key costs about the same however long the text is,
	// so the whole paste costs as much as the text, not its square.
	const n = 20_000

	e := NewEditor(cells, false)

	got := allocated(func() {
		for range n {
			e.Edit(Key{Name: "a", Text: "a"})
		}
	})

	if e.Len() != n {
		t.Fatalf("%d keys typed give %d clusters", n, e.Len())
	}

	if limit := uint64(n) * 1024; got > limit {
		t.Errorf("%d typed keys allocated %d bytes; want at most %d", n, got, limit)
	}
}

func BenchmarkEditorTyping(b *testing.B) {
	e := NewEditor(cells, false)

	for b.Loop() {
		e.Edit(Key{Name: "a", Text: "a"})
	}
}

func BenchmarkEditorPaste(b *testing.B) {
	paste := Key{Text: strings.Repeat("abcdefghij", 100_000), Paste: true}

	for b.Loop() {
		e := NewEditor(cells, false)
		e.Edit(paste)
	}
}

// FuzzEditor applies arbitrary keys and checks that the cursor stays inside
// the text and that no drawn line is wider than the room.
func FuzzEditor(f *testing.F) {
	f.Add("ab\x00cd", uint8(10), true)
	f.Add("日本\x01e\u0301\x02\x03", uint8(3), false)
	f.Add("👩‍👩‍👧\n\x04\x05x", uint8(1), true)

	names := []string{
		"left", "right", "home", "end", "up", "down", "backspace", "delete",
		"ctrl+w", "alt+d", "ctrl+u", "ctrl+k", "alt+b", "alt+f", "ctrl+home", "ctrl+end",
	}

	f.Fuzz(func(t *testing.T, script string, room uint8, multiline bool) {
		e := NewEditor(cells, multiline)

		// A byte below 0x10 picks an editing key, everything else is text.
		var text strings.Builder

		flush := func() {
			if text.Len() > 0 {
				e.Edit(Key{Text: text.String()})
				text.Reset()
			}
		}

		for _, r := range script {
			if r < 0x10 {
				flush()
				e.Edit(Key{Name: names[int(r)%len(names)]})
			} else {
				text.WriteRune(r)
			}

			if e.Cursor() < 0 || e.Cursor() > e.Len() {
				t.Fatalf("cursor %d outside the text of %d clusters", e.Cursor(), e.Len())
			}

			lines, line, col := e.Lines(int(room))
			if line < 0 || line >= len(lines) {
				t.Fatalf("cursor line %d of %d lines", line, len(lines))
			}

			for _, l := range lines {
				if room > 0 && cells(l) > int(room) {
					t.Fatalf("line %q is %d cells wide in a room of %d", l, cells(l), room)
				}
			}

			if room > 0 && col > int(room)-1 && col > 0 {
				t.Fatalf("cursor at cell %d in a room of %d", col, room)
			}
		}

		flush()
	})
}
