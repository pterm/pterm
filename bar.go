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

	b := c.blocks()
	filled := chart.Cells(fraction, width)

	return c.Sprint(tone, strings.Repeat(b.fill, filled)) + c.Sprint(ToneBorder, strings.Repeat(b.track, width-filled))
}
