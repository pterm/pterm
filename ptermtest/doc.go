// Package ptermtest helps to test code that prints with PTerm. It gives a
// test a terminal that exists only in memory: an output to print on, keys
// to answer prompts with, and the screen a person would see at the end.
//
// A function that takes a [pterm.Output] is tested in three lines:
//
//	func TestReport(t *testing.T) {
//		term := ptermtest.New(t)
//		Report(term.Output(), rows)
//		if got, want := term.Screen(), "✓ 3 rows written"; got != want {
//			t.Errorf("Report printed:\n%s\nwant:\n%s", got, want)
//		}
//	}
//
// Code that prints on the default output is tested the same way after
// pterm.SetDefault(term.Output()); put the old default back when the test
// ends:
//
//	old := pterm.Default()
//	pterm.SetDefault(term.Output())
//	t.Cleanup(func() { pterm.SetDefault(old) })
//
// # Two kinds of terminal
//
// [New] returns a static terminal, the kind a pipe, CI or a coding agent
// gives a program: nothing is animated, a spinner prints a start line and
// a final line, and a prompt returns its default answer or
// [pterm.ErrNotInteractive]. Use it for everything that only prints, and
// to test what a program does where nobody can answer.
//
// [NewInteractive] returns a terminal with a person at it: prompts open
// and read the keys the test scripted, and live printers redraw in place.
//
// Both are pinned, so a test gives the same result on every machine: 80
// columns and 24 rows, no colors, Unicode glyphs, the dark theme, and no
// environment variable changes the look. Change a setting on the output,
// with the same methods a program uses:
//
//	out := term.Output().WithWidth(40).WithGlyphs(pterm.GlyphsASCII())
//
// What is printed on out still arrives on the screen of term.
//
// # Answering prompts
//
// Script the keys before the code under test asks. Prompts take them in
// order, one prompt after the other:
//
//	func TestSetup(t *testing.T) {
//		term := ptermtest.NewInteractive(t)
//		term.Type("acme")                    // the Input "Project name"
//		term.Press("enter")
//		term.Press("down", "enter")          // the Select "Region": second option
//		term.Press("y")                      // the Confirm "Create it?"
//
//		cfg, err := Setup(term.Output())
//		if err != nil {
//			t.Fatal(err)
//		}
//		want := "✓ Project name  acme\n" +
//			"✓ Region  eu-west-1\n" +
//			"✓ Create it?  yes"
//		if got := term.Screen(); got != want {
//			t.Errorf("screen:\n%s\nwant:\n%s", got, want)
//		}
//		_ = cfg // holds what the keys chose
//	}
//
// The lines a prompt or a live printer leaves are fixed text, and each
// type shows its own in its doc comment: mark, text, two spaces, answer or
// hint. Compare the screen with ==.
//
// The input ends behind the last scripted key. A prompt that still waits
// then returns [pterm.ErrInputClosed], so a test with too few keys fails
// with an error and does not hang. Keys that nobody read fail the test
// when it ends. To test a cancel, press "esc"; to test an interrupt,
// press "ctrl+c": the prompt returns [pterm.ErrInterrupted] and the test
// process stays alive.
//
// # What the screen holds
//
// [Terminal.Screen] returns the text a person sees when the code is done:
// a spinner that finished is its final line, an answered prompt is its
// answered line, and what a transient spinner printed is gone. It is plain
// text. To check colors and attributes, ask for them and read
// [Terminal.StyledScreen]:
//
//	out := term.Output().WithColorLevel(color.LevelTrueColor)
//
// # Time
//
// A spinner, a progress bar and a flow show how long they took only when
// that was a second or more, so the screen of quick code holds no times.
//
// PTerm takes the time from package time. For code that waits, and to test
// what a spinner shows while it runs, run the test in a [testing/synctest]
// bubble: time moves only when the test sleeps, so every elapsed time on
// the screen is exact.
//
// # Without this package
//
// Everything here is convenience. A test can also print into a buffer
// through an output it pins itself, see "Testing" at [pterm.Output].
package ptermtest
