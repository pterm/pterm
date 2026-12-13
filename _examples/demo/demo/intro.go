package main

import (
	"time"

	"github.com/pterm/pterm"
)

// intro opens the show with the logo and introduces brewctl.
func intro(st *stage, _ *order) error {
	st.playCover()

	// A header names the program at the top of its output.
	header := pterm.NewHeader("Coffee as a Service").
		WithBadge("brewctl").
		WithDescription("version 2.0")

	if now := time.Now(); now.Month() == time.October && now.Day() == 1 {
		header = header.WithDescription("International Coffee Day. Every cup is free today")
	}

	// A header fills the width of the output and stands at its top. So
	// this scene does not center it.
	st.top("Header", "The title of a program", header)

	return nil
}
