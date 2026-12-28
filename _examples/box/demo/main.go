// Command demo shows boxes around a release note and a table of services.
package main

import "github.com/pterm/pterm"

func main() {
	// A box is as wide as its content and takes its title into the top edge.
	pterm.NewBox("5 of 5 replicas healthy").WithTitle("Release 1.4.2").Render()
	pterm.Println()

	// Pass a printer, not its String: the table is then laid out for the
	// width inside the frame and narrows with the terminal.
	services := pterm.NewTable([][]string{
		{"Service", "State", "Replicas"},
		{"api", pterm.ToneSuccess.Sprint("running"), "5"},
		{"worker", pterm.ToneSuccess.Sprint("running"), "3"},
		{"scheduler", pterm.ToneWarning.Sprint("degraded"), "1"},
	}).WithHeader(true)

	pterm.NewBox(services).WithTitle("Services").WithFooter("3 services").Render()
}
