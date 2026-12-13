// Command thresholds shows sparklines on a fixed scale, each column toned by
// its own level: the CPU load of three hosts over the last 16 minutes. Pick
// it to compare hosts and to make a spike stand out.
package main

import (
	"fmt"

	"github.com/pterm/pterm"
)

func main() {
	hosts := []struct {
		name string
		load []float64
	}{
		{"cache", []float64{22, 25, 31, 28, 35, 41, 38, 36, 33, 30, 29, 27, 31, 34, 30, 28}},
		{"web-1", []float64{48, 52, 61, 77, 82, 79, 71, 66, 60, 58, 55, 63, 70, 74, 69, 64}},
		{"web-2", []float64{51, 57, 68, 85, 93, 97, 91, 88, 80, 76, 83, 90, 95, 92, 89, 94}},
	}

	for _, host := range hosts {
		// A fixed scale from 0 to 100 percent makes the hosts comparable;
		// without it each line scales to its own highest value.
		pterm.NewSparkline(host.load).
			WithLabel(host.name).
			WithScale(0, 100).
			WithWarningAt(0.75).
			WithDangerAt(0.9).
			WithValue(fmt.Sprintf("%.0f%%", host.load[len(host.load)-1])).
			Render()
	}
}
