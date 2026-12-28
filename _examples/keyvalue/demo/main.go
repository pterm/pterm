// Command demo shows a key-value list of a release, with hints and a value
// that wraps.
package main

import (
	"time"

	"github.com/pterm/pterm"
)

func main() {
	// Labels line up without colons. A value may carry a faint hint, and a
	// long value wraps under its own column. In a pipe or a file the width
	// is unknown, so nothing wraps and every value stays on one line.
	pterm.NewKeyValue([]pterm.Pair{
		{Key: "Version", Value: pterm.Accent("1.4.2"), Hint: "released 2 hours ago"},
		{Key: "Commit", Value: "3f9a2c1"},
		{Key: "Image", Value: "ghcr.io/acme/api:1.4.2"},
		{Key: "Region", Value: "eu-central-1"},
		{Key: "Replicas", Value: 5, Hint: "3 minimum"},
		// A duration reads like 4d 6h, not like Go's 102h0m0s.
		{Key: "Uptime", Value: 102 * time.Hour},
		{Key: "Notes", Value: "Rolled out one replica at a time; the health check passed on every one of them."},
	}).Render()
}
