package pterm

import (
	"strings"

	"github.com/pterm/pterm/internal/chart"
)

// drawBar returns the bar that a [Meter], a progress line and a horizontal
// [BarChart] share: a fill of half-height blocks in tone standing on a
// hairline track in [ToneBorder], width cells long. The fill takes
// round(fraction × width) cells, clamped to the bar; fill and track differ
// in height, so the bar reads without color.
func drawBar(c Canvas, fraction float64, width int, tone Tone) string {
	if width <= 0 {
		return ""
	}

	b := blocksOf(c)
	filled := chart.Cells(fraction, width)

	return c.Sprint(tone, strings.Repeat(b.fill, filled)) + c.Sprint(ToneBorder, strings.Repeat(b.track, width-filled))
}

// A blockSet is the set of block glyphs that draw data: bars, columns,
// tiles and letters. Like the lines, they are not in the [Glyphs] table and
// turn ASCII together with it.
type blockSet struct {
	// fill is the half-height block of a bar or a tile, track the hairline
	// a bar stands on, full the whole block of a column or a letter.
	fill, track, full string

	// upper is the upper half block, the top half of a cell of a pie disc
	// and the end of a column that hangs below the zero line.
	upper string

	// ramp holds the eight heights of a sparkline and the tops of columns,
	// lowest first.
	ramp [8]string

	// heights stand in for the colors of a heatmap on an output with few
	// colors or none, lowest first.
	heights [5]string

	// shades tell the series of a grouped chart apart where colors cannot.
	shades [4]string

	// parts says whether the set draws parts of a cell, the eighths of
	// ramp and the half blocks, which the top of a column and a pie disc
	// need. ASCII draws a cell whole or not at all.
	parts bool
}

// blockSets are the Unicode and the ASCII blocks. ASCII has no half block,
// so a cell is either drawn or empty.
var blockSets = [2]blockSet{
	{
		fill: "▄", track: "▁", full: "█", upper: "▀",
		ramp:    [8]string{"▁", "▂", "▃", "▄", "▅", "▆", "▇", "█"},
		heights: [5]string{"▁", "▂", "▄", "▆", "█"},
		shades:  [4]string{"█", "▓", "▒", "░"},
		parts:   true,
	},
	{
		fill: "=", track: "-", full: "#", upper: "#",
		ramp:    [8]string{"_", ".", ":", "-", "=", "+", "*", "#"},
		heights: [5]string{".", ":", "=", "*", "#"},
		shades:  [4]string{"=", "#", "+", ":"},
	},
}

// blocksOf returns the blocks as the output of c draws them.
func blocksOf(c Canvas) blockSet {
	if c.lk().ascii {
		return blockSets[1]
	}

	return blockSets[0]
}
