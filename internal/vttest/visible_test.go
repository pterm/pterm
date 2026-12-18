package vttest

import "testing"

func TestVisible(t *testing.T) {
	tests := []struct {
		in, want string
	}{
		{"plain text", "plain text"},
		{"a\nb", "a\nb"},
		{"\x1b[1mbold\x1b[0m", "␛[1mbold␛[0m"},
		{"\r\t\a\b\x00", "␍␉␇␈␀"},
		{"\x7f", "␡"},
		{"\u009b2J", `\u009b2J`},
		{"\xff\xfe", `\xff\xfe`},
		{"✔ 中文 🙂", "✔ 中文 🙂"},
		{"␛ stays", "␛ stays"},
	}
	for _, tt := range tests {
		t.Run(tt.in, func(t *testing.T) {
			if got := Visible(tt.in); got != tt.want {
				t.Errorf("Visible(%q) = %q; want %q", tt.in, got, tt.want)
			}

			if got := Visible(Visible(tt.in)); got != tt.want {
				t.Errorf("Visible(Visible(%q)) = %q; want %q", tt.in, got, tt.want)
			}
		})
	}
}
