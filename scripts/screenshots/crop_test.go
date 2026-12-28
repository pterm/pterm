package main

import (
	"image"
	"image/color"
	"image/gif"
	"slices"
	"testing"
)

// recording returns a GIF of 100 by 100 pixels: a background, text in the
// second of the 10 pixel rows that start at 20, and a change outside of the
// text column.
func recording() *gif.GIF {
	palette := color.Palette{color.Black, color.White, color.Transparent}
	text := image.NewPaletted(image.Rect(30, 32, 40, 38), palette)
	outside := image.NewPaletted(image.Rect(90, 32, 95, 38), palette)

	for i := range text.Pix {
		text.Pix[i] = 1
	}

	return &gif.GIF{
		Image:    []*image.Paletted{image.NewPaletted(image.Rect(0, 0, 100, 100), palette), text, outside},
		Delay:    []int{5, 7, 11},
		Disposal: []byte{gif.DisposalNone, gif.DisposalNone, gif.DisposalNone},
		Config:   image.Config{Width: 100, Height: 100, ColorModel: palette},
	}
}

func TestCropGIF(t *testing.T) {
	g := recording()

	if err := cropGIF(g, cropSpec{x: 10, width: 60, top: 20, rowHeight: 10, margin: 4}); err != nil {
		t.Fatalf("cropGIF() = %v; want nil", err)
	}

	// Two rows of 10 pixels and a margin of 4 above and below.
	if g.Config.Width != 60 || g.Config.Height != 28 {
		t.Errorf("size = %dx%d; want 60x28", g.Config.Width, g.Config.Height)
	}

	// The frame outside of the column is gone, its time is not.
	if want := []int{5, 18}; !slices.Equal(g.Delay, want) {
		t.Errorf("delays = %v; want %v", g.Delay, want)
	}

	if got, want := g.Image[1].Rect, image.Rect(20, 16, 30, 22); got != want {
		t.Errorf("text frame at %v; want %v", got, want)
	}
}

func TestCropGIFErrors(t *testing.T) {
	blank := recording()
	blank.Image, blank.Delay, blank.Disposal = blank.Image[:1], blank.Delay[:1], blank.Disposal[:1]

	tests := []struct {
		name string
		gif  *gif.GIF
		spec cropSpec
	}{
		{"no text", blank, cropSpec{width: 60, top: 20, rowHeight: 10}},
		{"crop wider than the recording", recording(), cropSpec{x: 10, width: 100, top: 20, rowHeight: 10}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if err := cropGIF(tt.gif, tt.spec); err == nil {
				t.Errorf("cropGIF(%+v) = nil; want an error", tt.spec)
			}
		})
	}
}
