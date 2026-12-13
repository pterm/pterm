package main

import (
	"time"

	"github.com/pterm/pterm"
)

// intro opens the show with the logo, the header of the tool and the plot.
func intro(p player, _ *order) error {
	// BigText draws block letters, and the gradient runs from one theme
	// tone to the other. A Stack centers the logo and its subtitle on the
	// width of the terminal, also when the window is resized later.
	pterm.NewStack(
		pterm.NewBigText("PTerm").WithGradient(pterm.TonePrimary, pterm.ToneAccent),
		pterm.Muted("pretty terminal output for Go"),
	).WithAlign(pterm.AlignCenter).WithEachLine(true).Render()
	pterm.Println()
	p.wait(1.6)

	// A header names the program at the top of its output.
	header := pterm.NewHeader("Coffee as a Service").
		WithBadge("brewctl").
		WithDescription("version 2.0")

	if now := time.Now(); now.Month() == time.October && now.Day() == 1 {
		header = header.WithDescription("International Coffee Day, every cup is on the house")
	}

	header.Render()
	pterm.Println()

	// A paragraph wraps at word boundaries, at most 80 columns wide.
	pterm.NewParagraph("Today brewctl ships one order to production: it takes the order, brews it, " +
		"prints the receipt and watches the kitchen. Every line on this screen comes from PTerm.").Render()
	p.wait(1.6)

	// A transient spinner leaves no line behind when it ends: good for
	// work nobody needs a record of.
	_ = pterm.NewSpinner("Waking up the barista").WithTransient(true).Run(func() error {
		p.wait(1.4)

		return nil
	}) // fn returns nil, and a signal ends the program before Run returns

	return nil
}
