// Command boxed shows a grid of metric boxes: one Columns value per row, all
// with the same widths, so the boxes line up.
package main

import "github.com/pterm/pterm"

func main() {
	// WithExpand makes each box fill its cell of 16 columns.
	pterm.NewColumns(
		pterm.NewBox("Uptime\n99.99%").WithExpand(true),
		pterm.NewBox("Requests\n1.2M/day").WithExpand(true),
		pterm.NewBox("Errors\n0.02%").WithExpand(true),
	).WithWidths(16, 16, 16).WithGap(2).Render()

	pterm.NewColumns(
		pterm.NewBox("Region\neu-central-1").WithExpand(true),
		pterm.NewBox("Version\nv2.4.1").WithExpand(true),
		pterm.NewBox("Build\n#4821").WithExpand(true),
	).WithWidths(16, 16, 16).WithGap(2).Render()
}
