// Command ordered shows a numbered list. Pick it for steps that must happen
// in order.
package main

import "github.com/pterm/pterm"

func main() {
	// Numbers line up on their periods, and nested items count per level.
	pterm.NewListFromNodes([]pterm.Node{
		{Text: "Install the CLI"},
		{Text: "Sign in", Children: []pterm.Node{
			{Text: "Open the link it prints"},
			{Text: "Confirm the code"},
		}},
		{Text: "Create a project"},
		{Text: "Connect the repository"},
		{Text: "Set the environment variables"},
		{Text: "Pick a region"},
		{Text: "Choose the instance size"},
		{Text: "Review the plan"},
		{Text: "Deploy"},
		{Text: "Open the dashboard", Hint: "acme open"},
	}).WithOrdered(true).Render()
}
