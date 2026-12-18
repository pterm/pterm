// Command custom shows a spinner with frames and a tone of its own. Pick it
// to match a spinner to the look of a tool.
package main

import (
	"time"

	"github.com/pterm/pterm"
)

func main() {
	// A dot that grows and shrinks instead of the braille dot that turns.
	// The second set is for terminals that draw ASCII, for example with
	// PTERM_GLYPHS=ascii.
	build := pterm.NewSpinner("Building the image").
		WithFrames([]string{"·", "•", "●", "•"}, []string{".", "o", "O", "o"}).
		// Four frames read better a little slower than the default of 80ms.
		WithInterval(130 * time.Millisecond).
		WithTone(pterm.TonePrimary).
		WithHint("layer 3 of 7").
		Start()

	time.Sleep(2500 * time.Millisecond) // stands in for the build
	build.Success("Built acme/api:1.4.2")
}
