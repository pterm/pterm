package main

import (
	"strings"

	"github.com/pterm/pterm"
)

// A stage plays the show as a slide show: every card and every scene
// starts on an empty screen, and what it shows stands in the middle.
//
// Two PTerm calls do the work. pterm.Clear empties the screen, and an
// Inset keeps everything printed while it is open in a centered column,
// spinners and prompts included. Both do nothing in a pipe, in CI or
// under a coding agent, so there the show prints top to bottom as a
// plain log, with no waits.
type stage struct {
	p player

	// centered is false where the terminal is too small to center
	// anything, and where nothing can be cleared at all.
	centered bool

	// chapter counts the chapter cards shown so far.
	chapter int

	// curtain is an empty area that stays open for the whole show. An
	// open area keeps the cursor hidden, so no cursor blinks beside a
	// card while nothing moves.
	curtain *pterm.RunningArea
}

// The smallest terminal that the show centers on. Below it, the scenes
// play top to bottom like the log of a pipe, at the normal pace.
const (
	minCols = 60
	minRows = 16
)

// bannerCols is the width of the banner that opens a chapter.
const bannerCols = 58

func newStage(p player) *stage {
	// Width follows PTERM_WIDTH, so a narrow width forced by the
	// environment plays the show top to bottom too.
	out := pterm.Default()
	big := out.Width() >= minCols && out.Height() >= minRows

	st := &stage{p: p, centered: out.Interactive() && big}
	if st.centered {
		st.curtain = pterm.NewArea().WithTransient(true).Start()
	}

	return st
}

// close ends the show and gives the cursor back.
func (st *stage) close() {
	st.curtain.Stop()
}

// cover shows the title card of the show: content alone in the middle of
// the screen.
func (st *stage) cover(content ...any) {
	card := pterm.NewStack(content...).WithAlign(pterm.AlignCenter)

	if !st.centered {
		// Only the first card stands at the top; the closing card gets
		// a blank line, like the scenes before it.
		if st.chapter > 0 {
			pterm.Println()
		}

		card.Render()
		st.p.wait(2.5)

		return
	}

	st.empty(lines(card))
	card.Render()
	st.p.wait(5)
}

// title opens a chapter with a banner: the title in spaced capitals and
// one muted line, in a box in the middle of the screen.
func (st *stage) title(title, note string) {
	st.chapter++

	if !st.centered {
		// Top to bottom, a section is the heading of each chapter. A section
		// brings its own blank line, so the log needs none by hand.
		pterm.NewSection(title).WithHint(note).Render()
		st.p.wait(1.5)

		return
	}

	// A terminal has one font size. Capitals with a space between them
	// are the way to make a line look bigger than the text around it.
	big := strings.Join(strings.Split(strings.ToUpper(title), ""), " ")

	// The box has the same width in every chapter, and the centered
	// stack inside it gets the width that the frame and padding leave.
	card := pterm.NewStack(
		pterm.NewBox(
			pterm.NewStack(
				pterm.Bold(pterm.Primary(big)),
				"",
				pterm.Muted(note),
			).WithAlign(pterm.AlignCenter),
		).
			WithBorder(pterm.BorderDouble).
			WithTone(pterm.TonePrimary).
			WithPadding(2, 3).
			WithWidth(bannerCols),
	).WithAlign(pterm.AlignCenter)

	st.empty(lines(card))
	card.Render()
	st.p.wait(5)
}

// top is a scene for a printer that belongs at the top left of the
// output and spans its width, like the header of a program. It stays
// where it belongs, and the caption stands in the middle.
func (st *stage) top(name, note string, v pterm.Viewer) {
	if !st.centered {
		st.show(name, note, v)

		return
	}

	pterm.Clear()
	pterm.Println(v)

	height := lines(v)
	if rest := (pterm.Default().Height()-1)/2 - height; rest > 0 {
		pterm.Print(strings.Repeat("\n", rest))
	}

	pterm.NewStack(caption(name, note)).WithAlign(pterm.AlignCenter).Render()
	st.p.wait(3.5)
}

