// Command demo shows a table of services with a header and toned cells.
package main

import "github.com/pterm/pterm"

func main() {
	// The table colors no cell. A cell gets its tone from the caller, and a
	// column of numbers aligns right by itself.
	running, degraded, stopped := pterm.ToneSuccess.Sprint("running"), pterm.ToneWarning.Sprint("degraded"), pterm.Faint("stopped")

	pterm.NewTable([][]string{
		{"Name", "Status", "Region", "Replicas", "CPU", "Age"},
		{"api", running, "eu-central-1", "5", "41%", "4d"},
		{"worker", running, "eu-central-1", "3", "67%", "4d"},
		{"scheduler", degraded, "eu-west-1", "1", "93%", "12h"},
		{"billing", stopped, "us-east-1", "0", "0%", "31d"},
	}).WithHeader(true).Render()
}
