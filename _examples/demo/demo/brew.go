package main

import (
	"errors"
	"fmt"
	"strings"
	"sync"

	"github.com/pterm/pterm"
)

var errSteam = errors.New("steam pressure at 3.2 bar, the limit is 2.5 bar")

// brew runs the order inside a flow. A flow frames a stretch of the
// program: everything printed while it is open joins its rail, with no
// change to the printing code. In a pipe each step prints a start line and
// its final line, and nothing is redrawn.
func brew(p player, o *order) error {
	flow := pterm.NewFlow(fmt.Sprintf("Brew order #%d", o.Number)).
		WithHint(fmt.Sprintf("%s of %s for %s", cups(o.Cups), o.Roast.Name, o.Name)).
		WithSuccessText(fmt.Sprintf("Brewed %s of %s", cups(o.Cups), o.Roast.Name)).
		WithFailText("Brewing failed")

	pterm.Println()

	return flow.Run(func() error {
		pterm.Info.WithHint("since 06:58").Println("Kitchen is open")
		// Debug lines show because main switched them on.
		pterm.Debug.WithHint("ratio=1:16 grind=medium-fine water=94°C").Println("Recipe loaded")
		p.wait(0.6)

		// Several spinners at once: each one starts where the last one
		// stands and collapses into its own final line when its work ends.
		var wg sync.WaitGroup

		for _, job := range []struct {
			text, done string
			seconds    float64
		}{
			{"Grinding " + o.Roast.Name, fmt.Sprintf("Ground %d g of %s", o.Cups*18, o.Roast.Name), 2.0},
			{"Heating water", "Water at 94 °C", 2.8},
			{"Warming " + cups(o.Cups), "Warmed " + cups(o.Cups), 1.3},
		} {
			s := pterm.NewSpinner(job.text).WithTimer(true).Start()

			wg.Go(func() {
				p.wait(job.seconds)
				s.Success(job.done)
			})
		}

		wg.Wait()

		// Two progress bars at once. WithBytes counts in MB, WithETA
		// estimates the time left from the rate so far.
		beans := pterm.NewProgress("Downloading beans.tar.gz", 18_400_000).WithBytes(true).WithETA(true).Start()
		recipes := pterm.NewProgress("Syncing recipes", 12).WithCount(true).Start()

		for step := range 24 {
			beans.Add(18_400_000 / 24)

			if step%2 == 1 {
				recipes.Add(1)
			}

			p.wait(0.09)
		}

		beans.Set(18_400_000)
		beans.Success("Downloaded beans.tar.gz")
		recipes.Success("Synced 12 recipes")

		if err := froth(p, o); err != nil {
			return err
		}

		// A status line exists for every outcome, also for the steps that
		// did not run.
		pterm.NewStatus(pterm.GlyphSkipped).WithHint("the barista is shy").Println("Latte art")
		pterm.Success.Println("Poured " + cups(o.Cups))
		p.wait(0.8)

		return nil
	})
}

// froth fails once on purpose, and the flow recovers from it: the failed
// step stays on the screen, the error block explains it, and the retry
// follows as a step of its own.
func froth(p player, o *order) error {
	if !hasMilk(o) {
		pterm.NewStatus(pterm.GlyphSkipped).WithHint("no milk ordered").Println("Frothing milk")

		return nil
	}

	// Run ends the spinner with the fail mark when the function returns an
	// error, and returns that error. Printing it is up to the caller.
	err := pterm.NewSpinner("Frothing oat milk").Run(func() error {
		p.wait(1.4)

		return fmt.Errorf("frother stopped: %w", fmt.Errorf("safety valve opened: %w", errSteam))
	})
	if err != nil {
		// Error prints a block: the message, the hint, and every error
		// the message wraps as a "caused by" line. ErrorWithHint attaches
		// the hint where the cause is known, so it travels with the error.
		pterm.Error.Println(pterm.ErrorWithHint(err, "Let it cool down; brewctl retries with the gentle profile"))
		p.wait(2.2)

		pterm.Warning.Println("Retrying with the gentle profile")
	}

	// WithTail shows the last lines written to the spinner under it while
	// it runs, and removes them when it succeeds.
	gentle := pterm.NewSpinner("Frothing oat milk, gently").WithTail(3).Start()

	for _, line := range []string{
		"pressure 1.8 bar",
		"pressure 2.1 bar",
		"temperature 58 °C",
		"temperature 63 °C",
		"microfoam: silky",
	} {
		p.wait(0.35)

		_, _ = fmt.Fprintln(gentle, line) // writing to a spinner never fails
	}

	gentle.SetHint("2nd try")
	gentle.Success("Frothed oat milk")

	return nil
}

func hasMilk(o *order) bool {
	for _, e := range o.Extras {
		if strings.Contains(e, "milk") {
			return true
		}
	}

	return false
}
