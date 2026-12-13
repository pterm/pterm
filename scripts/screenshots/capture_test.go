//go:build linux || darwin

package main

import (
	"strings"
	"testing"
	"time"
)

// TestCaptureAltScreen checks that a frame of the alternate screen never
// stands in for the final screen: the terminal shows the main screen again
// once the program switched back.
func TestCaptureAltScreen(t *testing.T) {
	tests := []struct {
		name    string
		script  string
		want    string
		notWant string
	}{
		{"main screen kept", `printf 'kept\n\033[?1049hframe'; sleep 0.2; printf '\033[?1049l'`, "kept", "frame"},
		{"alternate screen only", `printf '\033[?1049hframe'; sleep 0.2; printf '\033[?1049l'`, "", "frame"},
		{"cleared main screen", `printf 'page\n'; sleep 0.2; printf '\033[2J\033[H'`, "page", ""},
	}

	p, err := lookupPalette("dark")
	if err != nil {
		t.Fatal(err)
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, _, _, err := capture([]string{"sh", "-c", tt.script}, p, 40, 10, 10*time.Second, nil, true)
			if err != nil {
				t.Skipf("no pty: %v", err)
			}

			plain := stripStyles(got)
			if tt.want != "" && !strings.Contains(plain, tt.want) || tt.want == "" && strings.TrimSpace(plain) != "" {
				t.Errorf("capture(%q) = %q; want %q", tt.script, plain, tt.want)
			}

			if tt.notWant != "" && strings.Contains(plain, tt.notWant) {
				t.Errorf("capture(%q) = %q; want no %q", tt.script, plain, tt.notWant)
			}
		})
	}
}

// stripStyles drops the SGR sequences of rendered lines.
func stripStyles(s string) string {
	var b strings.Builder

	for len(s) > 0 {
		i := strings.Index(s, "\x1b[")
		if i < 0 {
			b.WriteString(s)

			break
		}

		b.WriteString(s[:i])

		j := strings.IndexByte(s[i:], 'm')
		if j < 0 {
			break
		}

		s = s[i+j+1:]
	}

	return b.String()
}
