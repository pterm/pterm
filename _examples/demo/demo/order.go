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
	st.title("Take the order", "A script types the answers to five questions")

	err := st.playUnder("Input", "Type a text", slip(o, 1), slipCols, promptRows, func() error {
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

	err = st.playUnder("Select", "Type to filter the list", slip(o, 2), slipCols, promptRows, func() error {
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

	err = st.playUnder("MultiSelect", "Space selects, Enter confirms", slip(o, 3), slipCols, promptRows, func() error {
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

	err = st.playUnder("NumberInput", "Accepts only numbers from 1 to 99", slip(o, 4), slipCols, promptRows, func() error {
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

	return st.playUnder("Confirm", "Yes or no", slip(o, 5), slipCols, promptRows, func() error {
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

// questions is the number of prompts in this chapter.
const questions = 5

// Every scene of this chapter has the same size, so the slip stays where
// it is from one question to the next: the slip and the prompts are
// slipCols wide, and promptRows is the height of the tallest prompt.
const (
	slipCols   = 56
	promptRows = 9
)

// slip returns the order slip for question number step: the head of the
// scene. It shows which question is open and what is answered, and it is
// drawn again, with the new answer in green, when the prompt returns.
//
// The slip is built from printers you know by now: a Box around a
// KeyValue, and Chips for the extras.
func slip(o *order, step int) func(done bool) pterm.Viewer {
	return func(done bool) pterm.Viewer {
		answered := step - 1
		if done {
			answered = step
		}

		// One dot for each question: green when it has an answer.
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

		// field shows the answer to question n, or a mark for a question
		// that is open or still to come.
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

		// The last answer confirms the order, and the frame turns green.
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
