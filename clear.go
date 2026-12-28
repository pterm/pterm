package pterm

// Clear clears the terminal of the default output, see [Output.Clear].
func Clear() {
	Default().Clear()
}

// Clear erases the terminal that the output prints to and puts the cursor
// in its top left corner, for a program that shows one screen after the
// other. The scrollback of the terminal stays.
//
// Only an interactive terminal is cleared. On a static output, in a pipe,
// a file, CI or under an AI agent, and on a quiet output, Clear does
// nothing, so a log of the program keeps every line.
//
// After a clear the top of the screen counts as the start of the output:
// the next printer gets no blank line in front of it, see "Blank lines" in
// the package documentation. What runs goes on at the top:
//
//   - A live printer or prompt that is open stays open and is drawn again
//     from the top row. Its final line lands at the top as well.
//   - A [Flow] that is open goes on with its rail at the top; its start
//     line is gone with the rest.
//   - An [Inset] that is open stays open, and the next line starts in its
//     column.
//   - While a fullscreen [Area] runs, the terminal it hides is cleared when
//     the area stops, and lines printed before the clear are dropped.
func (o *Output) Clear() {
	t := o.target(streamOut)
	if t.set.quiet || !t.live {
		return
	}

	rs := &openRails

	rs.print.Lock()
	defer rs.print.Unlock()

	t.shared.fail(t.sw.Clear())

	*t.spacing() = spacing{}

	for _, r := range rs.list() {
		if sameDest(r.dest, t.dest) {
			r.last, r.mid, r.blanks = pieceBlank, false, 0
		}
	}
}
