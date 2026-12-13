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

// takeOrder asks five questions. Each prompt collapses into one line with
// its answer once it is answered, so the screen keeps a tidy record.
//
// Every prompt has a default. Where nobody can answer, in a pipe or in CI,
// Show returns the default at once and prints the answered line with the
// hint "default"; without one it would return pterm.ErrNotInteractive.
func takeOrder(p player, o *order) error {
	// Blank lines between blocks are the program's to place. A section
	// without content is a heading alone.
	pterm.Println()
	pterm.NewSection("Take the order").WithHint("Input, Select, MultiSelect, NumberInput, Confirm").Render()

	// p.answer hands the script the keys for the next prompt. With
	// --interactive, and where nobody can answer, it does nothing.
	p.answer("Ada", "enter")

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

	// Typing filters the options. A disabled option stays visible, faint,
	// and the cursor skips it; its hint says why.
	p.answer("ken", "enter")

	o.Roast, err = pterm.NewSelect("Which roast?", roasts).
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

	// space ticks an option, enter confirms the ticked ones. WithDefault
	// ticks options before the prompt opens.
	p.answer("down", "space", "down", "down", "down", "space", "enter")

	o.Extras, err = pterm.NewMultiSelect("Anything extra?", extras).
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

	// A number input accepts digits only and checks the range itself.
	p.answer("3", "enter")

	o.Cups, err = pterm.NewNumberInput[int]("How many cups?").
		WithRange(1, 99).
		WithDefault(o.Cups).
		Show()
	if err != nil {
		return err
	}

	if o.Cups == 42 {
		pterm.Info.Println("42 cups. That answers the question, whatever it was.")
	}

	p.answer("y")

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
}

// cups returns "1 cup" or "3 cups".
func cups(n int) string {
	if n == 1 {
		return "1 cup"
	}

	return fmt.Sprintf("%d cups", n)
}
