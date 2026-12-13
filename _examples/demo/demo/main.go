// Command demo shows PTerm in one short story: a small coffee-ordering
// tool called brewctl takes one order, brews it, prints the receipt,
// watches the kitchen and hands the coffee over. Every family of printers
// appears once, in a scene of its own.
//
// It plays by itself as a slide show: each chapter opens with a title
// card, and each scene clears the screen and shows one printer in the
// middle. A script types the answers into the prompts. Run it with
// --interactive to answer them yourself, with --fast if you are in a
// hurry, and with --chapter to play one part. In a pipe, in CI or under a
// coding agent the same program prints plain, static lines top to bottom,
// takes the default answers and finishes in a moment:
//
//	go run ./_examples/demo/demo
//	go run ./_examples/demo/demo --interactive
//	go run ./_examples/demo/demo | cat
//
// Each chapter lives in a file of its own and reads top to bottom as a
// list of scenes. stage.go has the two helpers they use, and the player
// in player.go sets the pace.
package main

import (
	"errors"
	"flag"
	"os"
	"strings"

	"github.com/pterm/pterm"
)

// A chapter is one part of the show. It reads the order that the earlier
// chapters filled in, or the default order when it plays alone. A hidden
// chapter plays only when --chapter names it, and --help does not list it.
type chapter struct {
	name   string
	play   func(st *stage, o *order) error
	hidden bool
}

var chapters = []chapter{
	{name: "intro", play: intro},
	{name: "order", play: takeOrder},
	{name: "brew", play: brew},
	{name: "receipt", play: receipt},
	{name: "kitchen", play: kitchen},
	{name: "logs", play: logs},
	{name: "finale", play: finale},
	{name: "teapot", play: teapot, hidden: true},
}

func main() {
	speed := flag.Float64("speed", 1, "")
	fast := flag.Bool("fast", false, "")
	interactive := flag.Bool("interactive", false, "")
	only := flag.String("chapter", "", "")

	// The help text is printed with PTerm too. The flag package calls
	// Usage for --help and for a flag it does not know.
	flag.Usage = usage

	flag.Parse()

	if *fast {
		*speed = 3
	}

	play := shownChapters()
	if *only != "" {
		play = chaptersNamed(*only)
	}

	if len(play) == 0 {
		pterm.Error.WithHint("Run with --help to see the chapters").Printf("there is no chapter %q", *only)
		os.Exit(2)
	}

	// Debug lines are hidden unless the output allows them, the way a
	// --verbose flag would switch them on. The demo shows them.
	pterm.SetDefault(pterm.Default().WithDebug(true))

	p := newPlayer(*speed, *interactive)
	defer p.close()

	st := newStage(p)
	defer st.close()
	o := defaultOrder()

	for _, c := range play {
		err := c.play(st, &o)

		// A canceled or interrupted prompt has printed its own line, so
		// the show ends without an error block.
		if errors.Is(err, pterm.ErrCanceled) || errors.Is(err, pterm.ErrInterrupted) {
			return
		}

		if err != nil {
			pterm.Error.Println(err)
			os.Exit(1)
		}
	}
}

func shownChapters() []chapter {
	var shown []chapter

	for _, c := range chapters {
		if !c.hidden {
			shown = append(shown, c)
		}
	}

	return shown
}

func chaptersNamed(name string) []chapter {
	for _, c := range chapters {
		if c.name == name {
			return []chapter{c}
		}
	}

	return nil
}

// usage prints the flags as definitions: the term on the left, what it
// does on the right, the default as a faint hint.
func usage() {
	names := make([]string, 0, len(chapters))
	for _, c := range shownChapters() {
		names = append(names, c.name)
	}

	pterm.NewSection("brewctl, a tour of PTerm",
		"Plays by itself from start to end. Press ctrl+c to leave at any time.",
		pterm.NewDefinitions([]pterm.Pair{
			{Key: "--interactive", Value: "Answer the prompts yourself instead of watching the script type."},
			{Key: "--fast", Value: "Play three times as fast."},
			{Key: "--speed <factor>", Value: "Play at this speed: 2 is twice as fast, 0.5 half as fast. The default is 1."},
			{Key: "--chapter <name>", Value: "Play one chapter: " + strings.Join(names, ", ") + "."},
		}),
	).WithHint("go run ./_examples/demo/demo [flags]").Render()
}
