// Command multiple shows several progress bars that run at once, one per
// goroutine.
package main

import (
	"sync"
	"time"

	"github.com/pterm/pterm"
)

func main() {
	images := []struct {
		name string
		size int64
		rate int64 // bytes per 100ms
	}{
		{"postgres:17", 84_000_000, 2_800_000},
		{"redis:8", 43_000_000, 1_100_000},
		{"acme/api:1.4.2", 121_000_000, 2_400_000},
	}

	var wg sync.WaitGroup

	// Bars on one output pad their texts to the longest, so the bars line
	// up. They stack in the order they started, and one that ends leaves
	// its line above the ones that still run.
	for _, image := range images {
		pull := pterm.NewProgress("Pulling "+image.name, image.size).
			WithBytes(true).
			WithSuccessText("Pulled " + image.name).
			Start()

		wg.Go(func() {
			for pulled := int64(0); pulled < image.size; pulled += image.rate {
				time.Sleep(100 * time.Millisecond)
				pull.Add(image.rate)
			}

			pull.Success()
		})
	}

	// What is printed meanwhile appears above the bars.
	time.Sleep(1200 * time.Millisecond)
	pterm.Info.Println("Using the layer cache of the last build")

	wg.Wait()
	pterm.Success.Println("All images are up to date")
}
