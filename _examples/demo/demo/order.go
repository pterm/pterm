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

// takeOrder asks five questions, one in each scene. An answered prompt
// becomes one line with the answer. The line stays for a moment, and then
// the next scene clears the screen.
//
// Every prompt has a default. In a pipe, in CI or under a coding agent
// nobody can answer. There Show returns the default at once and prints the
// answered line with the hint "default". A prompt without a default
// returns pterm.ErrNotInteractive there.
func takeOrder(st *stage, o *order) error {
	st.title("Take the order", "A script types the answers to five questions")

	err := st.playUnder("Input", "Type a text", slip(o, 1), slipCols, promptRows, func() error {
		// st.p.answer gives the script the keys for the next prompt. With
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
			pterm.Info.Println("Welcome back, gopher. One cup, extra curly, as usual.")
		}

		return nil
	})
	if err != nil {
		return err
	}

	err = st.playUnder("Select", "Type to filter the list", slip(o, 2), slipCols, promptRows, func() error {
		st.p.answer("ken", "enter")

		// A disabled option stays on the list in the faint tone, and the
		// cursor skips it. Its hint tells why.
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

	err = st.playUnder("MultiSelect", "Space selects, Enter confirms", slip(o, 3), slipCols, promptRows, func() error {
		st.p.answer("down", "space", "down", "down", "down", "space", "enter")

		// WithDefault selects options before the prompt opens.
		picked, err := pterm.NewMultiSelect("Anything extra?", extras).
			WithOptionHint(func(extra string) string {
				if extra == "Optimism" {
					return "free of charge"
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

	err = st.playUnder("NumberInput", "Accepts only numbers from 1 to 99", slip(o, 4), slipCols, promptRows, func() error {
		st.p.answer("3", "enter")

		// A number input checks the range itself. It does not accept a
		// value outside it.
		n, err := pterm.NewNumberInput[int]("How many cups?").
			WithRange(1, 99).
			WithDefault(o.Cups).
			Show()
		if err != nil {
			return err
		}

		o.Cups = n

		if o.Cups == 42 {
			pterm.Info.Println("42 cups. That is the answer to everything.")
		}

		return nil
	})
	if err != nil {
		return err
	}

	return st.playUnder("Confirm", "Yes or no", slip(o, 5), slipCols, promptRows, func() error {
		st.p.answer("y")

		ok, err := pterm.NewConfirm(fmt.Sprintf("Brew %s of %s for %s?", cups(o.Cups), o.Roast.Name, o.Name)).
			WithDefault(true).
			Show()
		if err != nil {
			return err
		}

		if !ok {
			pterm.Info.Println("No coffee, then. Run brewctl again if you change your mind.")

			return pterm.ErrCanceled
		}

		return nil
	})
}

// questions is the number of prompts in this chapter.
const questions = 5

// Every scene of this chapter has the same size, so the slip stays in its
// place from one question to the next. The slip and the prompts are
// slipCols wide, and promptRows is the height of the tallest prompt.
const (
	slipCols   = 56
	promptRows = 9
)

// slip returns the order slip for question number step. It is the head of
// the scene and shows the open question and the answers so far. When the
// prompt returns, the stage draws the slip again with the new answer in
// green.
//
// The slip uses printers from the earlier scenes: a Box around a KeyValue.
func slip(o *order, step int) func(done bool) pterm.Viewer {
	return func(done bool) pterm.Viewer {
		answered := step - 1
		if done {
			answered = step
		}

		// One dot for each question. It is green when the question has an
		// answer.
		dots := make([]string, 0, questions)
		for n := 1; n <= questions; n++ {
			switch {
			case n <= answered:
				dots = append(dots, paint(pterm.ToneSuccess, "●"))
			case n == step:
				dots = append(dots, pterm.Accent("●"))
			default:
				dots = append(dots, pterm.Faint("○"))
			}
		}

		// field shows the answer to question n. An open question gets a
		// question mark, and a later question gets a dot.
		field := func(n int, answer string) string {
			switch {
			case n == answered && done:
				return paint(pterm.ToneSuccess, answer)
			case n <= answered:
				return answer
			case n == step:
				return pterm.Accent("?")
			default:
				return pterm.Faint("·")
			}
		}

		chips := make([]string, 0, len(o.Extras))
		for _, extra := range o.Extras {
			chips = append(chips, strings.ToLower(extra))
		}

		box := pterm.NewBox(pterm.NewKeyValue([]pterm.Pair{
			{Key: "For", Value: field(1, o.Name)},
			{Key: "Roast", Value: field(2, o.Roast.Name)},
			{Key: "Extras", Value: field(3, strings.Join(chips, ", "))},
			{Key: "Cups", Value: field(4, fmt.Sprint(o.Cups))},
		})).
			WithTitle(fmt.Sprintf("Order #%d", o.Number)).
			WithFooter("not confirmed").
			WithExpand(true).
			WithWidth(slipCols)

		// The last answer confirms the order. Then the frame is green.
		if answered == questions {
			box = box.WithFooter("confirmed").WithTone(pterm.ToneSuccess)
		}

		return pterm.NewStack(
			strings.Join(dots, " ")+pterm.Muted(fmt.Sprintf("   Question %d of %d", step, questions)),
			"",
			box,
		).WithAlign(pterm.AlignCenter)
	}
}

// cups returns "1 cup" or "3 cups".
func cups(n int) string {
	if n == 1 {
		return "1 cup"
	}

	return fmt.Sprintf("%d cups", n)
}
