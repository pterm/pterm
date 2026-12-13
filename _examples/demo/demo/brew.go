package main

import (
	"errors"
	"fmt"
	"strings"
	"sync"

	"github.com/pterm/pterm"
)

var errSteam = errors.New("steam pressure at 3.2 bar, the limit is 2.5 bar")

// brew shows the live printers, one per scene. A live printer redraws
// itself while it runs and collapses into one status line when it ends.
// In a pipe each one prints its start line and its final line, and
// nothing is redrawn.
func brew(st *stage, o *order) error {
	st.title("Brew it", "These printers move while the work runs")

	// Run starts the spinner, calls the function and ends the spinner
	// with the success text, or with the fail mark if it returns an error.
	err := st.play("Spinner", "For work with no known end", 40, 1, func() error {
		return pterm.NewSpinner("Grinding " + o.Roast.Name).
			WithSuccessText(fmt.Sprintf("Ground %d g of %s", o.Cups*18, o.Roast.Name)).
			Run(func() error {
				st.p.wait(2)

				return nil
			})
	})
	if err != nil {
		return err
	}

	_ = st.play("Spinners", "Three run at the same time", 40, 3, func() error {
		// Each spinner starts below the last one and ends on its own.
		var wg sync.WaitGroup

		for _, job := range []struct {
			text, done string
			seconds    float64
		}{
			{"Heating water", "Water at 94 °C", 2.6},
			{"Warming " + cups(o.Cups), "Warmed " + cups(o.Cups), 1.4},
			{"Finding a clean spoon", "Found a spoon", 2},
		} {
			s := pterm.NewSpinner(job.text).WithTimer(true).Start()

			wg.Go(func() {
				st.p.wait(job.seconds)
				s.Success(job.done)
			})
		}

		wg.Wait()

		return nil
	}) // nothing in it fails

	_ = st.play("Progress", "For work with a known end", 64, 1, func() error {
		// WithBytes counts in MB, WithETA estimates the time left from
		// the rate so far.
		beans := pterm.NewProgress("Downloading beans.tar.gz", 18_400_000).WithBytes(true).WithETA(true).Start()

		for range 30 {
			beans.Add(18_400_000 / 30)
			st.p.wait(0.08)
		}

		beans.Set(18_400_000)
		beans.Success("Downloaded beans.tar.gz")

		return nil
	}) // nothing in it fails

	if hasMilk(o) {
		_ = st.play("Error", "Shows the causes and a hint", 64, 8, func() error {
			froth(st.p)

			return nil
		}) // froth handles its error
	}

	// A flow frames a run of steps on a rail. Everything printed while it
	// is open joins the rail, with no change to the printing code.
	return st.play("Flow", "Shows the steps of one run", 46, 9, func() error {
		err := pterm.NewFlow(fmt.Sprintf("Pour order #%d", o.Number)).
			WithHint(cups(o.Cups)).
			WithSuccessText("Poured " + cups(o.Cups)).
			Run(func() error {
				for _, step := range []string{"Pouring espresso", "Adding " + strings.ToLower(extrasText(o))} {
					if err := pterm.NewSpinner(step).Run(func() error {
						st.p.wait(1)

						return nil
					}); err != nil {
						return err
					}
				}

				// A status line exists for every outcome, also for a step
				// that did not run.
				pterm.NewStatus(pterm.GlyphSkipped).WithHint("the barista is shy").Println("Latte art")
				st.p.wait(0.8)

				return nil
			})
		if err != nil {
			return err
		}

		// The whole rail stays a moment longer: there is a lot to read.
		st.p.wait(1.5)

		return nil
	})
}

// froth fails on purpose. The spinner ends with the fail mark, and the
// error block explains why.
func froth(p player) {
	// Run returns the error of the function. Printing it is up to the
	// caller.
	err := pterm.NewSpinner("Frothing oat milk").Run(func() error {
		p.wait(1.4)

		return fmt.Errorf("frother stopped: %w", fmt.Errorf("safety valve opened: %w", errSteam))
	})
	if err != nil {
		// Error prints a block: the message, the hint, and every error
		// the message wraps as a "caused by" line. ErrorWithHint attaches
		// the hint where the cause is known, so it travels with the error.
		pterm.Error.Println(pterm.ErrorWithHint(err, "Let it cool down; brewctl serves it black"))
		p.wait(2)
	}
}

func hasMilk(o *order) bool {
	for _, e := range o.Extras {
		if strings.Contains(e, "milk") {
			return true
		}
	}

	return false
}

// extrasText returns the extras as one phrase: "oat milk and optimism".
func extrasText(o *order) string {
	if len(o.Extras) == 0 {
		return "nothing"
	}

	if len(o.Extras) == 1 {
		return o.Extras[0]
	}

	return strings.Join(o.Extras[:len(o.Extras)-1], ", ") + " and " + o.Extras[len(o.Extras)-1]
}
