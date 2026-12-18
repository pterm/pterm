// Command demo shows PTerm in one short story. A small tool for coffee
// orders, brewctl, takes one order, brews it, prints the receipt, watches
// the kitchen and gives the coffee to you. Each family of printers has a
// scene of its own.
//
// The demo plays by itself as a slide show. Each chapter starts with a
// title card. Each scene clears the screen and shows one printer in the
// middle, with other printers around it as decoration. A script types the
// answers into the prompts. Run it with --interactive to answer them
// yourself, with --fast to play it faster, and with --chapter to play one
// part. In a pipe, in CI or under a coding agent the same program prints
// plain lines from top to bottom, takes the default answers and ends at
// once:
//
//	go run ./_examples/demo/demo
//	go run ./_examples/demo/demo --interactive
//	go run ./_examples/demo/demo | cat
//
// Each chapter is in a file of its own and is a list of scenes from top
// to bottom. stage.go has the helpers for the scenes, and the player in
// player.go sets the pace.
package main

import (
	"errors"
	"flag"
	"os"
	"strings"

	"github.com/pterm/pterm"
)

// A chapter is one part of the show. It reads the order that the earlier
// chapters filled in. When it plays alone, it reads the default order. A
// hidden chapter plays only when --chapter names it, and --help does not
// show it.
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

	// PTerm prints the help text too. The flag package calls Usage for
	// --help and for a flag that it does not know.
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

	// An output hides debug lines until WithDebug turns them on. A program
	// does that for a --verbose flag. The demo shows them.
	pterm.SetDefault(pterm.Default().WithDebug(true))

	p := newPlayer(*speed, *interactive)
	defer p.close()

	st := newStage(p)
	defer st.close()
	o := defaultOrder()

	for _, c := range play {
		err := c.play(st, &o)

		// A canceled or interrupted prompt prints its own line, so the
		// show ends without an error block.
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

// usage prints the flags as definitions: the flag on the left and what
// it does on the right.
func usage() {
	names := make([]string, 0, len(chapters))
	for _, c := range shownChapters() {
		names = append(names, c.name)
	}

	pterm.NewSection("brewctl, a tour of PTerm",
		"The demo plays by itself. Press ctrl+c to stop it at any time.",
		pterm.NewDefinitions([]pterm.Pair{
			{Key: "--interactive", Value: "Answer the prompts yourself. Without it, a script types the answers."},
			{Key: "--fast", Value: "Play three times as fast."},
			{Key: "--speed <factor>", Value: "Play at this speed. 2 is twice as fast, and 0.5 is half as fast. The default is 1."},
			{Key: "--chapter <name>", Value: "Play one chapter: " + strings.Join(names, ", ") + "."},
		}),
	).WithHint("go run ./_examples/demo/demo [flags]").Render()
}
