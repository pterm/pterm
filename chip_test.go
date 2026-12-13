package pterm

import (
	"io"
	"testing"

	"atomicgo.dev/color"
	"github.com/pterm/pterm/internal/vttest"
)

func TestChipSnapshots(t *testing.T) {
	snapshot(t, "tones", func(out *Output) {
		out.Println(NewChip("go"), NewChip("cli").WithTone(ToneAccent), NewChip("stable").WithTone(ToneSuccess),
			NewChip("deprecated").WithTone(ToneWarning), NewChip("internal").WithTone(ToneFaint))
	})
}

func TestChipLayout(t *testing.T) {
	tests := []struct {
		name  string
		chip  Chip
		level color.Level
		width int
		want  string
	}{
		{"brackets around the label", NewChip("go"), color.LevelNone, 80, "[go]"},
		{"faint brackets, muted label", NewChip("go"), color.Level16, 80, "\x1b[2m[\x1b[22mgo\x1b[2m]\x1b[22m"},
		{"a tone", NewChip("go").WithTone(ToneSuccess), color.Level16, 80, "\x1b[2m[\x1b[22m\x1b[32mgo\x1b[39m\x1b[2m]\x1b[22m"},
		{"one line", NewChip("a\nb"), color.LevelNone, 80, "[a b]"},
		{"the label is cut inside the brackets", NewChip("deprecated"), color.LevelNone, 6, "[dep…]"},
		{"a label that fits exactly", NewChip("depr"), color.LevelNone, 6, "[depr]"},
		{"a wide label is cut inside the brackets", NewChip("日本語"), color.LevelNone, 6, "[日…]"},
		{"a canvas of one cell", NewChip("go"), color.LevelNone, 1, "…"},
		{"an empty label", NewChip(""), color.LevelNone, 80, ""},
		{"a label of control characters only", NewChip("\a\x1b[2K"), color.LevelNone, 80, ""},
		{"the zero Chip", Chip{}, color.LevelNone, 80, ""},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			c := pinned(io.Discard).WithColorLevel(tt.level).WithWidth(tt.width).Canvas()

			if got := tt.chip.View(c); got != tt.want {
				t.Errorf("View = %q; want %q", got, tt.want)
			}
		})
	}
}

func FuzzChip(f *testing.F) {
	f.Add("go", 40)
	f.Add("日本語\x1b[31m\t", 3)
	f.Add("", 0)

	f.Fuzz(func(t *testing.T, label string, width int) {
		width = min(max(width, 0), 120)

		got := NewChip(label).View(Canvas{}.WithWidth(width))
		vttest.NoEscapes(t, got)

		noControls(t, "fuzz", got)
		fits(t, got, width)
	})
}
