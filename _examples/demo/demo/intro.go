package main

import (
	"time"

	"github.com/pterm/pterm"
)

// intro opens the show with the logo and introduces brewctl.
func intro(st *stage, _ *order) error {
	// BigText draws block letters, and the gradient runs from one theme
	// tone to the other. The cover centers each operand by itself, so the
	// logo keeps its shape.
	st.cover(
		pterm.NewBigText("PTerm").WithGradient(pterm.TonePrimary, pterm.ToneAccent),
		"",
		pterm.Muted("pretty terminal output for Go"),
	)

	// A header names the program at the top of its output.
	header := pterm.NewHeader("Coffee as a Service").
		WithBadge("brewctl").
		WithDescription("version 2.0")

	if now := time.Now(); now.Month() == time.October && now.Day() == 1 {
		header = header.WithDescription("International Coffee Day, every cup is on the house")
	}

	// A header spans the width it gets. A stack with a width of its own
	// keeps it short enough for a scene.
	st.show("Header", "meet brewctl", pterm.NewStack(header).WithWidth(56))

	return nil
}
