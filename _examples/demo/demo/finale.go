package main

import (
	"errors"
	"fmt"

	"github.com/pterm/pterm"
)

// finale hands the coffee over and ends the show on one card.
func finale(p player, o *order) error {
	pterm.Println()
	pterm.NewSection("Pick-up").WithHint("Continue, Summary, Rule, Box, Stack").Render()

	// Continue waits for enter. In a pipe it returns nil at once, so a
	// script never hangs on it.
	p.answer("enter")

	if err := pterm.NewContinue().WithText("Press enter to pick up your coffee").Show(); err != nil {
		return err
	}

	// A summary is the closing line of a run: counts and facts.
	pterm.NewSummary([]pterm.Pair{
		{Value: o.Cups, Key: "cups"},
		{Value: 1, Key: "retry"},
		{Value: 0, Key: "spills"},
	}).Render()

	pterm.Println()
	pterm.NewRule().Render()
	pterm.Println()

	card := pterm.NewBox(
		pterm.NewStack(
			pterm.Bold("That was PTerm v0.13"),
			pterm.Muted("Every printer in this demo is one import away."),
			"",
			pterm.Code("go get github.com/pterm/pterm"),
			"",
			pterm.Faint("The story reads top to bottom in _examples/demo/demo."),
		).WithAlign(pterm.AlignCenter).WithEachLine(true),
	).WithPadding(1, 4).WithTitle("Enjoy your coffee").WithTitleAlign(pterm.AlignCenter).
		// TODO: drop WithExpand and WithWidth once a Box sizes itself to
		// centered content; without them the lines sit off center.
		WithExpand(true).WithWidth(64)

	pterm.NewStack(card).WithAlign(pterm.AlignCenter).Render()

	return nil
}

// teapot is the chapter that --help does not list.
func teapot(_ player, _ *order) error {
	err := pterm.ErrorWithHint(
		fmt.Errorf("418 I'm a teapot: %w", errors.New("short and stout")),
		"brewctl brews coffee. Try --chapter brew",
	)

	// Fatal prints the error block and ends the program with exit code 1.
	// It is the one printer in PTerm that ends a program.
	pterm.Fatal.Println(err)

	return nil
}
