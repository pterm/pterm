package main

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"sync"

	"github.com/pterm/pterm"
)

var errSteam = errors.New("steam pressure is 3.2 bar, the limit is 2.5 bar")

// brew shows the live printers, one per scene. A live printer redraws
// itself while it runs and ends as one status line. In a pipe each one
// prints its first line and its last line, and nothing is redrawn.
//
// Above each printer stands the brew station: the steps of the order and
// three gauges. It ticks off a step when the printer below it ends.
func brew(st *stage, o *order) error {
	st.title("Brew it", "These printers move while the work runs")

	s := newStation(o)

	// Run starts the spinner, calls the function and ends the spinner.
	// It shows the success text if the function returns nil, and the fail
	// mark if it returns an error.
	err := st.playUnder("Spinner", "For work with no known end", s.head(stepGrind), brewCols, brewRows, func() error {
		return pterm.NewSpinner("Grinding " + o.Roast.Name).
			WithSuccessText(fmt.Sprintf("Ground %d g of %s", grams(o), o.Roast.Name)).
			Run(func() error {
				st.p.wait(2)
				s.done(stepGrind, fmt.Sprintf("%d g", grams(o)))

				return nil
			})
	})
	if err != nil {
		return err
	}

	err = st.playUnder("Spinners", "Three run at the same time", s.head(stepHeat), brewCols, brewRows, func() error {
		// Each spinner starts below the one before it and ends on its own.
		var wg sync.WaitGroup

		for _, job := range []struct {
			text, done string
			seconds    float64
		}{
			{"Heating water", "Water at 94 °C", 2.6},
			{"Warming " + cups(o.Cups), "Warmed " + cups(o.Cups), 1.4},
			{"Finding a clean spoon", "Found a spoon", 2},
		} {
			heat := pterm.NewSpinner(job.text).WithTimer(true).Start()

			wg.Go(func() {
				st.p.wait(job.seconds)
				heat.Success(job.done)
			})
		}

		wg.Wait()

		s.water, s.steam = 94, 1.2
		s.done(stepHeat, "94 °C")

		return nil
	})
	if err != nil {
		return err
	}

	err = st.playUnder("Progress", "For work with a known end", s.head(stepBeans), brewCols, brewRows, func() error {
		// WithBytes counts in MB. WithETA estimates the time that is left
		// from the speed so far.
		download := pterm.NewProgress("Downloading beans.tar.gz", 18_400_000).WithBytes(true).WithETA(true).Start()

		for range 30 {
			download.Add(18_400_000 / 30)
			st.p.wait(0.08)
		}

		download.Set(18_400_000)
		download.Success("Downloaded beans.tar.gz")
		s.done(stepBeans, "18.4 MB")

		return nil
	})
	if err != nil {
		return err
	}

	if hasMilk(o) {
		err = st.playUnder("Error", "Shows the causes and a hint", s.head(stepFroth), brewCols, brewRows, func() error {
			froth(st.p)

			s.steam = 3.2
			s.fail(stepFroth, "served black")

			return nil
		})
		if err != nil {
			return err
		}
	}

	// A flow puts the steps of one run on a rail. Everything that prints
	// while the flow is open goes on the rail. The code that prints does
	// not change.
	return st.playUnder("Flow", "Shows the steps of one run", s.head(stepPour), brewCols, brewRows, func() error {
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

				// There is a status line for every result, also for a
				// step that did not run.
				pterm.NewStatus(pterm.GlyphSkipped).WithHint("the barista is shy").Println("Latte art")
				st.p.wait(0.8)

				return nil
			})
		if err != nil {
			return err
		}

		// The rail has a lot of lines, so it stays a little longer.
		st.p.wait(1.5)

		s.steam = 0.8
		s.poured = o.Cups
		s.done(stepPour, cups(o.Cups))

		return nil
	})
}

