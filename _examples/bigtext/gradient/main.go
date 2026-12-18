// Command gradient shows big text colored with a gradient from the left
// edge to the right.
package main

import "github.com/pterm/pterm"

func main() {
	// The gradient replaces the colors of the text. At 16 colors each
	// column takes the nearest tone, and without colors the letters print
	// plain.
	pterm.NewBigText("Deploy").WithGradient(pterm.TonePrimary, pterm.ToneAccent).Render()
}
