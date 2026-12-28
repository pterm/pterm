package prompt

import "testing"

func TestListMove(t *testing.T) {
	disabled := func(i int) bool { return i == 1 || i == 3 }

	tests := []struct {
		name   string
		start  int
		delta  int
		n      int
		skip   func(int) bool
		wantAt int
	}{
		{"down", 0, 1, 5, nil, 1},
		{"up", 2, -1, 5, nil, 1},
		{"stops at the end", 3, 4, 5, nil, 4},
		{"stops at the start", 1, -3, 5, nil, 0},
		{"page down", 0, 3, 10, nil, 3},
		{"skips", 0, 1, 5, disabled, 2},
		{"skips up", 4, -1, 5, disabled, 2},
		{"stays when only skipped items follow", 2, 1, 4, disabled, 2},
		{"empty list", 3, 1, 0, nil, 0},
		{"cursor out of range", 9, -1, 5, nil, 3},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			l := List{Cursor: tt.start}
			l.Move(tt.delta, tt.n, tt.skip)

			if l.Cursor != tt.wantAt {
				t.Errorf("Move(%d, %d) from %d = %d; want %d", tt.delta, tt.n, tt.start, l.Cursor, tt.wantAt)
			}
		})
	}
}

func TestListWindow(t *testing.T) {
	var l List

	steps := []struct {
		cursor   int
		n, rows  int
		from, to int
	}{
		{0, 10, 3, 0, 3},
		{2, 10, 3, 0, 3},
		{3, 10, 3, 1, 4},
		{9, 10, 3, 7, 10},
		{8, 10, 3, 7, 10},
		{6, 10, 3, 6, 9},
		{6, 10, 0, 0, 10},
		{1, 2, 3, 0, 2},
		{5, 10, 4, 2, 6},
		{3, 10, 4, 2, 6},
	}

	for i, s := range steps {
		l.Cursor = s.cursor

		from, to := l.Window(s.n, s.rows)
		if from != s.from || to != s.to {
			t.Errorf("step %d: Window(%d, %d) with the cursor on %d = %d, %d; want %d, %d", i, s.n, s.rows, s.cursor, from, to, s.from, s.to)
		}
	}
}
