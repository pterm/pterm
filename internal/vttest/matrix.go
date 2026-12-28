package vttest

import (
	"path/filepath"
	"testing"
)

// Color levels for [Variant.Colors], as the number of colors a terminal
// shows.
const (
	NoColor   = 0
	Colors16  = 16
	Colors256 = 256
	TrueColor = 1 << 24
)

// Variant describes one output environment of the snapshot matrix. The
// root package maps it to real output options.
type Variant struct {
	// Name identifies the variant in subtest and golden file names.
	Name string

	// Colors is the color level: NoColor, Colors16, Colors256 or TrueColor.
	Colors int

	// Light is set for a light terminal background.
	Light bool

	// ASCII is set when only ASCII glyphs may be used.
	ASCII bool

	// Width is the terminal width in columns.
	Width int
}

// Variants returns the standard snapshot matrix: truecolor on a dark and on a
// light background, 16 colors, no color, ASCII glyphs and a narrow terminal.
// Every variant not about width is 80 columns wide. The ASCII variant has no
// color, like the dumb terminals that select ASCII glyphs, so its golden file
// shows the glyphs alone.
func Variants() []Variant {
	return []Variant{
		{Name: "truecolor-dark", Colors: TrueColor, Width: 80},
		{Name: "truecolor-light", Colors: TrueColor, Light: true, Width: 80},
		{Name: "256color", Colors: Colors256, Width: 80},
		{Name: "16color", Colors: Colors16, Width: 80},
		{Name: "nocolor", Colors: NoColor, Width: 80},
		{Name: "ascii", Colors: NoColor, ASCII: true, Width: 80},
		{Name: "narrow", Colors: TrueColor, Width: 40},
	}
}

// Matrix renders one case in every variant of [Variants], each as a subtest
// named after the variant, and compares the result with the golden file
// testdata/<TestName>/<name>/<variant>.golden. The files of one case sit in
// one directory, so a review sees every variant of it side by side.
func Matrix(t *testing.T, name string, render func(t *testing.T, v Variant) string) {
	t.Helper()

	dir := goldenRel(t.Name(), name)
	dir = dir[:len(dir)-len(".golden")]

	for _, v := range Variants() {
		t.Run(v.Name, func(t *testing.T) {
			t.Helper()
			defaultGolden().check(t, name+"/"+v.Name, filepath.Join(dir, sanitize(v.Name)+".golden"), render(t, v))
		})
	}
}
