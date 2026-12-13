// Command boxed shows the border styles of a table. Pick a border when a
// table stands alone and should read as one block.
package main

import "github.com/pterm/pterm"

func main() {
	// Options return a copy, so one table serves as the template for all
	// four. Where the output draws ASCII glyphs, as with
	// PTERM_GLYPHS=ascii, every style becomes +, - and |.
	services := pterm.NewTable([][]string{
		{"Name", "Status", "Replicas"},
		{"api", pterm.ToneSuccess.Sprint("running"), "5"},
		{"scheduler", pterm.ToneWarning.Sprint("degraded"), "1"},
	}).WithHeader(true)

	pterm.NewStack(
		services.WithBorder(pterm.BorderRounded),
		services.WithBorder(pterm.BorderSquare),
		services.WithBorder(pterm.BorderHeavy),
		services.WithBorder(pterm.BorderDouble),
	).WithGap(1).Render()
}
