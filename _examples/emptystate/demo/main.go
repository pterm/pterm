// Command demo shows an empty state: what a list command prints when there
// is nothing to list.
package main

import "github.com/pterm/pterm"

func main() {
	// Print an empty state instead of nothing, and tell the reader the
	// next step. The command keeps its style inside the faint hint.
	pterm.NewEmptyState("No deployments yet").
		WithHint("Create the first one with " + pterm.Code("acme deploy <service>")).
		Render()
}
