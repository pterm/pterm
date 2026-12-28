// Command colored shows big text that takes its colors from styled text.
// Pick it to set one letter or word of a logo apart.
package main

import "github.com/pterm/pterm"

func main() {
	// Each big letter takes the color of the character it stands for;
	// letters without a color of their own are in the primary tone.
	pterm.NewBigText(pterm.Accent("P") + pterm.Primary("Term")).Render()
}
