package main

import (
	"fmt"
	"strings"

	"github.com/pterm/pterm"
)

// An order is what the prompts collect and the later chapters brew.
type order struct {
	Number int
	Name   string
	Roast  roast
	Extras []string
	Cups   int
}

// A roast is an option of the Select. Select and MultiSelect return your
// own values, so there is no index to map back.
type roast struct {
	Name   string
	Origin string
	Notes  string
}

var roasts = []roast{
	{"Yirgacheffe", "Ethiopia", "jasmine, lemon"},
	{"Huila", "Colombia", "caramel, red apple"},
	{"Kenya AA", "Kenya", "blackcurrant, grapefruit"},
	{"Mandheling", "Sumatra", "cedar, dark chocolate"},
	{"Santos", "Brazil", "hazelnut, cocoa"},
	{"Instant", "", "we have standards"},
}

var extras = []string{"Oat milk", "Cinnamon", "Extra shot", "Whipped cream", "Optimism"}

// defaultOrder is the order of a run without prompts: the defaults of every
// prompt below.
func defaultOrder() order {
	return order{Number: 4711, Name: "you", Roast: roasts[2], Extras: []string{"Oat milk"}, Cups: 2}
}

// takeOrder asks five questions, one per scene. Each prompt collapses into
// one line with its answer, which stays for a moment before the next
// scene clears the screen.
//
// Every prompt has a default. Where nobody can answer, in a pipe, in CI or
// under a coding agent, Show returns the default at once and prints the
// answered line with the hint "default"; without one it would return
// pterm.ErrNotInteractive.
func takeOrder(st *stage, o *order) error {
	st.title("Take the order", "five questions, typed by a script")

	err := st.play("Input", "with a placeholder", 44, 1, func() error {
		// st.p.answer hands the script the keys for the next prompt. With
		// --interactive, and where nobody can answer, it does nothing.
		st.p.answer("Ada", "enter")

		name, err := pterm.NewInput("Who is the coffee for?").
			WithPlaceholder("your name").
			WithDefault(o.Name).
			Show()
		if err != nil {
			return err
		}

		o.Name = name

		if strings.EqualFold(name, "gopher") {
			pterm.Info.Println("Welcome back, gopher. Your usual: one cup, extra curly.")
		}

		return nil
	})
	if err != nil {
		return err
	}

	err = st.play("Select", "typing filters", 56, 9, func() error {
		st.p.answer("ken", "enter")

		// A disabled option stays visible, faint, and the cursor skips
		// it; its hint says why.
		roast, err := pterm.NewSelect("Which roast?", roasts).
			WithFilter(true).
			WithOptionLabel(func(r roast) string { return r.Name }).
			WithOptionHint(func(r roast) string { return r.Notes }).
			WithOptionDetail(func(r roast) string { return r.Origin }).
			WithOptionDisabled(func(r roast) bool { return r.Name == "Instant" }).
			WithDefault(o.Roast).
			Show()
		if err != nil {
			return err
		}

		o.Roast = roast

		return nil
	})
	if err != nil {
		return err
	}

	err = st.play("MultiSelect", "space ticks, enter confirms", 48, 7, func() error {
		st.p.answer("down", "space", "down", "down", "down", "space", "enter")

		// WithDefault ticks options before the prompt opens.
		picked, err := pterm.NewMultiSelect("Anything extra?", extras).
			WithOptionHint(func(extra string) string {
				if extra == "Optimism" {
					return "a pinch, on the house"
				}

				return ""
			}).
			WithDefault(o.Extras).
			Show()
		if err != nil {
			return err
		}

		o.Extras = picked

		return nil
	})
	if err != nil {
		return err
	}

	err = st.play("NumberInput", "digits only, 1 to 99", 44, 1, func() error {
		st.p.answer("3", "enter")

		// A number input checks the range itself.
		n, err := pterm.NewNumberInput[int]("How many cups?").
			WithRange(1, 99).
			WithDefault(o.Cups).
			Show()
		if err != nil {
			return err
		}

		o.Cups = n

		if o.Cups == 42 {
			pterm.Info.Println("42 cups. That answers the question, whatever it was.")
		}

		return nil
	})
	if err != nil {
		return err
	}

	return st.play("Confirm", "the last word", 52, 1, func() error {
		st.p.answer("y")

		ok, err := pterm.NewConfirm(fmt.Sprintf("Brew %s of %s for %s?", cups(o.Cups), o.Roast.Name, o.Name)).
			WithDefault(true).
			Show()
		if err != nil {
			return err
		}

		if !ok {
			pterm.Info.Println("No coffee then. brewctl will be in the kitchen if you change your mind.")

			return pterm.ErrCanceled
		}

		return nil
	})
}

// cups returns "1 cup" or "3 cups".
func cups(n int) string {
	if n == 1 {
		return "1 cup"
	}

	return fmt.Sprintf("%d cups", n)
}
