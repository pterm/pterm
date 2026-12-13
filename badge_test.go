package pterm

import (
	"io"
	"testing"

	"atomicgo.dev/color"
	"github.com/pterm/pterm/internal/vttest"
)

func TestBadgeSnapshots(t *testing.T) {
	snapshot(t, "tones", func(out *Output) {
		out.Println(NewBadge("dry run").WithTone(ToneWarning), Faint("nothing will be written"))
		out.Println(NewBadge("v1.4.2"), NewBadge("stable").WithTone(ToneSuccess), NewBadge("beta").WithTone(ToneInfo),
			NewBadge("failed").WithTone(ToneDanger), NewBadge("draft").WithTone(ToneFaint))
	})
}

func TestBadgeLayout(t *testing.T) {
	tests := []struct {
		name  string
		badge Badge
		level color.Level
		width int
		want  string
	}{
		{"upper case, no padding without color", NewBadge("beta"), color.LevelNone, 80, "BETA"},
		{"padding on the background", NewBadge("beta"), color.Level16, 80, "\x1b[1;7;94m BETA \x1b[22;27;39m"},
		{"a tone", NewBadge("x").WithTone(ToneSuccess), color.LevelTrueColor, 80, "\x1b[1;38;2;8;14;44;48;2;110;223;135m X \x1b[22;39;49m"},
		{"no background without a tone color", NewBadge("x").WithTone(ToneDefault), color.LevelTrueColor, 80, "\x1b[1mX\x1b[22m"},
		{"a neutral badge is reverse video on 16 colors", NewBadge("x").WithTone(ToneFaint), color.Level16, 80, "\x1b[1;7m X \x1b[22;27m"},
		{"one line", NewBadge("a\nb"), color.LevelNone, 80, "A B"},
		{"cut to the width", NewBadge("deprecated"), color.LevelNone, 5, "DEPR…"},
		{"an unknown width cuts nothing", NewBadge("deprecated"), color.LevelNone, 0, "DEPRECATED"},
		{"styled input keeps its escape sequences", NewBadge("\x1b[3mx\x1b[23m"), color.LevelNone, 80, "X"},
		{"the zero Badge", Badge{}, color.Level16, 80, ""},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			c := pinned(io.Discard).WithColorLevel(tt.level).WithWidth(tt.width).Canvas()

			if got := tt.badge.View(c); got != tt.want {
				t.Errorf("View = %q; want %q", got, tt.want)
			}
		})
	}
}

func FuzzBadge(f *testing.F) {
	f.Add("beta", 40)
	f.Add("日本語\x1b[31m\t", 3)
	f.Add("", 0)

	f.Fuzz(func(t *testing.T, label string, width int) {
		width = min(max(width, 0), 120)

		got := NewBadge(label).View(Canvas{}.WithWidth(width))
		vttest.NoEscapes(t, got)

		noControls(t, "fuzz", got)
		fits(t, got, width)
	})
}
