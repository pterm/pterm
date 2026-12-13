package main

import (
	"errors"
	"fmt"

	"github.com/pterm/pterm"
)

// finale hands the coffee over and ends the show on a card that stays.
func finale(st *stage, o *order) error {
	st.title("Pick-up", "The coffee is ready")

	// Continue waits for enter. In a pipe it returns nil at once, so a
	// script never hangs on it.
	err := st.play("Continue", "Waits until you press Enter", 44, 1, func() error {
		st.p.answer("enter")

		// Continue leaves no line behind, so the program says what
		// happened next.
		if err := pterm.NewContinue().WithText("Press enter to pick up your coffee").Show(); err != nil {
			return err
		}

		pterm.Success.Println("Picked up " + cups(o.Cups) + ", still warm")

		return nil
	})
	if err != nil {
		return err
	}

	// A summary is the closing line of a run: counts and facts.
	st.show("Summary", "The result in one line", pterm.NewSummary([]pterm.Pair{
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
	).WithPadding(1, 4).WithTitle("Enjoy your coffee").WithTitleAlign(pterm.AlignCenter))

	return nil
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
