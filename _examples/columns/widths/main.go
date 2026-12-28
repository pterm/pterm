// Command widths shows a sidebar of fixed width next to a body that takes
// the rest of the terminal. Pick it when one column must not move.
package main

import "github.com/pterm/pterm"

func main() {
	sidebar := pterm.NewBox("Overview\nDeployments\nSettings").WithExpand(true)
	body := "Deployments roll out one replica at a time and stop at the first failed health check, " +
		"so a broken image never reaches every replica. A rollback takes the last healthy image."

	// The sidebar keeps 20 columns; the body wraps in what is left. A cell
	// without a fixed width stays as wide as its content needs.
	pterm.NewColumns(sidebar, body).WithWidths(20).Render()
}
