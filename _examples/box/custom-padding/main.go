// Command custom-padding shows a box with more room around its content.
// Pick it for a short message that should stand out more than a status
// line.
package main

import "github.com/pterm/pterm"

func main() {
	// One blank row above and below the content, four columns left and right.
	// In a narrow terminal the extra columns give way before the text wraps.
	pterm.NewBox("Deploy finished without errors").WithTitle("api 1.4.2").WithPadding(1, 4).Render()
}
