package layout

import (
	"strings"
	"testing"
)

var (
	benchASCII  = strings.Repeat("The quick brown fox jumps over the lazy dog. ", 20)
	benchCJK    = strings.Repeat("日本語のテキストを折り返す。", 20)
	benchStyled = strings.Repeat(red+"The quick "+bold+"brown"+reset+" fox "+link("https://pterm.sh", "jumps")+" over the lazy dog. ", 20)
	benchEmoji  = strings.Repeat("👩‍👩‍👧 family 🇩🇪 flag ❤️ heart cafe\u0301 ", 20)
)

var benchInputs = []struct {
	name string
	s    string
}{
	{"ascii", benchASCII},
	{"cjk", benchCJK},
	{"styled", benchStyled},
	{"emoji", benchEmoji},
}

var sink string

func BenchmarkWidth(b *testing.B) {
	for _, in := range benchInputs {
		b.Run(in.name, func(b *testing.B) {
			b.SetBytes(int64(len(in.s)))

			n := 0
			for b.Loop() {
				n += Ruler{}.Width(in.s)
			}

			_ = n
		})
	}
}

func BenchmarkWrap(b *testing.B) {
	for _, in := range benchInputs {
		b.Run(in.name, func(b *testing.B) {
			b.SetBytes(int64(len(in.s)))

			for b.Loop() {
				sink = Ruler{}.Wrap(in.s, 60, CollapseSpaces)
			}
		})
	}
}

func BenchmarkTruncate(b *testing.B) {
	for _, in := range benchInputs {
		b.Run(in.name, func(b *testing.B) {
			b.SetBytes(int64(len(in.s)))

			for b.Loop() {
				sink = Ruler{}.Truncate(in.s, 60, "…", End)
			}
		})
	}
}

func BenchmarkPad(b *testing.B) {
	line := red + "status" + reset + " 日本語 ok"

	for b.Loop() {
		sink = Ruler{}.Pad(line, 40, Start)
	}
}

// BenchmarkGradient measures a line that changes its color with every
// character and never closes one, which is the worst case for style tracking.
func BenchmarkGradient(b *testing.B) {
	line := gradient(32000)

	b.Run("wrap", func(b *testing.B) {
		b.SetBytes(int64(len(line)))

		for b.Loop() {
			sink = Ruler{}.Wrap(line, 80, KeepSpaces)
		}
	})

	b.Run("truncate", func(b *testing.B) {
		b.SetBytes(int64(len(line)))

		for b.Loop() {
			sink = Ruler{}.Truncate(line, 80, "…", Center)
		}
	})

	b.Run("pad", func(b *testing.B) {
		b.SetBytes(int64(len(line)))

		for b.Loop() {
			sink = Ruler{}.Pad(line, 80, Start)
		}
	})
}
