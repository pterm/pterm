package main

import (
	"strings"

	"github.com/pterm/pterm"
)

// A stage plays the show as a slide show. Every card and every scene
// starts on an empty screen, and its content stands in the middle.
//
// Two PTerm calls do the work. pterm.Clear empties the screen. An Inset
// puts everything that prints while it is open in a centered column,
// spinners and prompts too. Both do nothing in a pipe, in CI or under a
// coding agent. There the show prints a plain log from top to bottom,
// with no pauses.
//
// Most chapters put decoration around their printers: a frame, a state
// that changes, a counter. The decoration is made of PTerm printers too.
// In a pipe the chapters leave it out.
type stage struct {
	p player

	// centered is false where the terminal is too small to center
	// anything, and where the screen cannot be cleared.
	centered bool

	// chapter counts the chapter cards shown so far.
	chapter int

	// curtain is an empty area that stays open for the whole show. While
	// an area is open, the cursor is hidden. So no cursor blinks next to
	// a card.
	curtain *pterm.RunningArea
}

// The smallest terminal that the show centers on. In a smaller terminal
// the scenes play from top to bottom like the log of a pipe, at the
// normal pace.
const (
	minCols = 60
	minRows = 16
)

// bannerCols is the width of the banner that opens a chapter.
const bannerCols = 58

