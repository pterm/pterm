package main

import (
	"os"
	"path/filepath"
	"testing"
)

// The expected inputs are the sequences that atomicgo.dev/keyboard reads as
// the key, so every key a prompt can bind can be typed from a tape. They are
// also the bytes VHS 2.0 sends for the keys it knows, measured by recording
// a program that prints its input.
func TestKeyInput(t *testing.T) {
	tests := []struct {
		name string
		want string
	}{
		{"Enter", "\r"},
		{"Tab", "\t"},
		{"Space", " "},
		{"Backspace", "\x7f"},
		{"Escape", "\x1b"},
		{"Up", "\x1b[A"},
		{"Left", "\x1b[D"},
		{"Home", "\x1b[H"},
		{"End", "\x1b[F"},
		{"Insert", "\x1b[2~"},
		{"Delete", "\x1b[3~"},
		{"PageUp", "\x1b[5~"},
		{"PageDown", "\x1b[6~"},
		{"F1", "\x1bOP"},
		{"F4", "\x1bOS"},
		{"F5", "\x1b[15~"},
		{"F12", "\x1b[24~"},
		{"F13", "\x1b[1;2P"},
		{"F20", "\x1b[19;2~"},
		{"Alt+F1", "\x1b[1;3P"},
		{"Ctrl+A", "\x01"},
		{"Ctrl+c", "\x03"},
		{"Ctrl+D", "\x04"},
		{"Ctrl+Z", "\x1a"},
		{"Ctrl+[", "\x1b"},
		{"Ctrl+Space", "\x00"},
		{"Alt+b", "\x1bb"},
		{"Alt+Enter", "\x1b\r"},
		{"Alt+Ctrl+D", "\x1b\x04"},
		{"Shift+a", "A"},
		{"Shift+Tab", "\x1b[Z"},
		{"Shift+Up", "\x1b[1;2A"},
		{"Alt+Up", "\x1b[1;3A"},
		{"Ctrl+Right", "\x1b[1;5C"},
		{"Ctrl+Shift+Left", "\x1b[1;6D"},
		{"Ctrl+Home", "\x1b[1;5H"},
		{"Ctrl+Delete", "\x1b[3;5~"},
		{"Alt+PageUp", "\x1b[5;3~"},
		{"x", "x"},
	}

	for _, tt := range tests {
		got, ok := keyInput(tt.name)
		if !ok || got != tt.want {
			t.Errorf("keyInput(%q) = %q, %v; want %q, true", tt.name, got, ok, tt.want)
		}
	}

	for _, name := range []string{"Enterr", "Ctrl+", "Ctrl+1", "Meta+a", "Shift+Enter", "Ctrl+Enter", "F21"} {
		if got, ok := keyInput(name); ok {
			t.Errorf("keyInput(%q) = %q, true; want false", name, got)
		}
	}
}

func TestParseTape(t *testing.T) {
	tape := `# comment
Set FontSize 14
Sleep 1s
Type "ab"
Ctrl+D
Down@10ms 2
Hide
Wait+Screen@5s /done/
ScrollUp 2
`

	path := filepath.Join(t.TempDir(), "keys.tape")
	if err := os.WriteFile(path, []byte(tape), 0o600); err != nil {
		t.Fatal(err)
	}

	steps, err := parseTape(path)
	if err != nil {
		t.Fatalf("parseTape(%q) error: %v", tape, err)
	}

	inputs := make([]string, 0, len(steps))
	for _, s := range steps {
		inputs = append(inputs, s.input)
	}

	want := []string{"a", "b", "\x04", "\x1b[B", "\x1b[B"}
	if len(inputs) != len(want) {
		t.Fatalf("parseTape(%q) inputs = %q; want %q", tape, inputs, want)
	}

	for i := range want {
		if inputs[i] != want[i] {
			t.Errorf("parseTape(%q) input %d = %q; want %q", tape, i, inputs[i], want[i])
		}
	}

	if err := os.WriteFile(path, []byte("Entr\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	if _, err := parseTape(path); err == nil {
		t.Errorf("parseTape(%q) error = nil; want an error for an unknown key", "Entr")
	}
}

// The cases follow what VHS 2.0 accepts, measured with vhs validate on a tape
// that holds the key alone.
func TestVHSPlays(t *testing.T) {
	tests := []struct {
		name string
		want bool
	}{
		{"Enter", true},
		{"PageDown", true},
		{"Ctrl+D", true},
		{"Ctrl+Shift+Left", true},
		{"Ctrl+Alt+Left", true},
		{"Ctrl+Space", true},
		{"Alt+b", true},
		{"Alt+Enter", true},
		{"Alt+Tab", true},
		{"Shift+Tab", true},
		{"Shift+a", true},
		{"Home", false},
		{"End", false},
		{"F1", false},
		{"x", false},
		{"Shift+Up", false},
		{"Alt+Up", false},
		{"Alt+Space", false},
		{"Alt+PageUp", false},
		{"Ctrl+Home", false},
		{"Ctrl+Delete", false},
	}

	for _, tt := range tests {
		if got := vhsPlays(tt.name); got != tt.want {
			t.Errorf("vhsPlays(%q) = %v; want %v", tt.name, got, tt.want)
		}
	}
}
