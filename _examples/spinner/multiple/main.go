// Command multiple shows several spinners that run at once, one per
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
		took time.Duration
	}{
		{"postgres:17", 1900 * time.Millisecond},
		{"redis:8", 3100 * time.Millisecond},
		{"acme/api:1.4.2", 4200 * time.Millisecond},
		{"acme/worker:1.4.2", 2600 * time.Millisecond},
	}

	var wg sync.WaitGroup

	// Spinners stack in the order they started. One that ends leaves its
	// line above the ones that still run.
	for _, image := range images {
		pull := pterm.NewSpinner("Pulling " + image.name).Start()

		wg.Go(func() {
			time.Sleep(image.took)
			pull.Success("Pulled ", image.name)
		})
	}

	// What is printed meanwhile appears above them.
	time.Sleep(1200 * time.Millisecond)
	pterm.Info.Println("Using the layer cache of the last build")

	wg.Wait()
	pterm.Success.Println("All images are up to date")
}
