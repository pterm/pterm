// Command center shows content centered in the width of the terminal, each
// operand in one piece and line by line. In a pipe the width is unknown and
// nothing moves.
package main

import "github.com/pterm/pterm"

func main() {
	// By default each operand is centered by itself and its lines keep
	// their left edge, which keeps a box or a logo in one piece.
	pterm.NewStack(pterm.NewBox("5 of 5 replicas healthy").WithTitle("Release 1.4.2")).
		WithAlign(pterm.AlignCenter).Render()
	pterm.Println()

	// WithEachLine centers every line by itself, for text.
	pterm.NewStack("Thanks for using api.\nRun api --help to see every command\nor visit the docs.").
		WithAlign(pterm.AlignCenter).WithEachLine(true).Render()
}
