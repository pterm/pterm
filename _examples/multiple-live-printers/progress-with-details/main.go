package main

import (
	"fmt"
	"time"

	"github.com/pterm/pterm"
)

func main() {
	files := []string{"orders.csv", "customers.csv", "payments.csv"}
	multi := pterm.DefaultMultiPrinter
	bar, _ := pterm.DefaultProgressbar.WithWriter(multi.NewWriter()).WithTotal(len(files)).Start("Importing")

	// The second writer places the details below the progress bar.
	details := multi.NewWriter()
	multi.Start()

	for i, file := range files {
		// A carriage return replaces this writer's previous contents.
		// Newlines within the update add more lines to the same area.
		fmt.Fprintf(details, "\rFile: %s\nBatch: %d of %d", file, i+1, len(files))
		time.Sleep(500 * time.Millisecond)
		bar.Increment()
	}

	fmt.Fprint(details, "\rImport complete")
	multi.Stop()
}
