// Command fit shows what a table gives up when it is too wide: which column
// shrinks from which end, and which column goes first.
package main

import "github.com/pterm/pterm"

func main() {
	table := pterm.NewTable([][]string{
		{"Kind", "Target", "Size", "Why"},
		{"link", "~/.config/acme/profiles/production/settings.json", "1.2 kB", "The file moved to the shared config in the last release."},
		{"copy", "~/.local/share/acme/cache/index.db", "48 MB", "Rebuilt from the registry."},
		{"skip", "~/.cache/acme/tmp", "0 B", "Nothing to do."},
	}).
		WithHeader(true).
		WithColumnShrink(1, pterm.ShrinkStart). // a path keeps its end
		WithColumnOptional(3, true)             // the first column to go

	for _, width := range []int{120, 72, 48, 30} {
		pterm.Println(pterm.Faint(width, " columns"))
		table.WithWidth(width).Render()
		pterm.Println()
	}
}
