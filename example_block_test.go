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

	// Output:
	// Runtime  where this run happens
	//   Go         1.27.4
	//   Platform   linux/amd64
}

func ExampleSection_nested() {
	// A section inside a section is a second-level heading, two columns
	// further in.
	pterm.NewSection("Services",
		pterm.NewSection("api", pterm.NewList([]string{"5 of 5 replicas ready"})),
		pterm.NewSection("scheduler", pterm.NewList([]string{"1 of 3 replicas ready"})),
	).Render()

	// Output:
	// Services
	//   api
	//     • 5 of 5 replicas ready
	//
	//   scheduler
	//     • 1 of 3 replicas ready
}

func ExampleNewSection() {
	// Content of any kind: text, statuses, printers.
	pterm.NewSection("Deploy",
		"Rolled out api 1.4.2 to production.",
		pterm.Success.Sprint("5 of 5 replicas healthy"),
		pterm.NewSection("Replicas", pterm.NewTable([][]string{
			{"api-7d9f8", "ready"},
			{"api-2xk4p", "ready"},
		})),
	).WithHint("production").Render()

	// Output:
	// Deploy  production
	//   Rolled out api 1.4.2 to production.
	//   ✓ 5 of 5 replicas healthy
	//
	//   Replicas
	//     api-7d9f8   ready
	//     api-2xk4p   ready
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
		WithHint("Run acme clean --dry-run to see what goes").
		Render()

	// Output:
	// ┃ ▲ Heads up
	// ┃ This removes 3 caches and cannot be undone.
	// ┃ → Run acme clean --dry-run to see what goes
}

func ExampleNewCalloutFromError() {
	err := fmt.Errorf("read config: %w", errors.New("permission denied"))

	// The error block as a Viewer, here inside a section.
	pterm.NewSection("Startup",
		pterm.NewCalloutFromError(err).WithHint("Run the command again with sudo"),
	).Render()

	// Output:
	// Startup
	//   ┃ ✗ Error
	//   ┃ read config
	//   ┃ → Run the command again with sudo
	//   ┃ caused by: permission denied
}

func ExampleEmptyState() {
	pterm.NewEmptyState("No deployments yet").
		WithHint("Create the first one with acme deploy <service>").
		Render()

	// Output:
	// ○ No deployments yet
	//   Create the first one with acme deploy <service>
}
