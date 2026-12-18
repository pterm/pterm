package main

import (
	"fmt"
	"strings"
	"time"

	"github.com/pterm/pterm"
)

// receipt shows the static printers, one per scene. Every one of them is a
// Viewer: it lays itself out for the width it gets. So the same value
// prints in a terminal, in a pipe and in a box.
//
// brewctl prints the receipt of the order on a roll of paper, one page for
// each printer and one line after the other.
func receipt(st *stage, o *order) error {
	st.title("Data and layout", "Tables, lists, trees and boxes")

	// Chips go in one value together. A Viewer does not join a line with
	// other text, so each chip is rendered to its string here.
	chips := make([]string, 0, len(o.Extras))
	for _, e := range o.Extras {
		chips = append(chips, pterm.NewChip(strings.ToLower(e)).String())
	}

	// A table from structs takes its header from the field names, or from
	// the pterm tag. It formats a duration the same way as the rest of
	// PTerm.
	type office struct {
		Office   string
		Cups     int
		Favorite string
		Wait     time.Duration `pterm:"Avg wait"`
	}

	pages := []struct {
		name, note string
		v          pterm.Viewer
	}{
		{"KeyValue", "The details of one order", pterm.NewKeyValue([]pterm.Pair{
			{Key: "Order", Value: fmt.Sprintf("#%d", o.Number)},
			{Key: "For", Value: o.Name},
			{Key: "Roast", Value: o.Roast.Name, Hint: o.Roast.Origin},
			{Key: "Extras", Value: strings.Join(chips, " ")},
			{Key: "Cups", Value: o.Cups},
			{Key: "Total", Value: "0.00 EUR", Hint: "the demo is free"},
		})},

		// Numbers and durations are easier to read on the right. On a
		// narrow terminal the favorite gets less space first, and its end
		// is cut.
		{"Table", "Orders today", pterm.NewTableFromStructs([]office{
			{"Berlin", 1284, "Flat white", 2*time.Minute + 10*time.Second},
			{"Lisbon", 906, "Galão", time.Minute + 45*time.Second},
			{"Nairobi", 771, "Kenya AA, black", 58 * time.Second},
			{"Remote", 2417, "Whatever is in the pot", 0},
		}).
			WithColumnAlign(1, pterm.AlignRight).
			WithColumnAlign(3, pterm.AlignRight).
			WithColumnShrink(2, pterm.ShrinkEnd)},

		{"Checklist", "Tasks and their status", pterm.NewChecklist([]pterm.CheckItem{
			{Text: "Refill the beans", State: pterm.CheckDone},
			{Text: "Empty the grinder", State: pterm.CheckDone},
			{Text: "Clean the frother", State: pterm.CheckFailed, Hint: "still too hot"},
			{Text: "Water the plant", State: pterm.CheckSkipped, Hint: "it is plastic"},
			{Text: "Wash the cups", State: pterm.CheckPending, Hint: "someone else"},
		})},

		{"Tree", "The files of brewctl", pterm.NewTree([]pterm.Node{{
			Text: "brewctl",
			Children: []pterm.Node{
				{Text: "cmd", Children: []pterm.Node{{Text: "brew", Hint: "the chapter before"}}},
				{Text: "kitchen", Children: []pterm.Node{
					{Text: "grinder.go"},
					{Text: "frother.go", Hint: "in review"},
				}},
				{Text: "go.mod"},
			},
		}})},

		{"Definitions", "Terms and what they mean", pterm.NewDefinitions([]pterm.Pair{
			{Key: "Ristretto", Value: "A short espresso with less water"},
			{Key: "Lungo", Value: "A long espresso with more water"},
			{Key: "Flat white", Value: "Espresso with steamed milk in a small cup"},
		})},

		// Containers take printers as content and give them the width that
		// is left. Give them the printer, not its String, to keep that.
		{"Columns, Box", "Printers side by side", pterm.NewColumns(
			pterm.NewBox(pterm.NewList([]string{"Gentle froth", "Decaf mode", "Fewer spills"}).WithOrdered(true)).
				WithTitle("New in 2.0"),
			pterm.NewBox(pterm.NewEmptyState("No complaints yet").WithHint("brewctl feedback")).
				WithTitle("Feedback"),
		)},

		// A badge is loud and stands alone. Chips are quiet and come in
		// groups.
		{"Callout, Badge", "A highlighted message and a label", pterm.NewCallout(fmt.Sprint(
			pterm.NewBadge("new").WithTone(pterm.ToneSuccess),
			" Decaf mode for deploys in the evening: ", pterm.Code("brewctl --decaf"),
		)).WithTitle("Tip").WithTone(pterm.ToneInfo)},
	}

	// Every page is as high as the tallest printer, so the paper stays the
	// same size from one scene to the next.
	c := pterm.Default().Canvas().WithWidth(paperText)

	rows := 0
	for _, p := range pages {
		rows = max(rows, strings.Count(p.v.View(c), "\n")+1)
	}

	for n, p := range pages {
		// The printer is laid out once for the width of the paper. Each
		// frame shows one more of its lines.
		printed := strings.Split(p.v.View(c), "\n")

		feed := func(i int) pterm.Viewer {
			if !st.centered {
				return p.v
			}

			return pterm.NewStack(strings.Join(printed[:i+1], "\n"))
		}

		st.animate(p.name, p.note, len(printed), 0.15, feed, func(_ int, v pterm.Viewer) pterm.Viewer {
			return paper(o, v, rows, n+1, len(pages))
		})
	}

	return nil
}

// The paper is paperCols wide, and the text on it paperText.
const (
	paperCols = 70
	paperText = paperCols - 6
)

// paper puts v on a page of the receipt. Empty lines fill it up to rows
// lines, and the footer counts the pages.
func paper(o *order, v pterm.Viewer, rows, page, pages int) pterm.Viewer {
	content := make([]any, 0, rows)

	content = append(content, v)
	for range rows - lines(v) {
		content = append(content, "")
	}

	return pterm.NewBox(pterm.NewStack(content...)).
		WithTitle(fmt.Sprintf("Receipt #%d", o.Number)).
		WithFooter(fmt.Sprintf("page %d of %d", page, pages)).
		WithPadding(1, 2).
		WithExpand(true).
		WithWidth(paperCols)
}
