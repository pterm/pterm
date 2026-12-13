// Command boxed shows the borders of a table.
package main

import "github.com/pterm/pterm"

func main() {
	rows := [][]string{
		{"Name", "Status", "Replicas"},
		{"api", pterm.ToneSuccess.Sprint("running"), "5"},
		{"scheduler", pterm.ToneWarning.Sprint("degraded"), "1"},
	}

	for _, border := range []pterm.Border{pterm.BorderRounded, pterm.BorderSquare, pterm.BorderHeavy, pterm.BorderDouble} {
		pterm.NewTable(rows).WithHeader(true).WithBorder(border).Render()
	}
}
