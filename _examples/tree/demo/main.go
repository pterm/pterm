// Command demo shows a tree of the files of a project, with hints.
package main

import "github.com/pterm/pterm"

func main() {
	// The root is bold, the branch lines are quiet, and a hint follows an
	// entry in the faint tone.
	pterm.NewTree([]pterm.Node{{
		Text: "api",
		Children: []pterm.Node{
			{Text: "cmd", Children: []pterm.Node{{Text: "server", Hint: "main package"}}},
			{Text: "internal", Children: []pterm.Node{
				{Text: "http", Hint: "handlers and middleware"},
				{Text: "store", Hint: "postgres access"},
			}},
			{Text: "go.mod"},
			{Text: "README.md"},
		},
	}}).Render()
}
