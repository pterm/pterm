package main

import "testing"

func TestRedraws(t *testing.T) {
	tests := []struct {
		name   string
		chunks []string
		want   bool
	}{
		{"plain lines", []string{"one\r\n", "two\r\n"}, false},
		{"colors and erase", []string{"\x1b[38;5;2mok\x1b[0m\x1b[K\r\n"}, false},
		{"cursor up", []string{"frame\r\n\x1b[1A\x1b[J"}, true},
		{"cursor up without a count", []string{"\x1b[A"}, true},
		{"previous line", []string{"\x1b[3F"}, true},
		{"split between reads", []string{"frame\x1b[", "2A"}, true},
		{"down and right only", []string{"\x1b[2B\x1b[4C"}, false},
		{"spinner line", []string{"\x1b[?25l⠋ Working\r\x1b[J⠙ Working"}, true},
		{"erase after a newline", []string{"done\r\n\x1b[K"}, false},
	}

	for _, tt := range tests {
		var m redraws
		for _, c := range tt.chunks {
			m.scan([]byte(c))
		}

		if m.seen != tt.want {
			t.Errorf("redraws.scan(%q) seen = %v; want %v", tt.chunks, m.seen, tt.want)
		}
	}
}
