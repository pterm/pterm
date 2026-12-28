// Command demo shows a sparkline: the p95 latency of a service over the
// last 24 hours, one column per hour.
package main

import "github.com/pterm/pterm"

func main() {
	latency := []float64{38, 41, 40, 44, 52, 61, 70, 84, 77, 66, 58, 51, 47, 43, 42, 39, 41, 45, 55, 50, 46, 43, 42, 42}

	// The value behind the line is text, so it carries its unit. When the
	// terminal is narrow, the oldest columns go first.
	pterm.NewSparkline(latency).
		WithLabel("Latency").
		WithValue("42 ms").
		WithHint("p95, last 24 hours").
		Render()
}
