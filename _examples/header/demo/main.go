// Command demo shows a header that opens the output of a command.
package main

import "github.com/pterm/pterm"

func main() {
	// The badge names the program, the title the command, and the
	// description says in one sentence what it does.
	pterm.NewHeader("deploy").
		WithBadge("acme").
		WithDescription("Roll out a service to a cluster").
		Render()
	pterm.Println()

	pterm.Info.Println("Deploying api 1.4.2 to production")
}
