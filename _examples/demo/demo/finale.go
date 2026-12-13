package main

import (
	"errors"
	"fmt"

	"github.com/pterm/pterm"
)

// finale hands the coffee over and ends the show on a card that stays.
//
// Both scenes play under the display of the pick-up counter. It shows the
// order number in big letters and turns green when the coffee is picked
// up.
func finale(st *stage, o *order) error {
	st.title("Pick-up", "The coffee is ready")

	// Continue waits for Enter. In a pipe it returns nil at once, so a
	// script does not stop at it.
	err := st.playUnder("Continue", "Waits until you press Enter", display(o), pickupCols, 1, func() error {
		st.p.answer("enter")

		// Continue leaves no line behind, so the program says what
		// happened.
		if err := pterm.NewContinue().WithText("Press Enter to pick up your coffee").Show(); err != nil {
			return err
		}

		pterm.Success.Println("Picked up " + cups(o.Cups) + ", still warm")

		return nil
	})
	if err != nil {
		return err
	}

	// A summary is the last line of a run: counts and facts.
	st.showUnder("Summary", "The result in one line", display(o)(true), pickupCols, 1, pterm.NewSummary([]pterm.Pair{
		{Value: o.Cups, Key: "cups"},
		{Value: 1, Key: "error"},
		{Value: 0, Key: "spills"},
	}))

	// The last card stays on the screen when the program ends.
	st.cover(pterm.NewBox(
		pterm.NewStack(
			pterm.Bold("Now it is up to you"),
			pterm.Muted("Try PTerm yourself:"),
			"",
			pterm.Code("go get github.com/pterm/pterm"),
			"",
			pterm.Faint("Source of this demo is in _examples/demo/demo"),
		).WithAlign(pterm.AlignCenter),
	).
		WithBorder(pterm.BorderDouble).
		WithTone(pterm.TonePrimary).
		WithPadding(1, 4).
		WithTitle("Enjoy your coffee").
		WithTitleAlign(pterm.AlignCenter))

	return nil
}

// pickupCols is the width of the display and of the printers below it.
const pickupCols = 56

// display returns the display of the pick-up counter. The order is ready
// until picked is true. Then the display turns green.
func display(o *order) func(picked bool) pterm.Viewer {
	return func(picked bool) pterm.Viewer {
		text := pterm.Bold(o.Name) + pterm.Muted(", your "+cups(o.Cups)+" of "+o.Roast.Name+" are ready")
		if o.Cups == 1 {
			text = pterm.Bold(o.Name) + pterm.Muted(", your cup of "+o.Roast.Name+" is ready")
		}

		box := pterm.NewBox(
			pterm.NewStack(
				pterm.NewBigText(fmt.Sprint(o.Number)).WithGradient(pterm.TonePrimary, pterm.ToneAccent),
				"",
				text,
			).WithAlign(pterm.AlignCenter),
		).
			WithBorder(pterm.BorderDouble).
			WithTone(pterm.ToneAccent).
			WithTitle("Pick-up").
			WithTitleAlign(pterm.AlignCenter).
			WithFooter("ready").
			WithPadding(1, 2).
			WithExpand(true).
			WithWidth(pickupCols)

		if picked {
			box = box.WithTone(pterm.ToneSuccess).WithFooter("picked up")
		}

		return box
	}
}

// teapot is the chapter that --help does not list.
func teapot(st *stage, _ *order) error {
	err := pterm.ErrorWithHint(
		fmt.Errorf("418 I'm a teapot: %w", errors.New("short and stout")),
		"brewctl brews coffee. Try --chapter brew",
	)

	// Fatal prints the error block and ends the program with exit code 1.
	// It is the one printer in PTerm that ends a program.
	return st.play("Fatal", "Prints the error and stops the program", 56, 4, func() error {
		pterm.Fatal.Println(err)

		return nil
	})
}
