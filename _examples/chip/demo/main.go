// Command demo shows chips, the quiet labels that may repeat on a line, on
// two packages.
package main

import "github.com/pterm/pterm"

func main() {
	// A chip is muted by default; a tone marks the one tag that matters.
	pterm.Println(
		pterm.Bold("acme-cli"),
		pterm.NewChip("go"),
		pterm.NewChip("cli"),
		pterm.NewChip("stable").WithTone(pterm.ToneSuccess),
	)
	pterm.Println(
		pterm.Bold("acme-legacy"),
		pterm.NewChip("go"),
		pterm.NewChip("deprecated").WithTone(pterm.ToneWarning),
		pterm.NewChip("internal").WithTone(pterm.ToneFaint),
	)
}
