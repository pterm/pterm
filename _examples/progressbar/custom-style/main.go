// Command custom-style shows the options that change the look of a progress
// bar: its tone and width, a tail of log lines, and a bar that vanishes.
package main

import (
	"fmt"
	"time"

	"github.com/pterm/pterm"
)

func main() {
	// A shorter bar in the primary tone, without the percentage. The
	// count is enough for a bar of a few steps.
	migrate := pterm.NewProgress("Applying migrations", 8).
		WithTone(pterm.TonePrimary).
		WithBarWidth(16).
		WithPercentage(false).
		WithSuccessText("Applied 8 migrations").
		Start()

	for range 8 {
		time.Sleep(300 * time.Millisecond)
		migrate.Add(1)
	}

	migrate.Success()

	// The last lines written to the handle show under the bar while it
	// runs, and go away when it succeeds.
	index := pterm.NewProgress("Indexing documents", 1284).WithTail(2).Start()

	for i := range int64(1284) {
		if i%200 == 0 {
			fmt.Fprintf(index, "indexed shard %d of 7\n", i/200+1)
		}

		time.Sleep(time.Millisecond)
		index.Add(1)
	}

	index.Success("Indexed 1,284 documents")

	// A bar that only shows how long a step takes vanishes when it is done.
	check := pterm.NewProgress("Verifying checksums", 40).WithTransient(true).Start()

	for range 40 {
		time.Sleep(25 * time.Millisecond)
		check.Add(1)
	}

	check.Success()
	pterm.Info.Println("All 40 checksums match")
}
