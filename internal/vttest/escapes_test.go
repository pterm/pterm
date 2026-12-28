package vttest

import (
	"strings"
	"testing"
)

func TestSequences(t *testing.T) {
	tests := []struct {
		in   string
		want []sequence
	}{
		{"plain\ttext\n", nil},
		{"\x1b[1;38;2;1;2;3mx", []sequence{{0, "\x1b[1;38;2;1;2;3m", seqCSI}}},
		{"a\x1b[?25lb", []sequence{{1, "\x1b[?25l", seqCSI}}},
		{"\x1b]8;;https://x.y\x1b\\link\x1b]8;;\x07", []sequence{
			{0, "\x1b]8;;https://x.y\x1b\\", seqOSC},
			{22, "\x1b]8;;\x07", seqOSC},
		}},
		{"\x1bPq#0\x1b\\", []sequence{{0, "\x1bPq#0\x1b\\", seqString}}},
		{"\x1b7\x1b(B", []sequence{{0, "\x1b7", seqEsc}, {2, "\x1b(B", seqEsc}}},
		{"a\rb\x08", []sequence{{1, "\r", seqControl}, {3, "\x08", seqControl}}},
		{"\u009b2J", []sequence{{0, "\u009b", seqControl}}},
		{"\x9b2J", []sequence{{0, "\x9b", seqControl}}},
		{"x\x1b[31", []sequence{{1, "\x1b[31", seqBroken}}},
		{"x\x1b", []sequence{{1, "\x1b", seqBroken}}},
	}
	for _, tt := range tests {
		t.Run(tt.in, func(t *testing.T) {
			got := sequences(tt.in)
			if !equalSequences(got, tt.want) {
				t.Errorf("sequences(%q) = %+v; want %+v", tt.in, got, tt.want)
			}
		})
	}
}

func equalSequences(a, b []sequence) bool {
	if len(a) != len(b) {
		return false
	}

	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}

	return true
}

func TestNoEscapes(t *testing.T) {
	tests := []struct {
		in   string
		want string // substring of the failure message, "" for a pass
	}{
		{"✔ Saved  2 files\n\tindented\n", ""},
		{"ok\n\x1b[32m✔\x1b[0m", `SGR "␛[32m" at byte 3`},
		{"progress\r50%", `control character "␍" at byte 8`},
	}
	for _, tt := range tests {
		t.Run(tt.in, func(t *testing.T) {
			r := &recorder{name: t.Name()}
			ok := NoEscapes(r, tt.in)

			if got := r.failure(); ok != (tt.want == "") || !strings.Contains(got, tt.want) {
				t.Errorf("NoEscapes(%q) = %v with failure %q; want failure containing %q", tt.in, ok, got, tt.want)
			}
		})
	}
}

func TestOnlySGR(t *testing.T) {
	tests := []struct {
		in   string
		want string
	}{
		{"\x1b[38;2;139;140;249m✔\x1b[0m Saved\n\x1b[1m\x1b[4:3mx\x1b[m", ""},
		{"plain", ""},
		{"\x1b[32m✔\x1b[0m\n\x1b[2Kdone", `CSI erase line "␛[2K" at byte 13`},
		{"\x1b[?25l", `CSI reset mode (private mode) "␛[?25l" at byte 0`},
		{"see \x1b]8;;https://pterm.sh\x1b\\docs\x1b]8;;\x1b\\", `OSC 8 hyperlink "␛]8;;https://pterm.sh␛\\" at byte 4`},
		{"\x1b[?2026h", "private mode"},
		{"x\x1b[31", "unterminated escape sequence"},
		{"a\bb", "control character"},
	}
	for _, tt := range tests {
		t.Run(tt.in, func(t *testing.T) {
			r := &recorder{name: t.Name()}
			ok := OnlySGR(r, tt.in)

			if got := r.failure(); ok != (tt.want == "") || !strings.Contains(got, tt.want) {
				t.Errorf("OnlySGR(%q) = %v with failure %q; want failure containing %q", tt.in, ok, got, tt.want)
			}
		})
	}
}

func TestEscapeContext(t *testing.T) {
	r := &recorder{name: t.Name()}
	NoEscapes(r, "first\nab\x1b[Kcd\nlast")

	want := "NoEscapes(out) found CSI erase line \"␛[K\" at byte 8; want plain text\n" +
		"  line 2: ab␛[Kcd\n" +
		"            ^"
	if got := r.failure(); got != want {
		t.Errorf("NoEscapes failure =\n%s\nwant\n%s", got, want)
	}
}
