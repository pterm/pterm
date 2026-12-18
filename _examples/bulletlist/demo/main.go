// Command demo shows a nested bullet list with a hint and an item that wraps.
package main

import "github.com/pterm/pterm"

func main() {
	// Each level has its own bullet. A long item wraps under its text.
	pterm.NewListFromNodes([]pterm.Node{
		{Text: "Build the image"},
		{Text: "Run the migrations", Children: []pterm.Node{
			{Text: "schema first"},
			{Text: "then data", Children: []pterm.Node{{Text: "in batches of 500"}}},
		}},
		{Text: "Replace the replicas one at a time and wait for each to report healthy", Hint: "about 4 minutes"},
	}).Render()
}