// show is a scene with one static printer. It stays on the screen as long
// as a first-time reader needs: 2.5 seconds and 0.4 seconds for each
// line.
func (st *stage) show(name, note string, v pterm.Viewer) {
	// The view is measured at the width it gets, so that the column of
	// the scene is exactly as wide as the printer.
	c := pterm.Default().Canvas()
	text := v.View(c)

	width := 0
	for line := range strings.SplitSeq(text, "\n") {
		width = max(width, c.Cells(line))
	}

	height := strings.Count(text, "\n") + 1

	st.scene(name, note, width, height, func() error {
		pterm.Println(v)

		return nil
	})

	st.p.wait(2.5 + 0.4*float64(height))
}

// play is a scene with a live printer or a prompt, run by fn in a column
// of width columns. height is how many lines it takes at most, for the
// vertical place. fn sets its own pace; once it returns, the final lines
// stay on the screen for a moment.
func (st *stage) play(name, note string, width, height int, fn func() error) error {
	err := st.scene(name, note, width, height, fn)
	st.p.wait(2.5)

	return err
}

// playUnder is play with a head above the prompt: a view that shows the
// state before fn runs and, drawn again, the state after it. head gets
// false for the first and true for the second. Top to bottom there is no
// head.
func (st *stage) playUnder(name, note string, head func(done bool) pterm.Viewer, width, height int, fn func() error) error {
	if !st.centered {
		return st.play(name, note, width, height, fn)
	}

	// draw starts the scene again with the head in one of its states.
	// The height is the same both times, so nothing jumps.
	draw := func(done bool) {
		st.empty(2 + lines(head(done)) + 1 + height)
		pterm.NewStack(caption(name, note)).WithAlign(pterm.AlignCenter).Render()
		pterm.Println()
		pterm.Println(head(done))
		pterm.Println()
	}

	draw(false)
	st.p.wait(1)

	err := pterm.NewInset().WithWidth(width).Run(fn)
	if err != nil {
		return err
	}

	// The answered line of the prompt stays for a moment. Then the head
	// takes the answer over.
	st.p.wait(1.5)
	draw(true)
	st.p.wait(3)

	return nil
}

// scene clears the screen, puts the caption above the middle and runs fn
// in a centered column of width columns.
func (st *stage) scene(name, note string, width, height int, fn func() error) error {
	line := caption(name, note)

	if !st.centered {
		// Top to bottom, every scene is a paragraph of the log.
		pterm.Println()
		pterm.Println(line)

		return fn()
	}

	// The caption and a blank line stand above the content.
	st.empty(height + 2)
	pterm.NewStack(line).WithAlign(pterm.AlignCenter).Render()
	pterm.Println()

	// A beat to read the caption before anything moves.
	st.p.wait(1)

	// Width is the content width; the inset never makes it wider than the
	// terminal, and it moves to the new middle when the terminal is
	// resized while a spinner or a prompt runs.
	return pterm.NewInset().WithWidth(width).Run(fn)
}

// empty clears the screen and moves the cursor down so that content of
// height lines ends up in the vertical middle.
func (st *stage) empty(height int) {
	pterm.Clear()

	if top := (pterm.Default().Height() - height) / 2; top > 0 {
		pterm.Print(strings.Repeat("\n", top))
	}
}

// caption names the printer of a scene, with a short note behind it.
func caption(name, note string) string {
	if note == "" {
		return pterm.Accent(name)
	}

	return pterm.Accent(name) + pterm.Faint("  ·  ") + pterm.Muted(note)
}

// lines returns how many lines v takes on the default output.
func lines(v pterm.Viewer) int {
	return strings.Count(v.View(pterm.Default().Canvas()), "\n") + 1
}
