// Command demo shows badges, short labels on a filled background.
package main

import "github.com/pterm/pterm"

func main() {
	// One badge per line is enough to catch the eye. A badge is a Viewer,
	// so it goes into Println like any other operand. Println puts one
	// space between operands; the leading space of the note makes the two
	// that PTerm puts in front of a hint.
	pterm.Println(pterm.NewBadge("dry run").WithTone(pterm.ToneWarning), pterm.Faint(" nothing will be written"))
	pterm.Println()

	// The tones side by side, for this example only: labels that repeat on
	// a line are chips in a real tool. Without colors a badge prints as its
	// label in capitals.
	pterm.Println(
		pterm.NewBadge("v1.4.2"),
		pterm.NewBadge("stable").WithTone(pterm.ToneSuccess),
		pterm.NewBadge("beta").WithTone(pterm.ToneInfo),
		pterm.NewBadge("failed").WithTone(pterm.ToneDanger),
		pterm.NewBadge("draft").WithTone(pterm.ToneFaint),
	)
}
