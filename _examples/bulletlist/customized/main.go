// Command customized shows a list with a bullet and a tone of its own. Pick
// it to match the bullets to the look of a tool.
package main

import "github.com/pterm/pterm"

func main() {
	// A bullet of your own needs an ASCII form for terminals without
	// Unicode.
	pterm.NewList([]string{
		"Pull the image",
		"Stop the old container",
		"Start the new one",
	}).WithBullet("→", "->").WithTone(pterm.ToneAccent).Render()
}
