package pterm_test

import "github.com/pterm/pterm"

func ExampleBox() {
	pterm.NewBox("3 files changed, 1 skipped").WithTitle("Result").Render()
}

func ExampleBox_table() {
	// The table is passed as a Viewer, so it is laid out for the width
	// inside the frame.
	services := pterm.NewTable([][]string{
		{"Service", "State"},
		{"api", "ready"},
		{"worker", "starting"},
	}).WithHeader(true)

	pterm.NewBox(services).
		WithTitle("Services").
		WithPadding(1, 2).
		Render()
}

func ExampleColumns() {
	// Two boxes side by side. Each fills its half of the width.
	before := pterm.NewBox("replicas: 2\nimage: api:1.4").WithTitle("Before").WithExpand(true)
	after := pterm.NewBox("replicas: 3\nimage: api:1.5").WithTitle("After").WithExpand(true).WithTone(pterm.ToneSuccess)

	pterm.NewColumns(before, after).WithEqualWidth(true).Render()
}

func ExampleColumns_widths() {
	// A sidebar of 24 columns; the body takes the rest.
	sidebar := pterm.NewList([]string{"Overview", "Deployments", "Settings"})
	body := pterm.NewParagraph("Deployments roll out one replica at a time and stop at the first failed health check.")

	pterm.NewColumns(sidebar, body).WithWidths(24).Render()
}

func ExampleStack() {
	// Several printers as one value, one blank line apart.
	report := pterm.NewStack(
		pterm.Success.Sprint("Deployed api 1.4.2"),
		pterm.NewTable([][]string{{"Replica", "State"}, {"api-1", "ready"}}).WithHeader(true),
	).WithGap(1)

	report.Render()
	// Output:
	// ✓ Deployed api 1.4.2
	//
	// REPLICA   STATE
	// ───────────────
	// api-1     ready
}

func ExampleStack_WithAlign() {
	// Center a block. WithEachLine centers every line by itself.
	pterm.NewStack(
		pterm.NewBigText("PTerm"),
		pterm.Muted("pretty terminal output"),
	).WithAlign(pterm.AlignCenter).WithEachLine(true).Render()
}
