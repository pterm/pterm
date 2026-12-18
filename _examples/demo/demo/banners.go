package main

import (
	"fmt"
	"strings"

	"github.com/pterm/pterm"
)

// A part is one chapter as its banner shows it.
type part struct {
	title    string
	printers []string // the printers that the chapter shows
}

var parts = []part{
	{"Prompts", []string{"Input", "Select", "MultiSelect", "NumberInput", "Confirm"}},
	{"Live printers", []string{"Spinner", "Progress", "Error", "Flow"}},
	{"Data and layout", []string{"KeyValue", "Table", "Checklist", "Tree", "Definitions", "Columns", "Box", "Callout", "Badge"}},
	{"Charts", []string{"Area", "Meter", "Sparkline", "BarChart", "PieChart", "Heatmap"}},
	{"Status and logs", []string{"Info", "Success", "Warning", "Debug", "LogHandler", "Inspect"}},
	{"End of a run", []string{"Continue", "Summary"}},
}

// bannerCols is the width of the banner that opens a chapter.
const bannerCols = 80

// banner returns the opening of chapter number n, which counts from 0.
// The number is on the left in the letters of the logo. The title, the
// note and the printers of the chapter are on the right.
func banner(n int, note string) pterm.Viewer {
	p := parts[n]

	// A terminal has one font size. Capitals with spaces between them
	// make a line look bigger than the text around it.
	title := strings.Join(strings.Split(strings.ToUpper(p.title), ""), " ")

	// Columns puts the two halves side by side. The box has the same
	// width in every chapter, so the banner does not change its size.
	return pterm.NewStack(
		pterm.NewBox(pterm.NewColumns(
			pterm.NewBigText(fmt.Sprintf("%02d", n+1)).WithGradient(pterm.TonePrimary, pterm.ToneAccent),
			pterm.NewStack(
				pterm.Bold(pterm.Primary(title)),
				note,
				"",
				pterm.Faint("Printers")+"  "+pterm.Accent(strings.Join(p.printers, ", ")),
			),
		)).
			WithTone(pterm.ToneAccent).
			WithFooter(dots(n)).
			WithPadding(1, 3).
			WithExpand(true).
			WithWidth(bannerCols),
	).WithAlign(pterm.AlignCenter)
}

// dots returns one dot for each chapter. The chapters before number n are
// green, and chapter n has the accent color.
func dots(n int) string {
	out := make([]string, 0, len(parts))

	for i := range parts {
		switch {
		case i < n:
			out = append(out, paint(pterm.ToneSuccess, "●"))
		case i == n:
			out = append(out, pterm.Accent("●"))
		default:
			out = append(out, pterm.Faint("○"))
		}
	}

	return strings.Join(out, " ")
}
