// Command title shows the three places for the title and the footer of a
// box: left, center and right of their edge.
package main

import "github.com/pterm/pterm"

func main() {
	// Options return a copy, so one box serves as the template for all three.
	rollout := pterm.NewBox("Rolled out to 5 of 5 replicas").WithTitle("api 1.4.2").WithFooter("2m 9s")

	pterm.NewStack(
		rollout,
		rollout.WithTitleAlign(pterm.AlignCenter),
		rollout.WithTitleAlign(pterm.AlignRight),
	).WithGap(1).Render()
}
