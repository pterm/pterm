// Command customized shows one paragraph at several widths of its own. Pick
// a width when text reads better narrower than the terminal.
package main

import "github.com/pterm/pterm"

func main() {
	// Styled words, here a command, keep their style across line breaks.
	notes := "Release 1.4.2 moves the cache to the shared config directory. " +
		"Run " + pterm.Code("acme migrate") + " once after the update; it copies the old cache and removes it."

	for _, width := range []int{60, 40, 24} {
		pterm.Println(pterm.Faint(width, " columns"))

		// WithWidth holds in a pipe too, but never makes the paragraph
		// wider than the terminal.
		pterm.NewParagraph(notes).WithWidth(width).Render()
		pterm.Println()
	}
}
