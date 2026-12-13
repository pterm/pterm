package main

import (
	"fmt"
	"strings"
	"time"

	"github.com/pterm/pterm"
)

// receipt prints the static side of PTerm: data printers inside layout
// printers. Containers take printers as content and hand them the width
// that is left, so a table in a box in a column wraps to the space it
// really has. Pass the printer, not its String, to keep that working.
func receipt(p player, o *order) error {
	pterm.Println()
	pterm.NewSection("Receipt").WithHint("Columns, Box, KeyValue, Checklist, Chip, Badge").Render()

	// The one exception to the rule above: several chips share one value,
	// and a Viewer cannot be joined into a line with others, so each chip
	// is rendered to its string here.
	chips := make([]string, 0, len(o.Extras))
	for _, e := range o.Extras {
		chips = append(chips, pterm.NewChip(strings.ToLower(e)).String())
	}

	bill := pterm.NewKeyValue([]pterm.Pair{
		{Key: "Order", Value: fmt.Sprintf("#%d", o.Number)},
		{Key: "For", Value: o.Name},
		{Key: "Roast", Value: o.Roast.Name, Hint: o.Roast.Origin},
		{Key: "Extras", Value: strings.Join(chips, " ")},
		{Key: "Cups", Value: o.Cups},
		{Key: "Total", Value: "0.00 EUR", Hint: "demos are free"},
	})

	// A checklist is a static list of tasks with their states.
	steps := pterm.NewChecklist([]pterm.CheckItem{
		{Text: "Grind", State: pterm.CheckDone},
		{Text: "Brew", State: pterm.CheckDone},
		{Text: "Froth", State: pterm.CheckDone, Hint: "2nd try"},
		{Text: "Latte art", State: pterm.CheckSkipped},
		{Text: "Wash the cups", State: pterm.CheckPending, Hint: "someone else"},
	})

	// Columns set content side by side. On a narrow terminal the widest
	// cell gives way first, down to 12 columns; below that they stack.
	pterm.NewColumns(
		pterm.NewBox(bill).WithTitle("Receipt").WithExpand(true),
		pterm.NewBox(steps).WithTitle("Checklist").WithExpand(true),
	).WithEqualWidth(true).Render()
	p.wait(1.8)

	// A badge is loud and stands alone; chips are quiet and come in
	// groups. Println does not wrap, so a line that may not fit the
	// terminal goes into a Paragraph.
	pterm.NewParagraph(fmt.Sprint(
		pterm.NewBadge("new").WithTone(pterm.ToneSuccess),
		" Decaf mode for evening deploys, try ", pterm.Code("brewctl --decaf"),
	)).Render()
	p.wait(0.6)

	pterm.Println()
	pterm.NewSection("Orders today").WithHint("Table").Render()

	// A table from structs takes its header from the field names, or from
	// the pterm tag, and formats a duration the way PTerm prints them.
	type office struct {
		Office   string
		Cups     int
		Favorite string
		Wait     time.Duration `pterm:"Avg wait"`
	}

	// Counts and durations read best on the right. When the terminal is
	// too narrow for the table, the favorite gives way first and is cut
	// at its end.
	pterm.NewTableFromStructs([]office{
		{"Berlin", 1284, "Flat white", 2*time.Minute + 10*time.Second},
		{"Lisbon", 906, "Galão", time.Minute + 45*time.Second},
		{"Nairobi", 771, "Kenya AA, black", 58 * time.Second},
		{"Remote", 2417, "Whatever is in the pot", 0},
	}).
		WithColumnAlign(1, pterm.AlignRight).
		WithColumnAlign(3, pterm.AlignRight).
		WithColumnShrink(2, pterm.ShrinkEnd).
		Render()
	p.wait(1.5)

	pterm.Println()
	pterm.NewSection("Inside brewctl").WithHint("Tree, Definitions, List, Callout, EmptyState").Render()

	repo := pterm.NewTree([]pterm.Node{{
		Text: "brewctl",
		Children: []pterm.Node{
			{Text: "cmd", Children: []pterm.Node{{Text: "brew", Hint: "what you just watched"}}},
			{Text: "kitchen", Children: []pterm.Node{
				{Text: "grinder.go"},
				{Text: "frother.go", Hint: "gentle profile"},
			}},
			{Text: "go.mod"},
		},
	}})

	glossary := pterm.NewDefinitions([]pterm.Pair{
		{Key: "Ristretto", Value: "An espresso that knows when to stop"},
		{Key: "Lungo", Value: "An espresso that does not"},
		{Key: "Flat white", Value: "A latte with a smaller cup and stronger opinions"},
	})

	pterm.NewColumns(repo, glossary).Render()
	pterm.Println()
	p.wait(1.8)

	news := pterm.NewList([]string{
		"Gentle froth profile",
		"Decaf mode, " + pterm.Faint("behind a flag"),
		"Fewer spills",
	}).WithOrdered(true)

	tip := pterm.NewCallout("Every printer is a Viewer, so it fits into a box, a column or a section like this one.").
		WithTitle("Tip").
		WithTone(pterm.ToneInfo)

	pterm.NewColumns(
		pterm.NewSection("New in 2.0", news).WithLevel(2),
		pterm.NewStack(
			tip,
			pterm.NewEmptyState("No complaints yet").WithHint("Send one with brewctl feedback"),
		).WithGap(1),
	).Render()
	p.wait(2.0)

	return nil
}
