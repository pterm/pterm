package pterm_test

import "github.com/pterm/pterm"

func ExampleBox() {
	pterm.NewBox("3 files changed, 1 skipped").WithTitle("Result").Render()

	// Output:
	// ╭─ Result ───────────────────╮
	// │ 3 files changed, 1 skipped │
	// ╰────────────────────────────╯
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

	// Output:
	// ╭─ Services ───────────╮
	// │                      │
	// │  SERVICE   STATE     │
	// │  ──────────────────  │
	// │  api       ready     │
	// │  worker    starting  │
	// │                      │
	// ╰──────────────────────╯
}

func ExampleBox_WithFooter() {
	// Title and footer sit in the edges; WithTitleAlign moves both.
	pterm.NewBox("Rolled out to 5 of 5 replicas").
		WithTitle("api 1.4.2").
		WithFooter("2m 9s").
		WithTitleAlign(pterm.AlignRight).
		Render()

	// Output:
	// ╭─────────────────── api 1.4.2 ─╮
	// │ Rolled out to 5 of 5 replicas │
	// ╰─────────────────────── 2m 9s ─╯
}

func ExampleColumns() {
	// Two boxes side by side. Each fills its half of the width.
	before := pterm.NewBox("replicas: 2\nimage: api:1.4").WithTitle("Before").WithExpand(true)
	after := pterm.NewBox("replicas: 3\nimage: api:1.5").WithTitle("After").WithExpand(true).WithTone(pterm.ToneSuccess)

	pterm.NewColumns(before, after).WithEqualWidth(true).Render()

	// Output:
	// ╭─ Before ───────────────────────────╮    ╭─ After ────────────────────────────╮
	// │ replicas: 2                        │    │ replicas: 3                        │
	// │ image: api:1.4                     │    │ image: api:1.5                     │
	// ╰────────────────────────────────────╯    ╰────────────────────────────────────╯
}

func ExampleColumns_widths() {
	// A sidebar of 24 columns; the body takes the rest and wraps there.
	sidebar := "Overview\nDeployments\nSettings"
	body := "Deployments roll out one replica at a time and stop at the first failed health check, so a broken image never reaches every replica."

	pterm.NewColumns(sidebar, body).WithWidths(24).Render()

	// Output:
	// Overview                    Deployments roll out one replica at a time and stop
	// Deployments                 at the first failed health check, so a broken image
	// Settings                    never reaches every replica.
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
	// Center a logo and a line under it in a box of 40 columns. Each
	// operand is centered by itself and keeps its shape.
	logo := "█▀█ ▀█▀ █▀▀ █▀█ █▀▄▀█\n█▀▀  █  ██▄ █▀▄ █ ▀ █"

	banner := pterm.NewStack(
		logo,
		pterm.Muted("pretty terminal output"),
	).WithAlign(pterm.AlignCenter)

	pterm.NewBox(banner).WithExpand(true).WithWidth(40).Render()

	// Output:
	// ╭──────────────────────────────────────╮
	// │        █▀█ ▀█▀ █▀▀ █▀█ █▀▄▀█         │
	// │        █▀▀  █  ██▄ █▀▄ █ ▀ █         │
	// │        pretty terminal output        │
	// ╰──────────────────────────────────────╯
}
