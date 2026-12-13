// Command demo shows a definition list, the layout of the flags in help
// output.
package main

import "github.com/pterm/pterm"

func main() {
	// Each description wraps inside its own column, at 80 columns at most.
	// On a narrow terminal, where the terms leave less than 24 columns, the
	// descriptions move below their terms.
	pterm.NewDefinitions([]pterm.Pair{
		{Key: "--env <name>", Value: "Environment to deploy to. Defaults to the one named in acme.toml."},
		{Key: "--replicas <n>", Value: "Number of instances to run. The rollout replaces them one at a time, so a single replica means a short gap in service."},
		{Key: "-y, --yes", Value: "Answer every confirmation with yes."},
	}).Render()
}
