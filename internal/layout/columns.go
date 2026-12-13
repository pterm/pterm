package layout

// FitFloor is the width that [FitColumns] leaves a fit column for as long as
// the table fits without going below it. Columns that are narrower by nature
// keep their width.
const FitFloor = 12

// Column describes one table column for [FitColumns]. The zero value is a
// column without content: it has no width, is never narrowed and is never
// left out.
type Column struct {
	// Width is the natural width: the widest cell, header included.
	Width int
	// Min is the width the column keeps for as long as other columns can
	// still give up space. A column is at least Min wide even if its cells
	// are narrower.
	Min int
	// Max caps the width; 0 means no cap. Max wins over Min.
	Max int
	// Fit allows the column to become narrower than its width. The caller
	// then wraps or truncates its cells.
	Fit bool
	// Optional allows the column to be left out when the table does not fit.
	Optional bool
}

// FitColumns chooses column widths for a table whose columns are gap columns
// apart and which must fit into budget columns. It returns the width of every
// column, which columns to leave out, and whether the table fits. A column
// that is left out has width 0 and takes no gap. A budget below 1 means the
// width is unknown: every column then gets its natural width.
//
// Every column starts at its natural width, raised to Min and capped by Max.
// While the table is wider than the budget, FitColumns shrinks it in this
// order and stops as soon as it fits:
//
//  1. Leave out optional columns, rightmost first. All optional columns go
//     before any column gets narrower, however little narrowing would do.
//  2. Narrow fit columns, but not below their Min.
//  3. Narrow fit columns further, but not below FitFloor.
//  4. Narrow fit columns further, down to one column each.
//
// A table that is still too wide cannot fit: the columns that may not shrink
// take more than the budget. FitColumns then reports false and returns the
// natural widths with no column left out, so the caller can let the whole
// table overflow or lay its rows out another way.
//
// Steps 2 to 4 take columns from the widest down: they lower a common level
// that caps all fit columns until the table fits, so narrow columns keep their
// width while wide ones lose most. Columns left with one extra column of
// rounding space are the leftmost ones at that level.
func FitColumns(cols []Column, gap, budget int) (widths []int, dropped []bool, ok bool) {
	gap = max(gap, 0)
	widths = make([]int, len(cols))
	dropped = make([]bool, len(cols))

	for i, c := range cols {
		widths[i] = c.start()
	}

	excess := total(widths, dropped, gap) - budget
	if budget < 1 || excess <= 0 {
		return widths, dropped, true
	}

	for i := len(cols) - 1; i >= 0 && excess > 0; i-- {
		if cols[i].Optional {
			dropped[i] = true
			widths[i] = 0
			excess = total(widths, dropped, gap) - budget
		}
	}

	// Each step lowers the floors of the fit columns and shrinks again.
	steps := [...]func(c Column, width int) int{
		func(c Column, width int) int { return max(min(c.Min, c.limit()), min(width, FitFloor)) },
		func(_ Column, width int) int { return min(width, FitFloor) },
		func(_ Column, width int) int { return min(width, 1) },
	}

	floors := make([]int, len(cols))

	for _, floor := range steps {
		for i, c := range cols {
			floors[i] = widths[i]
			if c.Fit && !dropped[i] {
				floors[i] = floor(c, widths[i])
			}
		}

		excess = shrink(widths, floors, excess)
	}

	if excess > 0 {
		for i, c := range cols {
			widths[i] = c.start()
			dropped[i] = false
		}

		return widths, dropped, false
	}

	return widths, dropped, true
}

// start returns the width a column has before any shrinking.
func (c Column) start() int {
	w := max(c.Width, c.Min, 0)
	if c.Max > 0 {
		w = min(w, c.Max)
	}

	return w
}

// limit returns Max, or a width no column reaches when Max is 0.
func (c Column) limit() int {
	if c.Max > 0 {
		return c.Max
	}

	return int(^uint(0) >> 1)
}

func total(widths []int, dropped []bool, gap int) int {
	sum, n := 0, 0

	for i, w := range widths {
		if !dropped[i] {
			sum += w
			n++
		}
	}

	if n > 1 {
		sum += gap * (n - 1)
	}

	return sum
}

// shrink lowers widths, never below floors, by up to excess columns in
// total. It caps all widths at one level, chosen as the highest level that
// removes enough, then returns columns to the leftmost capped widths until
// exactly excess is removed. It returns how much excess is left.
func shrink(widths, floors []int, excess int) int {
	if excess <= 0 {
		return excess
	}

	removed := func(level int) int {
		sum := 0
		for i, w := range widths {
			sum += w - max(floors[i], min(w, level))
		}

		return sum
	}

	if all := removed(0); all <= excess {
		copy(widths, floors)

		return excess - all
	}

	// Find the highest level that still removes enough. removed falls as
	// level rises, and removed(0) is known to be enough.
	lo, hi := 0, 0
	for _, w := range widths {
		hi = max(hi, w)
	}

	for lo < hi {
		mid := lo + (hi-lo+1)/2
		if removed(mid) >= excess {
			lo = mid
		} else {
			hi = mid - 1
		}
	}

	extra := removed(lo) - excess

	for i, w := range widths {
		capped := max(floors[i], min(w, lo))
		if extra > 0 && w > lo && capped == lo {
			capped++
			extra--
		}

		widths[i] = capped
	}

	return 0
}
