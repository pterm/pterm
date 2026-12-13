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
		"",
		// The date tells a viewer of a recording how old it is.
		pterm.Faint("rendered on "+time.Now().Format("2 January 2006")),
	)

	// A header names the program at the top of its output.
	header := pterm.NewHeader("Coffee as a Service").
		WithBadge("brewctl").
		WithDescription("version 2.0")

	if now := time.Now(); now.Month() == time.October && now.Day() == 1 {
		header = header.WithDescription("International Coffee Day, every cup is on the house")
	}

	// A header spans the width of the output and belongs at its top, so
	// this scene leaves it there instead of centering it.
	st.top("Header", "meet brewctl", header)

	return nil
}
