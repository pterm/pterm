// Command demo shows an inset that keeps a whole install, spinner and
// progress bar included, in a centered column of the terminal.
package main

import (
	"time"

	"github.com/pterm/pterm"
)

func main() {
	// Everything printed until Stop starts in the column, 56 columns wide
	// and in the middle of the terminal. In a pipe, in CI or under a coding
	// agent there is no column, and the output starts at the left edge.
	column := pterm.NewInset().WithWidth(56).Start()

	// A deferred Stop closes the column, also when the program returns
	// early.
	defer column.Stop()

	pterm.NewSection("Installing brewctl 2.0").Render()

	// The printers know nothing about the column: the spinner and the bar
	// are drawn in it, and the table gets its width as its own.
	_ = pterm.NewSpinner("Resolving dependencies").WithSuccessText("Resolved 14 packages").Run(func() error {
		time.Sleep(1200 * time.Millisecond) // stands in for the resolver

		return nil
	}) // the function never fails

	download := pterm.NewProgress("Downloading", 14).WithCount(true).Start()

	for range 14 {
		time.Sleep(150 * time.Millisecond) // stands in for one download
		download.Add(1)
	}

	download.Success("Downloaded 14 packages")

	pterm.NewTable([][]string{
		{"Package", "Version", "Size"},
		{"grinder", "1.4.2", "1.2 MB"},
		{"frother", "0.9.0", "640 kB"},
		{"kettle", "2.0.1", "2.8 MB"},
	}).WithHeader(true).Render()

	pterm.Success.Println("brewctl 2.0 is ready")
}
