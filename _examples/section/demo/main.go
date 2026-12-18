// Command demo shows sections that group the output of a deploy.
package main

import "github.com/pterm/pterm"

func main() {
	// A section indents what it holds by two columns. Content can be any
	// printer, a status rendered with Sprint, or plain text.
	pterm.NewSection("Runtime",
		pterm.NewKeyValue([]pterm.Pair{
			{Key: "Go", Value: "1.27.4"},
			{Key: "Platform", Value: "linux/amd64"},
			{Key: "Config", Value: "~/.config/acme/settings.json"},
		}),
	).WithHint("where this run happens").Render()

	// A section gets a blank line in front of it, unless nothing was
	// printed before. Every other blank line is yours.
	pterm.NewSection("Deploy",
		pterm.Success.Sprint("Built image"),
		pterm.Success.Sprint("Pushed ghcr.io/acme/api:1.4.2"),
		"The rollout starts once the health checks of the new version pass.",
	).Render()
}
