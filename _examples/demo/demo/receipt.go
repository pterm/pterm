package main

import (
	"fmt"
	"strings"
	"time"

	"github.com/pterm/pterm"
)

// receipt shows the static printers, one per scene. Every one of them is a
// Viewer: it lays itself out for the width it gets, so the same value
// prints in a terminal, a pipe or a box.
func receipt(st *stage, o *order) error {
	st.title("The receipt", "Printers for data")

	// Several chips share one value, and a Viewer cannot be joined into a
	// line with others, so each chip is rendered to its string here.
	chips := make([]string, 0, len(o.Extras))
	for _, e := range o.Extras {
		chips = append(chips, pterm.NewChip(strings.ToLower(e)).String())
	}

	st.show("KeyValue", "The details of one order", pterm.NewKeyValue([]pterm.Pair{
		{Key: "Order", Value: fmt.Sprintf("#%d", o.Number)},
		{Key: "For", Value: o.Name},
		{Key: "Roast", Value: o.Roast.Name, Hint: o.Roast.Origin},
		{Key: "Extras", Value: strings.Join(chips, " ")},
		{Key: "Cups", Value: o.Cups},
		{Key: "Total", Value: "0.00 EUR", Hint: "demos are free"},
	}))

	// A table from structs takes its header from the field names, or from
	// the pterm tag, and formats a duration the way PTerm prints them.
	type office struct {
		Office   string
		Cups     int
		Favorite string
		Wait     time.Duration `pterm:"Avg wait"`
	}

	// Counts and durations read best on the right. On a narrow terminal
	// the favorite gives way first and is cut at its end.
	st.show("Table", "Orders today", pterm.NewTableFromStructs([]office{
		{"Berlin", 1284, "Flat white", 2*time.Minute + 10*time.Second},
		{"Lisbon", 906, "Galão", time.Minute + 45*time.Second},
		{"Nairobi", 771, "Kenya AA, black", 58 * time.Second},
		{"Remote", 2417, "Whatever is in the pot", 0},
	}).
		WithColumnAlign(1, pterm.AlignRight).
		WithColumnAlign(3, pterm.AlignRight).
		WithColumnShrink(2, pterm.ShrinkEnd))

	st.show("Checklist", "Tasks and their status", pterm.NewChecklist([]pterm.CheckItem{
		{Text: "Grind", State: pterm.CheckDone},
		{Text: "Brew", State: pterm.CheckDone},
		{Text: "Froth", State: pterm.CheckFailed, Hint: "served black"},
		{Text: "Latte art", State: pterm.CheckSkipped},
		{Text: "Wash the cups", State: pterm.CheckPending, Hint: "someone else"},
	}))

	st.show("Tree", "The files of brewctl", pterm.NewTree([]pterm.Node{{
		Text: "brewctl",
		Children: []pterm.Node{
			{Text: "cmd", Children: []pterm.Node{{Text: "brew", Hint: "what you just watched"}}},
			{Text: "kitchen", Children: []pterm.Node{
				{Text: "grinder.go"},
				{Text: "frother.go", Hint: "under review"},
			}},
			{Text: "go.mod"},
		},
	}}))

	st.show("Definitions", "Terms and what they mean", pterm.NewDefinitions([]pterm.Pair{
		{Key: "Ristretto", Value: "An espresso that knows when to stop"},
		{Key: "Lungo", Value: "An espresso that does not"},
		{Key: "Flat white", Value: "A latte with a smaller cup and stronger opinions"},
	}))

	// Containers take printers as content and hand them the width that is
	// left. Pass the printer, not its String, to keep that working.
	st.show("Columns, Box", "Put printers side by side", pterm.NewColumns(
		pterm.NewBox(pterm.NewList([]string{"Gentle froth", "Decaf mode", "Fewer spills"}).WithOrdered(true)).
			WithTitle("New in 2.0"),
		pterm.NewBox(pterm.NewEmptyState("No complaints yet").WithHint("brewctl feedback")).
			WithTitle("Feedback"),
	))

	// A badge is loud and stands alone; chips are quiet and come in
	// groups.
	st.show("Callout, Badge", "Make one message stand out", pterm.NewCallout(fmt.Sprint(
		pterm.NewBadge("new").WithTone(pterm.ToneSuccess),
		" Decaf mode for evening deploys: ", pterm.Code("brewctl --decaf"),
	)).WithTitle("Tip").WithTone(pterm.ToneInfo))

	return nil
}
