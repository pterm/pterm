package pterm_test

import (
	"errors"
	"fmt"

	"github.com/pterm/pterm"
)

func ExampleHeader() {
	pterm.NewHeader("deploy").
		WithBadge("ACME").
		WithDescription("Roll out a service to a cluster").
		Render()

	// Output:
	// ACME  deploy  Roll out a service to a cluster
	// ────────────────────────────────────────────────────────────────────────────────
}

func ExampleSection() {
	pterm.NewSection("Runtime",
		pterm.NewKeyValue([]pterm.Pair{
			{Key: "Go", Value: "1.27.4"},
			{Key: "Platform", Value: "linux/amd64"},
		}),
	).WithHint("where this run happens").Render()
}

func ExampleSection_nested() {
	// A section inside a section is a second-level heading, two columns
	// further in.
	pterm.NewSection("Services",
		pterm.NewSection("api", pterm.NewList([]string{"5 of 5 replicas ready"})),
		pterm.NewSection("scheduler", pterm.NewList([]string{"1 of 3 replicas ready"})),
	).Render()
}

func ExampleRule() {
	pterm.NewRule().WithTitle("Results").WithWidth(40).Render()

	// Output:
	// ── Results ─────────────────────────────
}

func ExampleCallout() {
	pterm.NewCallout("This removes 3 caches and cannot be undone.").
		WithTitle("Heads up").
		WithTone(pterm.ToneWarning).
		Render()
}

func ExampleNewCalloutFromError() {
	err := fmt.Errorf("read config: %w", errors.New("permission denied"))

	// The error block as a Viewer, here inside a section.
	pterm.NewSection("Startup",
		pterm.NewCalloutFromError(err).WithHint("Run the command again with sudo"),
	).Render()
}

func ExampleEmptyState() {
	pterm.NewEmptyState("No deployments yet").
		WithHint("Create the first one with acme deploy <service>").
		Render()
}
