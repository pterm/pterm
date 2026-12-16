package main

import (
	"errors"
	"flag"
	"image"
	"image/color"
	"image/gif"
	"os"
)

// A cropSpec says which part of a recording stays: a column of a fixed
// width, and the rows from the first one to the last one with text.
type cropSpec struct {
	x, width  int // the left edge and the width of the column
	top       int // where the first row starts
	rowHeight int
	margin    int // blank pixels above the first and below the last row
}

func cropCommand(args []string) error {
	var spec cropSpec

	flags := flag.NewFlagSet("crop", flag.ExitOnError)
	in := flags.String("in", "", "GIF to read")
	out := flags.String("out", "", "GIF to write")
	flags.IntVar(&spec.x, "x", 0, "left edge of the crop in pixels")
	flags.IntVar(&spec.width, "width", 0, "width of the crop in pixels")
	flags.IntVar(&spec.top, "top", 0, "top edge of the first text row in pixels")
	flags.IntVar(&spec.rowHeight, "row-height", 0, "height of a text row in pixels")
	flags.IntVar(&spec.margin, "margin", 0, "pixels to keep above and below the text")

	if err := flags.Parse(args); err != nil {
		return err
	}

	if spec.width <= 0 || spec.rowHeight <= 0 {
		return errors.New("crop needs -width and -row-height")
	}

	source, err := os.Open(*in)
	if err != nil {
		return err
	}
	defer source.Close() //nolint:errcheck // only read from

	recording, err := gif.DecodeAll(source)
	if err != nil {
		return err
	}

	if err := cropGIF(recording, spec); err != nil {
		return err
	}

	target, err := os.Create(*out)
	if err != nil {
		return err
	}

	return errors.Join(gif.EncodeAll(target, recording), target.Close())
}

// cropGIF cuts g down to spec in place. It cuts the stored frames, which
// hold only what changed, and never draws a full frame for each of them: the
// full frames of a minute of recording need several gigabytes.
func cropGIF(g *gif.GIF, spec cropSpec) error {
	bottom := textBottom(g.Image)
	if bottom <= spec.top {
		return errors.New("the recording shows no text")
	}

	rows := (bottom - spec.top + spec.rowHeight - 1) / spec.rowHeight
	area := image.Rect(spec.x, spec.top-spec.margin, spec.x+spec.width, spec.top+rows*spec.rowHeight+spec.margin)

	if canvas := image.Rect(0, 0, g.Config.Width, g.Config.Height); !area.In(canvas) {
		return errors.New("the crop is larger than the recording")
	}

	kept := 0

	for i, frame := range g.Image {
		part := frame.Rect.Intersect(area)
		if part.Empty() && kept > 0 {
			// Nothing changes in the area, so the frame before stays longer.
			g.Delay[kept-1] += g.Delay[i]

			continue
		}

		cut, ok := frame.SubImage(part).(*image.Paletted)
		if !ok || part.Empty() {
			return errors.New("the first frame of the recording does not cover the crop")
		}

		cut.Rect = part.Sub(area.Min)
		g.Image[kept], g.Delay[kept], g.Disposal[kept] = cut, g.Delay[i], g.Disposal[i]
		kept++
	}

	g.Image, g.Delay, g.Disposal = g.Image[:kept], g.Delay[:kept], g.Disposal[:kept]
	g.Config.Width, g.Config.Height = area.Dx(), area.Dy()

	return nil
}

// textBottom returns the lowest edge of anything that differs from the
// background in any frame. The background is the color of a corner, which a
// terminal window never writes to.
func textBottom(frames []*image.Paletted) int {
	background := frames[0].At(3, 3)
	bottom := 0

	for _, frame := range frames {
		var text [256]bool
		for i, c := range frame.Palette {
			text[i] = differs(c, background)
		}

		for y := frame.Rect.Max.Y - 1; y >= max(bottom, frame.Rect.Min.Y); y-- {
			row := frame.Pix[frame.PixOffset(frame.Rect.Min.X, y):][:frame.Rect.Dx()]
			if hasText(row, &text) {
				bottom = y + 1

				break
			}
		}
	}

	return bottom
}

func hasText(row []uint8, text *[256]bool) bool {
	for _, index := range row {
		if text[index] {
			return true
		}
	}

	return false
}

// differs reports whether c is visible and not background. The encoder of
// the recording dithers, so a color close to the background counts as it.
func differs(c, background color.Color) bool {
	const tolerance = 0xffff * 8 / 100

	r, g, b, a := c.RGBA()
	if a == 0 {
		return false
	}

	br, bg, bb, _ := background.RGBA()

	return distance(r, br) > tolerance || distance(g, bg) > tolerance || distance(b, bb) > tolerance
}

func distance(a, b uint32) uint32 {
	return max(a, b) - min(a, b)
}