// froth fails on purpose. The spinner ends with the fail mark, and the
// error block tells why.
func froth(p player) {
	// Run returns the error of the function. The caller prints it.
	err := pterm.NewSpinner("Frothing oat milk").Run(func() error {
		p.wait(1.4)

		return fmt.Errorf("frother stopped: %w", fmt.Errorf("safety valve opened: %w", errSteam))
	})
	if err != nil {
		// Error prints a block: the message, the hint, and one "caused by"
		// line for each error that the message wraps. ErrorWithHint adds
		// the hint where the cause is known, and the hint stays with the
		// error.
		pterm.Error.Println(pterm.ErrorWithHint(err, "Let it cool down. brewctl serves the coffee black"))
		p.wait(2)
	}
}

// The scenes of this chapter all have the same size, so the station stays
// in its place. The station and the printers are brewCols wide, and
// brewRows is the height of the tallest printer, the flow.
const (
	brewCols = 64
	brewRows = 9
)

// The steps of the brew station, in the order of the scenes.
const (
	stepGrind = iota
	stepHeat
	stepBeans
	stepFroth
	stepPour
)

// A station is the state of the brew station: the steps and the values of
// the gauges.
type station struct {
	order *order
	steps []pterm.CheckItem

	// water is in °C and steam in bar.
	water, steam float64
	poured       int
	failed       bool
}

func newStation(o *order) *station {
	s := &station{
		order: o,
		water: 18,
		steps: []pterm.CheckItem{
			{Text: "Grind"},
			{Text: "Heat water"},
			{Text: "Get beans"},
			{Text: "Froth milk"},
			{Text: "Pour"},
		},
	}

	if !hasMilk(o) {
		s.steps[stepFroth] = pterm.CheckItem{Text: "Froth milk", State: pterm.CheckSkipped, Hint: "no milk"}
	}

	return s
}

func (s *station) done(step int, hint string) {
	s.steps[step].State = pterm.CheckDone
	s.steps[step].Hint = hint
}

func (s *station) fail(step int, hint string) {
	s.steps[step].State = pterm.CheckFailed
	s.steps[step].Hint = hint
	s.failed = true
}

// head returns the head of the scene for step. Before the printer runs,
// the step shows as running. After it, the station shows what the printer
// changed.
func (s *station) head(step int) func(done bool) pterm.Viewer {
	return func(done bool) pterm.Viewer {
		// The station is drawn from a copy, so a later change does not
		// reach a view on the screen.
		steps := slices.Clone(s.steps)
		if !done {
			steps[step].State = pterm.CheckRunning
		}

		// A meter turns to the warning tone and then to the danger tone at
		// the ratios you give it. The steam limit is 2.5 of 4 bar.
		gauges := pterm.NewKeyValue([]pterm.Pair{
			{Key: "Water", Value: pterm.NewMeter(s.water, 100).WithBarWidth(6), Hint: fmt.Sprintf("%.0f °C", s.water)},
			{Key: "Steam", Value: pterm.NewMeter(s.steam, 4).WithBarWidth(6).WithWarningAt(0.5).WithDangerAt(0.625), Hint: fmt.Sprintf("%.1f bar", s.steam)},
			{Key: "Cups", Value: pterm.NewMeter(float64(s.poured), float64(s.order.Cups)).WithBarWidth(6), Hint: fmt.Sprintf("%d of %d", s.poured, s.order.Cups)},
		})

		box := pterm.NewBox(pterm.NewColumns(pterm.NewChecklist(steps), gauges).WithWidths(28, 30).WithGap(2)).
			WithTitle(fmt.Sprintf("Brew station · order #%d", s.order.Number)).
			WithFooter(fmt.Sprintf("step %d of %d", step+1, len(s.steps))).
			WithExpand(true).
			WithWidth(brewCols)

		// The frame shows how the order goes: yellow after a failed step,
		// green when the coffee is in the cups.
		switch {
		case s.poured > 0:
			box = box.WithTone(pterm.ToneSuccess).WithFooter(cups(s.order.Cups) + " ready")
		case s.failed:
			box = box.WithTone(pterm.ToneWarning).WithFooter(fmt.Sprintf("step %d of %d · the frother failed", step+1, len(s.steps)))
		}

		return box
	}
}

// grams is the coffee for the order: 18 g for each cup.
func grams(o *order) int {
	return o.Cups * 18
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
