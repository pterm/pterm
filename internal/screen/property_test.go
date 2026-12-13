package screen

import (
	"fmt"
	"math/rand/v2"
	"slices"
	"strings"
	"testing"
	"testing/synctest"
)

// TestRandomOperations runs random sequences of writes, region updates,
// closes and decorator changes against a virtual terminal. After every step
// the terminal must show what a simple model of the screen expects.
func TestRandomOperations(t *testing.T) {
	seeds := uint64(200)
	if testing.Short() {
		seeds = 30
	}

	for seed := range seeds {
		t.Run(fmt.Sprintf("seed=%d", seed), func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) { runRandomOperations(t, seed) })
		})
	}
}

func runRandomOperations(t *testing.T, seed uint64) {
	t.Helper()

	rng := rand.New(rand.NewPCG(seed, 1)) //nolint:gosec // a seeded generator makes failures repeatable

	cols := []int{7, 12, 20, 33}[rng.IntN(4)]
	rows := []int{5, 8, 40}[rng.IntN(3)]

	v := newVT(cols, rows)
	w := NewWriter(v, v.config())
	second := NewWriter(alias{v}, v.config())

	m := &model{cols: cols, rows: rows}

	var (
		regions []*Region
		pops    []func()
		log     []string
	)

	// Whatever happens, nothing may stay open: a leftover goroutine would
	// bring the bubble down and hide the actual failure.
	defer func() {
		for _, r := range regions {
			r.Erase()
		}

		for _, pop := range pops {
			pop()
		}
	}()

	text := func(maxLines int) string {
		lines := make([]string, 1+rng.IntN(maxLines))
		for i := range lines {
			lines[i] = randomLine(rng, cols)
		}

		return strings.Join(lines, "\n")
	}

	mark := func() string {
		if rng.IntN(3) == 0 {
			return "* "
		}

		return ""
	}

	const steps = 60

	for step := range steps {
		var op string

		switch k := rng.IntN(20); {
		case k < 4:
			s := text(2)
			op = fmt.Sprintf("Write(%q)", s+"\n")

			fmt.Fprintln(w, s)
			m.write(s + "\n")

		case k < 5:
			s := randomLine(rng, cols)
			op = fmt.Sprintf("second stream Write(%q)", s+"\n")

			fmt.Fprintln(second, s)
			m.write(s + "\n")

		case k < 7:
			s := randomLine(rng, cols)
			op = fmt.Sprintf("Write(%q)", s)

			fmt.Fprint(w, s)
			m.write(s)

		case k < 8:
			mk, s := mark(), text(2)
			op = fmt.Sprintf("WriteEntry(%q, %q)", mk, s)

			if err := w.WriteEntry(Content{Mark: mk, Text: s}); err != nil {
				t.Fatal(err)
			}

			m.entry(mk, s)

		case k < 10 && len(regions) < 4:
			tail := rng.IntN(3) == 0
			op = fmt.Sprintf("Open(tail %v)", tail)

			regions = append(regions, w.Open(Options{Tail: tail}))

			m.open(tail)

		case k < 14 && len(regions) > 0:
			i := rng.IntN(len(regions))
			mk, s := mark(), ""

			if rng.IntN(6) > 0 {
				s = text(4)
			}

			op = fmt.Sprintf("region %d Set(%q, %q)", i, mk, s)

			regions[i].Set(Content{Mark: mk, Text: s})
			m.regions[i] = content{mark: mk, text: s, tail: m.regions[i].tail}

		case k < 15 && len(regions) > 0:
			i := rng.IntN(len(regions))
			op = fmt.Sprintf("region %d SetFunc(bar)", i)

			regions[i].SetFunc(func(size Size) Content { return Text(strings.Repeat("=", size.Cols)) })
			m.regions[i] = content{bar: true, tail: m.regions[i].tail}

		case k < 16 && len(regions) > 0:
			i := rng.IntN(len(regions))
			mk, s := mark(), text(3)
			op = fmt.Sprintf("region %d Finish(%q, %q)", i, mk, s)

			regions[i].Finish(Content{Mark: mk, Text: s})
			regions = slices.Delete(regions, i, i+1)
			m.finish(i, mk, s)

		case k < 17 && len(regions) > 0:
			i := rng.IntN(len(regions))
			op = fmt.Sprintf("region %d Erase", i)

			regions[i].Erase()
			regions = slices.Delete(regions, i, i+1)
			m.erase(i)

		case k < 18 && len(pops) < 2:
			d := modelDecorators[rng.IntN(len(modelDecorators))]
			op = fmt.Sprintf("Push(%q)", d.Prefix)

			pops = append(pops, w.Push(d))
			m.decos = append(m.decos, d)

		case k < 19 && len(pops) > 0:
			i := rng.IntN(len(pops))
			op = fmt.Sprintf("pop decorator %d", i)

			pops[i]()
			pops = slices.Delete(pops, i, i+1)
			m.pop(i)

		default:
			op = "nothing"
		}

		log = append(log, op)

		// Some steps follow each other at once, so that updates meet a
		// frame that is still waiting for its slot.
		if step < steps-1 && rng.IntN(3) == 0 {
			continue
		}

		synctest.Sleep(3 * DefaultFrameInterval)

		if got, want := v.text(), m.text(); got != want {
			t.Errorf("seed %d, %dx%d terminal, step %d: text after\n\t%s\n= %q; want %q",
				seed, cols, rows, step, strings.Join(log, "\n\t"), got, want)

			return
		}

		if got, want := v.cursorHidden(), len(regions) > 0; got != want {
			t.Errorf("seed %d, step %d: cursor hidden after %s = %v; want %v", seed, step, op, got, want)

			return
		}
	}
}

