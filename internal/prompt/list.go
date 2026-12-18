package prompt

// A List is the cursor and the scroll position of a prompt that shows a
// list, such as a menu. The model owns it, moves it in Key and fits the
// window to the rows it gets in View.
//
// The zero List has its cursor on the first item and shows the list from
// the top.
type List struct {
	// Cursor is the index of the item under the cursor.
	Cursor int

	// top is the first item shown.
	top int
}

// Move moves the cursor by delta items in a list of n, skipping the items
// for which skip reports true, and stops at either end. When every item
// the way leads to is skipped, the cursor stays where it is. A nil skip
// skips nothing.
func (l *List) Move(delta, n int, skip func(i int) bool) {
	if n <= 0 {
		l.Cursor = 0

		return
	}

	step := 1
	if delta < 0 {
		step, delta = -1, -delta
	}

	cursor := min(max(l.Cursor, 0), n-1)

	for i := cursor + step; delta > 0 && i >= 0 && i < n; i += step {
		if skip != nil && skip(i) {
			continue
		}

		cursor = i
		delta--
	}

	l.Cursor = cursor
}

// Window returns the items from and to that rows rows show of a list of n
// with the cursor inside. The window moves only as far as the cursor makes
// it. A rows of 0 or less shows every item.
func (l *List) Window(n, rows int) (from, to int) {
	if rows <= 0 || n <= rows {
		l.top = 0

		return 0, max(n, 0)
	}

	cursor := min(max(l.Cursor, 0), n-1)

	switch {
	case cursor < l.top:
		l.top = cursor
	case cursor >= l.top+rows:
		l.top = cursor - rows + 1
	}

	l.top = min(max(l.top, 0), n-rows)

	return l.top, l.top + rows
}
