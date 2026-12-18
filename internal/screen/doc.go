// Package screen is the live rendering engine of pterm: the one owner of the
// cursor of each terminal.
//
// Output reaches a terminal through a [Writer]. All writers of one terminal
// share one screen, so standard output and standard error of a process
// coordinate when both are the same terminal.
//
// A [Region] is a block of lines pinned below the scrolling output. Spinners,
// progress bars, areas and prompts are regions. Regions stack in the order
// they were opened and close in any order. Output written through a Writer
// while regions are open appears above them: the screen erases the regions,
// prints the output and draws the regions again, all in one write.
//
// # Frames
//
// Every change of the terminal is one Write call, wrapped in synchronized
// output so the terminal shows it at once. A frame moves the cursor up by the
// number of rows the regions take at the current width, so lines that the
// terminal wraps are erased completely. When the width changed since the last
// frame and a drawn line takes more than one row at the old or the new
// width, the row count of what is drawn is unknown; the screen leaves it
// where it is and draws below it.
//
// The regions never take more rows than the terminal has, because a row
// that scrolled off the top cannot be erased again. When they need more,
// every region keeps at least one row and the tallest gives up rows first.
// A region that got fewer rows than it has lines shows its first lines, or
// with [Options.Tail] its last, and a marker line for the others. The
// lines come back when there is room, and final content is never cut.
//
// A region opened with [Options.Fullscreen] has the alternate screen of the
// terminal to itself. The screen switches to it when the region opens and
// back when it closes, also for a signal and for [Restore]. In between the
// main screen stays as it was: the other regions are not drawn on it, and
// normal output and the final content of other regions wait. Nothing of
// that is lost; it is printed in order once the main screen is back.
//
// The cursor of the terminal is hidden while live regions are open, unless
// the content of a region asks for it with [Content.Cursor]. The frame then
// leaves the cursor in that cell and shows it, which is how a prompt marks
// the place where the user types.
//
// The terminal does not echo typed characters while live regions are open,
// if [Config.DisableEcho] is set: an echoed Enter would move the cursor
// away from where the next frame expects it.
//
// Updates of region content are limited to one frame per
// [Config.FrameInterval]. The first update after a pause is drawn at once,
// later ones wait for the next slot, and closing a region never waits.
// Normal output is paced the same way, so a burst of lines redraws the
// regions once per interval and not once per line.
//
// # Control characters
//
// The screen has to know how many rows the regions take, so it passes their
// content through [Config.Sanitize]: tabs become spaces, and control
// characters and escape sequences other than SGR and OSC 8 are removed.
// Entries get the same treatment. Normal output is the byte stream of the
// program and passes unchanged; see [Writer.Write] for what cursor movement
// in it does.
//
// # Styles
//
// The screen follows the SGR and OSC 8 sequences in the normal output of a
// terminal. A style or a hyperlink that one write leaves open still holds
// for the next write, however many frames lie between the two, and nothing
// else is drawn in it: not a region, not an entry, not the prefix of a
// decorator. Every line of a region or an entry closes what it opens, and
// the next line of the same content opens it again. The style of a mark ends
// with the mark.
//
// What the screen opens again is the state and not the history: one
// sequence for each attribute and color that is still set, with the
// parameter the output used. Output that changes its colors for hours costs
// no more than output that sets them once.
//
// # Decorators
//
// A screen can carry a stack of [Decorator] values, pushed with
// [Writer.Push]. Each puts its prefix in front of every line on the screen:
// normal output, final content and the rows of regions. An entry, which is
// output written with [Writer.WriteEntry] or the content of a region, can
// carry a mark for its first line. A decorator with a Mark function puts
// the mark in place of its prefix; that is how the glyph of a status line
// lands on the rail of a flow. A decorator with [Decorator.Margins] keeps
// blank cells free on both sides of every line, and asks for them again
// when the width changes: that is how an inset centers a column. Lines
// under a decorator are wrapped by the screen, and views and
// [Writer.Width] see the width that is left.
//
// # Clearing
//
// [Writer.Clear] erases the terminal and starts over in its top left
// corner. Regions that are open stay open and are drawn again from the top
// row, and decorators stay pushed. Static writers clear nothing.
//
// # Signals
//
// While a live region is open or a decorator with an OnInterrupt callback
// is pushed, the package handles the signals that end a program and that
// a handler can catch: SIGINT and SIGTERM, and on Unix also SIGHUP and
// SIGQUIT. It runs the [Options.OnInterrupt] callbacks of the regions,
// then the [Decorator.OnInterrupt] callbacks, closes every live region
// with its last content, shows the cursor, removes its handler and sends
// the same signal to the process again, so the default action ends the
// program as if the package had not been there. No handler is installed
// while neither is open, and none for a signal that the program ignores.
//
// Windows cannot signal a single process, so the package ends the process
// there instead, with the exit status of a program that Ctrl+C ended.
// Everywhere else the package never exits.
//
// A program with its own os/signal handler receives the signal from the Go
// runtime at the same time as this package, and a second time when the
// package sends it again. Such a program sets [Config.NoReraise].
//
// On Unix the package also handles SIGTSTP, which Ctrl+Z sends, and
// SIGCONT. Before the process stops, the regions leave the terminal, the
// cursor shows and the echo the package turned off is on again. Modes that
// others set stay as they are: the raw mode of a prompt that reads keys
// remains, and the shell resets it when it takes the terminal. When the
// process runs again, the regions are drawn anew on the row where the
// cursor is. Go cannot take the default action for SIGTSTP once a handler
// was installed for it, so the package stops the process with SIGSTOP: the
// shell reports the job as stopped by that signal, and a handler of the
// program for SIGTSTP cannot prevent the stop.
//
// A program that ends in another way calls [Restore] first, which does the
// same to the terminals and sends no signal.
//
// # Static mode
//
// A region of a Writer whose [Config.Live] is false is static: nothing is
// drawn in place and no escape sequence is written. The region prints its
// final content when it closes, and before that the first line of its first
// content if it was opened with [Options.Announce]. Callers therefore never
// branch on the mode themselves.
package screen