// randomLine returns a line that takes between no cell and a bit more than
// two rows of the terminal.
func randomLine(rng *rand.Rand, cols int) string {
	const letters = "abcdefghijklmnopqrstuvwxyz    "

	var n int

	switch rng.IntN(5) {
	case 0:
		n = cols
	case 1:
		n = rng.IntN(cols*5/2 + 1)
	default:
		n = rng.IntN(cols + 1)
	}

	b := make([]byte, n)
	for i := range b {
		b[i] = letters[rng.IntN(len(letters))]
	}

	return string(b)
}

// modelDecorators are the decorators the random operations push: one that
// takes marks into its prefix and one that does not.
var modelDecorators = []Decorator{
	{Prefix: "| ", Mark: func(mark string) string { return strings.TrimSpace(mark) + " " }},
	{Prefix: "> "},
}

// content is what a region of the model shows.
type content struct {
	mark, text string

	// bar stands for a view that fills the width it is given.
	bar bool

	// tail is the Options.Tail of the region.
	tail bool
}

// model predicts the rows of a terminal behind a screen. It works on whole
// lines and never moves a cursor, so it shares no logic with the frames of
// the screen.
type model struct {
	cols, rows int

	// done are the rows that scrolled past the regions.
	done []string

	// tail is an unfinished line that is visible at the end of the output,
	// held one that waits invisibly for its newline.
	tail, held string

	regions []content
	decos   []Decorator
}

// holding reports whether an unfinished line has to wait.
func (m *model) holding() bool {
	return len(m.regions) > 0 || len(m.decos) > 0
}

// lines returns the lines of an entry under the current decorators.
func (m *model) lines(mark, text string) []string {
	first, rest := mark, strings.Repeat(" ", len(mark))

	for i, d := range slices.Backward(m.decos) {
		if i == len(m.decos)-1 && mark != "" && d.Mark != nil {
			first, rest = d.Mark(mark), d.Prefix
		} else {
			first, rest = d.Prefix+first, d.Prefix+rest
		}
	}

	var out []string

	// One newline at the end of an entry only ends its last line.
	for i, line := range strings.Split(strings.TrimSuffix(text, "\n"), "\n") {
		pieces := []string{line}
		if len(m.decos) > 0 {
			pieces = wrapPieces(line, max(m.cols-len(rest), 1))
		}

		for j, piece := range pieces {
			gutter := rest
			if i == 0 && j == 0 {
				gutter = first
			}

			if piece == "" {
				gutter = strings.TrimRight(gutter, " ")
			}

			out = append(out, gutter+piece)
		}
	}

	return out
}

// print adds lines to the rows that scrolled past the regions.
func (m *model) print(lines ...string) {
	m.done = append(m.done, wrapRows(m.cols, lines...)...)
}

// endTail finishes the visible unfinished line, as the screen does before
// it prints anything that needs a line of its own.
func (m *model) endTail() {
	if m.tail != "" {
		m.print(m.tail)
		m.tail = ""
	}
}

func (m *model) write(s string) {
	if !m.holding() {
		parts := strings.Split(m.tail+s, "\n")
		m.print(parts[:len(parts)-1]...)
		m.tail = parts[len(parts)-1]

		return
	}

	parts := strings.Split(m.held+s, "\n")
	m.held = parts[len(parts)-1]

	if len(parts) == 1 {
		return
	}

	m.endTail()

	for _, line := range parts[:len(parts)-1] {
		m.print(m.lines("", line)...)
	}
}

