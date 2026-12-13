package main

import (
	"fmt"
	"strings"
	"time"

	"github.com/pterm/pterm"
)

// coverSeconds is how long the cover stays on the screen.
const coverSeconds = 15

const tagline = "Make your Go CLI look good"

func today() string {
	return "Recorded on " + time.Now().Format("2 January 2006")
}

// logo is the PTerm logo in the two main colors of the theme.
func logo() pterm.BigText {
	return pterm.NewBigText("PTerm").WithGradient(pterm.TonePrimary, pterm.ToneAccent)
}

// paint colors text in a tone of the theme.
func paint(tone pterm.Tone, a ...any) string {
	return pterm.Default().Canvas().Sprint(tone, a...)
}

// urgency is the color of the countdown: green, then yellow, then red.
func urgency(left float64) pterm.Tone {
	switch {
	case left > 10:
		return pterm.ToneSuccess
	case left > 5:
		return pterm.ToneWarning
	default:
		return pterm.ToneDanger
	}
}

// seconds rounds the time that is left up, so the count ends at 1.
func seconds(left float64) int {
	return int(left) + 1
}

// playCover shows the cover for 15 seconds. An area redraws it ten times
// a second, so the bar of the countdown moves smoothly.
func (st *stage) playCover() {
	if !st.centered {
		pterm.Println(cover(0))

		return
	}

	st.empty(lines(cover(coverSeconds)))

	area := pterm.NewArea().WithTransient(true).Start()
	defer area.Stop()

	const step = 0.1
	for left := float64(coverSeconds); left > 0; left -= step {
		area.Update(cover(left))
		st.p.tick(step)
	}
}

// cover draws the first screen for the seconds that are left: the logo
// in a double frame, and below it a bar that runs out.
func cover(left float64) pterm.Viewer {
	const cells = 40

	full := int(left / coverSeconds * cells)
	bar := paint(urgency(left), strings.Repeat("━", full)) + pterm.Faint(strings.Repeat("━", cells-full))

	return pterm.NewStack(
		pterm.NewBox(
			pterm.NewStack(logo(), "", pterm.Bold(tagline)).WithAlign(pterm.AlignCenter),
		).
			WithBorder(pterm.BorderDouble).
			WithTone(pterm.TonePrimary).
			WithTitle("v0.13").
			WithTitleAlign(pterm.AlignCenter).
			WithFooter(today()).
			WithPadding(1, 6),
		"",
		bar,
		pterm.Muted("The demo starts in ")+paint(urgency(left), fmt.Sprintf("%d s", seconds(left))),
	).WithAlign(pterm.AlignCenter)
}
