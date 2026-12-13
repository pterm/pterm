// Command roots shows a tree with several roots, like the commands of a
// CLI.
package main

import "github.com/pterm/pterm"

func main() {
	// Each node of the slice is a root of its own, drawn without a branch
	// line in front, so the commands line up like the help of a CLI.
	pterm.NewTree([]pterm.Node{
		{Text: "doctor", Hint: "check the installation"},
		{Text: "server", Hint: "manage servers", Children: []pterm.Node{
			{Text: "start", Hint: "start a server in the background"},
			{Text: "stop"},
			{Text: "logs", Hint: "follow the log of a server"},
		}},
		{Text: "version"},
	}).Render()
}
