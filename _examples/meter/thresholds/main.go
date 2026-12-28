// Command thresholds shows meters that change their tone as they fill up:
// the build minutes that three teams used of their monthly quota. Pick them
// when a full meter means trouble.
package main

import "github.com/pterm/pterm"

func main() {
	// Thresholds are options, because a full meter is not always bad. Below
	// them the fill is green, from 75 percent on yellow and from 90 percent
	// on red. Without colors the percentage still tells the story.
	pterm.NewMeter(1020, 3000).WithLabel("web").WithWarningAt(0.75).WithDangerAt(0.9).
		WithHint("1,020 of 3,000 minutes").Render()

	pterm.NewMeter(2430, 3000).WithLabel("api").WithWarningAt(0.75).WithDangerAt(0.9).
		WithHint("2,430 of 3,000 minutes").Render()

	pterm.NewMeter(2880, 3000).WithLabel("ios").WithWarningAt(0.75).WithDangerAt(0.9).
		WithHint("2,880 of 3,000 minutes").Render()
}
