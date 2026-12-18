// Command borders shows the border styles and a tone of a box.
package main

import "github.com/pterm/pterm"

func main() {
	// BorderRounded is the default. Where the output draws ASCII glyphs,
	// as with PTERM_GLYPHS=ascii, every style becomes +, - and |.
	pterm.NewColumns(
		pterm.NewBox("eu-central-1").WithTitle("rounded"),
		pterm.NewBox("eu-west-1").WithTitle("square").WithBorder(pterm.BorderSquare),
		pterm.NewBox("us-east-1").WithTitle("heavy").WithBorder(pterm.BorderHeavy),
		pterm.NewBox("ap-south-1").WithTitle("double").WithBorder(pterm.BorderDouble),
	).WithGap(2).Render()
	pterm.Println()

	// A tone colors only the frame. The title stays bold default text.
	pterm.NewBox("Deployed api 1.4.2 to production").WithTitle("Done").WithTone(pterm.ToneSuccess).Render()
}
