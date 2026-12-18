// Command demo shows a progress bar and the lines it can leave behind.
package main

import (
	"time"

	"github.com/pterm/pterm"
)

func main() {
	packages := []string{"acme/api", "acme/worker", "acme/web", "acme/cli", "acme/docs", "acme/sdk"}

	// A bar knows its total, shows how far it came and estimates the time
	// left once it has moved for a second.
	build := pterm.NewProgress("Building packages", int64(len(packages))).Start()

	for _, name := range packages {
		build.SetHint(name)
		time.Sleep(500 * time.Millisecond)
		build.Add(1)
	}

	// A full bar waits for its final call. Clear the hint, or the final
	// line keeps it.
	build.SetHint("")
	build.Success("Built ", len(packages), " packages")

	// A bar that fails says how far it came: "7 of 20 in 1.4s".
	upload := pterm.NewProgress("Uploading release assets", 20).WithFailText("Upload failed").Start()

	for range 7 {
		time.Sleep(200 * time.Millisecond)
		upload.Add(1)
	}

	upload.Fail()
	pterm.Error.Println("connection reset by the registry")

	// Stop before the total ends without a verdict.
	scan := pterm.NewProgress("Scanning dependencies", 214).Start()

	for range 120 {
		time.Sleep(10 * time.Millisecond)
		scan.Add(1)
	}

	scan.Stop()
}
