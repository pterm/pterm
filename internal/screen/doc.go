// Package screen is the live rendering engine of pterm: the one owner of the
// cursor of each terminal.
//
// Output reaches a terminal through a [Writer]. All writers of one terminal
// share one screen, so standard output and standard error of a process
// coordinate when both are the same terminal. A screen exists only while it
// has work: it is created by the first write or region and dropped when the
// last region closed and the last write returned.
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
// frame, the row count of what is drawn is unknown; the screen leaves it
// where it is and draws below it. Regions that are taller than the terminal
// are cut off with a marker line until they close.
//
// Updates of region content are limited to one frame per
// [Config.FrameInterval]. The first update after a pause is drawn at once,
// later ones wait for the next slot, and closing a region never waits.
//
// # Static mode
//
// A region of a Writer whose [Config.Live] is false is static: nothing is
// drawn in place and no escape sequence is written. The region prints its
// final content when it closes, and before that the first line of its first
// content if it was opened with [Options.Announce]. Callers therefore never
// branch on the mode themselves.
package screen
