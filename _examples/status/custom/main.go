// Command custom shows statuses of your own: the marks of the glyph table,
// and a mark that is not in it.
package main

import "github.com/pterm/pterm"

func main() {
	// The mark decides the look of a status: its glyph and its tone. For
	// a list of steps that belong together, a pterm.Checklist does the
	// same in one value.
	pterm.NewStatus(pterm.GlyphSuccess).Println("Lint")
	pterm.NewStatus(pterm.GlyphSuccess).WithHint("1,204 passed").Println("Unit tests")
	pterm.NewStatus(pterm.GlyphError).WithHint("2 of 86 failed").Println("Integration tests")
	pterm.NewStatus(pterm.GlyphPending).Println("Deploy")
	pterm.NewStatus(pterm.GlyphSkipped).WithHint("skipped").Println("Smoke tests")

	pterm.Println()

	// A mark that is not in the glyph table, in a tone of the theme.
	starred := pterm.NewStatus(pterm.GlyphInfo).WithMark("★", "*").WithTone(pterm.ToneAccent)
	starred.Println("Pinned to the dashboard")
}