func newStage(p player) *stage {
	// Width follows PTERM_WIDTH. With a small PTERM_WIDTH the show plays
	// from top to bottom too.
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

// cover shows a card of the show: content alone in the middle of the
// screen.
func (st *stage) cover(content ...any) {
	card := pterm.NewStack(content...).WithAlign(pterm.AlignCenter)

	if !st.centered {
		// Only the first card stands at the top. The last card gets a
		// blank line above it, like the scenes before it.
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

// title starts a chapter with a banner in the middle of the screen: a box
// with the title in spaced capitals and one muted line.
func (st *stage) title(title, note string) {
	st.chapter++

	if !st.centered {
		// From top to bottom, a section is the heading of each chapter. A
		// section prints its own blank line above it.
		pterm.NewSection(title).WithHint(note).Render()
		st.p.wait(1.5)

		return
	}

	// A terminal has one font size. Capitals with spaces between them
	// make a line look bigger than the text around it.
	big := strings.Join(strings.Split(strings.ToUpper(title), ""), " ")

	// The box has the same width in every chapter. The centered stack in
	// it gets the width that the frame and the padding leave.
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

// top is a scene for a printer that stands at the top left of the output
// and fills its width, like the header of a program. The printer stays
// there, and the caption stands in the middle.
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

// show is a scene with one static printer. It stays on the screen for
// 2.5 seconds and 0.4 seconds more for each line. That is enough time for
// a person who reads it for the first time.
func (st *stage) show(name, note string, v pterm.Viewer) {
	width, height := size(v)

	_ = st.scene(name, note, width, height, nil, func() error {
		pterm.Println(v)

		return nil
	}) // nothing in it fails

	st.p.wait(2.5 + 0.4*float64(height))
}

// showUnder is show with a head above the printer. From top to bottom
// there is no head.
func (st *stage) showUnder(name, note string, head pterm.Viewer, width, height int, v pterm.Viewer) {
	if !st.centered {
		st.show(name, note, v)

		return
	}

	st.head(name, note, head, height)

	_ = pterm.NewInset().WithWidth(width).Run(func() error {
		pterm.Println(v)

		return nil
	}) // nothing in it fails

	st.p.wait(2.5 + 0.4*float64(lines(v)))
}

// animate is a scene that an area draws again and again. Frame i shows
// view(i) for step seconds, in the decoration that dress puts around it.
// The last frame stays. Nothing else prints while the area runs, so each
// frame replaces the one before it in the same place.
//
// From top to bottom nothing is drawn again and there is no decoration.
// The scene prints the last view once, like show.
func (st *stage) animate(name, note string, frames int, step float64, view func(i int) pterm.Viewer, dress func(i int, v pterm.Viewer) pterm.Viewer) {
	last := view(frames - 1)

	if !st.centered {
		st.show(name, note, last)

		return
	}

	// dress gives every frame the same size, so the last frame has the
	// size of all of them.
	width, height := size(dress(frames-1, last))

	var area *pterm.RunningArea

	// The first frame is on the screen while the caption is read.
	first := func() {
		area = pterm.NewArea().Start()
		area.Update(dress(0, view(0)))
	}

	_ = st.scene(name, note, width, height, first, func() error {
		defer area.Stop()

		for i := range frames {
			area.Update(dress(i, view(i)))
			st.p.wait(step)
		}

		return nil
	}) // nothing in it fails

	st.p.wait(2 + 0.3*float64(lines(last)))
}

// play is a scene with a live printer or a prompt, which fn runs in a
// column of width columns. height is the most lines it takes, for the
// vertical position. fn sets its own pace. When it returns, its last
// lines stay on the screen for a moment.
func (st *stage) play(name, note string, width, height int, fn func() error) error {
	err := st.scene(name, note, width, height, nil, fn)
	st.p.wait(2.5)

	return err
}

// playUnder is play with a head above the printer. The head shows the
// state before fn runs. After fn, the stage draws the scene again, and
// the head shows the new state. head gets false for the first state and
// true for the second. From top to bottom there is no head.
//
// The head cannot be an area. The last line of a live printer or a prompt
// prints as normal output, and normal output prints above every open area.
// So the scene is drawn again with the head as normal output.
func (st *stage) playUnder(name, note string, head func(done bool) pterm.Viewer, width, height int, fn func() error) error {
	if !st.centered {
		return st.play(name, note, width, height, fn)
	}

	st.head(name, note, head(false), height)
	st.p.wait(1)

	err := pterm.NewInset().WithWidth(width).Run(fn)
	if err != nil {
		return err
	}

	// The last line of the printer stays for a moment. Then the head
	// shows the result.
	st.p.wait(1.5)
	st.head(name, note, head(true), height)
	st.p.wait(3)

	return nil
}

// head clears the screen and prints the caption and the head of a scene.
// The printer below the head gets height lines. With the same heights the
// content is in the same place every time, so nothing moves when a scene
// draws its head again.
func (st *stage) head(name, note string, head pterm.Viewer, height int) {
	st.empty(2 + lines(head) + 1 + height)
	pterm.NewStack(caption(name, note)).WithAlign(pterm.AlignCenter).Render()
	pterm.Println()
	pterm.NewStack(head).WithAlign(pterm.AlignCenter).Render()
	pterm.Println()
}

// scene clears the screen, puts the caption above the middle and runs fn
// in a centered column of width columns. If first is not nil, it draws
// content before the pause for the caption. Then the frame of a chapter
// stays on the screen between two scenes.
func (st *stage) scene(name, note string, width, height int, first func(), fn func() error) error {
	line := caption(name, note)

	if !st.centered {
		// From top to bottom, every scene is a paragraph of the log.
		pterm.Println()
		pterm.Println(line)

		if first != nil {
			first()
		}

		return fn()
	}

	// The caption and a blank line stand above the content.
	st.empty(height + 2)
	pterm.NewStack(line).WithAlign(pterm.AlignCenter).Render()
	pterm.Println()

	// Width is the width of the content. The inset never makes it wider
	// than the terminal. When the terminal changes its size while a
	// spinner or a prompt runs, the inset moves to the new middle.
	return pterm.NewInset().WithWidth(width).Run(func() error {
		if first != nil {
			first()
		}

		// A pause to read the caption before anything moves.
		st.p.wait(1)

		return fn()
	})
}

// empty clears the screen and moves the cursor down. Then content of
// height lines is in the vertical middle.
func (st *stage) empty(height int) {
	pterm.Clear()

	if top := (pterm.Default().Height() - height) / 2; top > 0 {
		pterm.Print(strings.Repeat("\n", top))
	}
}

// caption names the printer of a scene, with a short note after it.
func caption(name, note string) string {
	if note == "" {
		return pterm.Accent(name)
	}

	return pterm.Accent(name) + pterm.Faint("  ·  ") + pterm.Muted(note)
}

// size returns how many columns and lines v takes on the default output.
func size(v pterm.Viewer) (width, height int) {
	c := pterm.Default().Canvas()
	text := v.View(c)

	for line := range strings.SplitSeq(text, "\n") {
		width = max(width, c.Cells(line))
	}

	return width, strings.Count(text, "\n") + 1
}

// lines returns how many lines v takes on the default output.
func lines(v pterm.Viewer) int {
	return strings.Count(v.View(pterm.Default().Canvas()), "\n") + 1
}