func (m *model) entry(mark, text string) {
	m.endTail()

	if m.held != "" {
		m.print(m.lines("", m.held)...)
		m.held = ""
	}

	m.print(m.lines(mark, text)...)
}

func (m *model) open(tail bool) {
	if len(m.regions) == 0 {
		m.endTail()
	}

	m.regions = append(m.regions, content{tail: tail})
}

func (m *model) finish(i int, mark, text string) {
	m.regions = slices.Delete(m.regions, i, i+1)

	// Final content without a mark and without text is none.
	if mark != "" || text != "" {
		m.entry(mark, text)
	}

	m.release()
}

func (m *model) erase(i int) {
	m.regions = slices.Delete(m.regions, i, i+1)
	m.release()
}

func (m *model) pop(i int) {
	if len(m.decos) == 1 && len(m.regions) == 0 && m.held != "" {
		// The held line comes out under the decorator that is about to go.
		lines := m.lines("", m.held)
		m.endTail()
		m.print(lines[:len(lines)-1]...)
		m.tail, m.held = lines[len(lines)-1], ""
	}

	m.decos = slices.Delete(m.decos, i, i+1)
}

// release shows the held line when the last region is gone and no decorator
// holds it back.
func (m *model) release() {
	if !m.holding() && m.held != "" {
		m.tail, m.held = m.held, ""
	}
}

// text returns the rows the terminal should hold.
func (m *model) text() string {
	rows := slices.Clone(m.done)

	usable := m.cols
	for _, d := range m.decos {
		usable -= len(d.Prefix)
	}

	// The lines of every region that shows something, and the rows they
	// need.
	var (
		blocks = make([][]string, 0, len(m.regions))
		tails  = make([]bool, 0, len(m.regions))
		needs  = make([]int, 0, len(m.regions))
		total  int
	)

	for _, r := range m.regions {
		var lines []string

		switch {
		case r.bar:
			lines = m.lines("", strings.Repeat("=", max(usable, 1)))
		case r.mark != "" || r.text != "":
			lines = m.lines(r.mark, r.text)
		default:
			continue
		}

		need := len(wrapRows(m.cols, lines...))

		blocks = append(blocks, lines)
		tails = append(tails, r.tail)
		needs = append(needs, need)
		total += need
	}

	// Regions that are taller than the terminal share its rows: the tallest
	// gives up one row at a time until they fit or all are down to one row.
	share := slices.Clone(needs)

	for total > m.rows {
		tallest := slices.Index(share, slices.Max(share))
		if share[tallest] == 1 {
			break
		}

		share[tallest]--
		total--
	}

	// More regions than rows: the first ones do not show.
	for i := 0; total > m.rows; i++ {
		total -= share[i]
		share[i] = 0
	}

	for i, lines := range blocks {
		rows = append(rows, m.clip(lines, tails[i], share[i])...)
	}

	if m.tail != "" {
		rows = append(rows, wrapRows(m.cols, m.tail)...)
	}

	return trimRows(rows)
}

// clip returns the rows of the lines of a region that gets limit rows: all
// of them if they fit, and otherwise lines from one end, as many as fit
// with a marker for the rest.
func (m *model) clip(lines []string, tail bool, limit int) []string {
	if all := wrapRows(m.cols, lines...); len(all) <= limit {
		return all
	}

	kept := func(k int) []string {
		if tail {
			return lines[len(lines)-k:]
		}

		return lines[:k]
	}

	marker := func(hidden int) []string {
		text := fmt.Sprintf("... %d more lines", hidden)
		if hidden == 1 {
			text = "... 1 more line"
		}

		return m.lines("", text)
	}

	for k := len(lines) - 1; k >= 1; k-- {
		shown := slices.Concat(kept(k), marker(len(lines)-k))
		if tail {
			shown = slices.Concat(marker(len(lines)-k), kept(k))
		}

		if rows := wrapRows(m.cols, shown...); len(rows) <= limit {
			return rows
		}
	}

	// Too few rows for a line and the marker: one line if it fits, the
	// marker if that fits, nothing otherwise.
	if rows := wrapRows(m.cols, kept(1)...); len(rows) <= limit {
		return rows
	}

	if rows := wrapRows(m.cols, marker(len(lines))...); len(rows) <= limit {
		return rows
	}

	return nil
}
