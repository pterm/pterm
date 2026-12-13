// Command custom shows a spinner with frames and a tone of its own.
package main

import (
	"time"

	"github.com/pterm/pterm"
)

func main() {
	// The braille spinner of many other tools, with an ASCII form for
	// terminals that cannot draw it.
	braille := []string{"⠋", "⠙", "⠹", "⠸", "⠼", "⠴", "⠦", "⠧", "⠇", "⠏"}

	s := pterm.NewSpinner("Building the image").
		WithFrames(braille, []string{"|", "/", "-", "\\"}).
		WithInterval(80 * time.Millisecond).
		WithTone(pterm.TonePrimary).
		WithHint("layer 3 of 7").
		Start()

	time.Sleep(2500 * time.Millisecond)
	s.Success("Built acme/api:1.4.2")

	// A spinner that leaves no line when it went well.
	check := pterm.NewSpinner("Checking for updates").WithTransient(true).Start()

	time.Sleep(1500 * time.Millisecond)
	check.Success()
	pterm.Info.Println("Version 1.4.2 is the latest")
}
