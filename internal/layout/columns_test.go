package layout

import (
	"fmt"
	"slices"
	"testing"
)

func TestFitColumns(t *testing.T) {
	tests := []struct {
		name        string
		cols        []Column
		gap, budget int
		widths      []int
		dropped     []bool
		overflows   bool
	}{
		{
			name:    "fits",
			cols:    []Column{{Width: 10}, {Width: 20}},
			gap:     2,
			budget:  40,
			widths:  []int{10, 20},
			dropped: []bool{false, false},
		},
		{
			name:    "unknown budget",
			cols:    []Column{{Width: 100, Fit: true}, {Width: 50, Optional: true}},
			gap:     2,
			budget:  0,
			widths:  []int{100, 50},
			dropped: []bool{false, false},
		},
		{
			name:    "min raises and max caps",
			cols:    []Column{{Width: 3, Min: 6}, {Width: 50, Max: 20}, {Width: 9, Min: 30, Max: 12}},
			gap:     1,
			budget:  100,
			widths:  []int{6, 20, 12},
			dropped: []bool{false, false, false},
		},
		{
			name:    "zero value column",
			cols:    []Column{{}, {Width: 10}},
			gap:     1,
			budget:  11,
			widths:  []int{0, 10},
			dropped: []bool{false, false},
		},
		{
			name:    "drops optional from the right",
			cols:    []Column{{Width: 10, Optional: true}, {Width: 10}, {Width: 10, Optional: true}},
			gap:     2,
			budget:  25,
			widths:  []int{10, 10, 0},
			dropped: []bool{false, false, true},
		},
		{
			name:    "drops all optional before narrowing",
			cols:    []Column{{Width: 10, Optional: true}, {Width: 30, Fit: true}, {Width: 10, Optional: true}},
			gap:     2,
			budget:  30,
			widths:  []int{0, 30, 0},
			dropped: []bool{true, false, true},
		},
		{
			name:    "drops a small optional column before narrowing a wide one",
			cols:    []Column{{Width: 4, Optional: true}, {Width: 200, Fit: true}},
			gap:     1,
			budget:  80,
			widths:  []int{0, 80},
			dropped: []bool{true, false},
		},
		{
			name:    "narrows the widest fit column first",
			cols:    []Column{{Width: 20, Fit: true}, {Width: 40, Fit: true}, {Width: 5}},
			gap:     1,
			budget:  57,
			widths:  []int{20, 30, 5},
			dropped: []bool{false, false, false},
		},
		{
			name:    "levels fit columns",
			cols:    []Column{{Width: 40, Fit: true}, {Width: 30, Fit: true}, {Width: 15, Fit: true}},
			gap:     0,
			budget:  60,
			widths:  []int{23, 22, 15},
			dropped: []bool{false, false, false},
		},
		{
			name:    "goes below min once nothing else gives",
			cols:    []Column{{Width: 40, Fit: true, Min: 25}, {Width: 30}},
			gap:     0,
			budget:  50,
			widths:  []int{20, 30},
			dropped: []bool{false, false},
		},
		{
			name:    "min holds while others give",
			cols:    []Column{{Width: 40, Fit: true, Min: 30}, {Width: 40, Fit: true}},
			gap:     0,
			budget:  50,
			widths:  []int{30, 20},
			dropped: []bool{false, false},
		},
		{
			name:    "floor holds while the table fits",
			cols:    []Column{{Width: 40, Fit: true, Min: 20}, {Width: 40, Fit: true}, {Width: 10}},
			gap:     1,
			budget:  36,
			widths:  []int{12, 12, 10},
			dropped: []bool{false, false, false},
		},
		{
			name:    "goes below the floor to fit",
			cols:    []Column{{Width: 40, Fit: true, Min: 20}, {Width: 40, Fit: true}, {Width: 10}},
			gap:     1,
			budget:  20,
			widths:  []int{4, 4, 10},
			dropped: []bool{false, false, false},
		},
		{
			name:    "min below the floor",
			cols:    []Column{{Width: 30, Min: 5, Fit: true}, {Width: 30, Min: 5, Fit: true}},
			gap:     2,
			budget:  20,
			widths:  []int{9, 9},
			dropped: []bool{false, false},
		},
		{
			name:    "narrow column gives once the wide one is as narrow",
			cols:    []Column{{Width: 8, Fit: true}, {Width: 40, Fit: true}},
			gap:     0,
			budget:  10,
			widths:  []int{5, 5},
			dropped: []bool{false, false},
		},
		{
			name:    "narrow column below floor keeps its width",
			cols:    []Column{{Width: 8, Fit: true}, {Width: 40, Fit: true}},
			gap:     0,
			budget:  20,
			widths:  []int{8, 12},
			dropped: []bool{false, false},
		},
		{
			name:    "one column each at the least",
			cols:    []Column{{Width: 30, Fit: true}, {Width: 30, Fit: true}, {Width: 5}},
			gap:     1,
			budget:  9,
			widths:  []int{1, 1, 5},
			dropped: []bool{false, false, false},
		},
		{
			name:      "one column each does not fit",
			cols:      []Column{{Width: 30, Fit: true}, {Width: 30, Fit: true}, {Width: 5}},
			gap:       1,
			budget:    8,
			widths:    []int{30, 30, 5},
			dropped:   []bool{false, false, false},
			overflows: true,
		},
		{
			name:      "overflow when nothing can give",
			cols:      []Column{{Width: 30}, {Width: 30}},
			gap:       2,
			budget:    40,
			widths:    []int{30, 30},
			dropped:   []bool{false, false},
			overflows: true,
		},
		{
			name:      "overflow keeps the table whole",
			cols:      []Column{{Width: 30, Fit: true}, {Width: 30, Optional: true}, {Width: 300}},
			gap:       1,
			budget:    40,
			widths:    []int{30, 30, 300},
			dropped:   []bool{false, false, false},
			overflows: true,
		},
		{
			name:    "fixed columns never shrink",
			cols:    []Column{{Width: 30}, {Width: 30, Fit: true}},
			gap:     0,
			budget:  50,
			widths:  []int{30, 20},
			dropped: []bool{false, false},
		},
		{
			name:    "rounding goes to the left",
			cols:    []Column{{Width: 30, Fit: true}, {Width: 30, Fit: true}, {Width: 30, Fit: true}},
			gap:     0,
			budget:  70,
			widths:  []int{24, 23, 23},
			dropped: []bool{false, false, false},
		},
		{
			name:      "negative input",
			cols:      []Column{{Width: -5, Min: -1}, {Width: 10}},
			gap:       -3,
			budget:    5,
			widths:    []int{0, 10},
			dropped:   []bool{false, false},
			overflows: true,
		},
		{
			name:    "empty",
			cols:    nil,
			gap:     1,
			budget:  10,
			widths:  []int{},
			dropped: []bool{},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			widths, dropped, ok := FitColumns(tt.cols, tt.gap, tt.budget)
			if !slices.Equal(widths, tt.widths) || !slices.Equal(dropped, tt.dropped) || ok == tt.overflows {
				t.Errorf("FitColumns(%+v, %d, %d) = %v, %v, %t; want %v, %v, %t",
					tt.cols, tt.gap, tt.budget, widths, dropped, ok, tt.widths, tt.dropped, !tt.overflows)
			}
		})
	}
}

// TestFitColumnsTotal checks the contract on many generated tables: the
// result fits whenever any choice of widths does, columns stay within their
// bounds, and the steps come in the documented order.
func TestFitColumnsTotal(t *testing.T) {
	for seed := range 20000 {
		n := seed%6 + 1
		cols := make([]Column, n)

		for i := range cols {
			v := seed*31 + i*17
			cols[i] = Column{
				Width:    v % 70,
				Min:      (v / 7) % 25,
				Max:      ((v / 3) % 4) * 15,
				Fit:      v%3 != 0,
				Optional: v%5 == 0,
			}
		}

		gap := seed % 3
		budget := seed%120 + 1
		widths, dropped, ok := FitColumns(cols, gap, budget)

		fail := func(format string, args ...any) {
			t.Helper()
			t.Fatalf("FitColumns(%+v, %d, %d) = %v, %v, %t; %s", cols, gap, budget, widths, dropped, ok, fmt.Sprintf(format, args...))
		}

		// least is the narrowest the table can get: without its optional
		// columns and with one column for each fit column.
		least, required := 0, 0

		for _, c := range cols {
			switch {
			case c.Optional:
				continue
			case c.Fit:
				least += min(c.start(), 1)
			default:
				least += c.start()
			}

			required++
		}

		least += gap * max(required-1, 0)

		if ok != (least <= budget) {
			fail("least total is %d", least)
		}

		if !ok {
			for i, c := range cols {
				if widths[i] != c.start() || dropped[i] {
					fail("want the natural widths and no column left out")
				}
			}

			continue
		}

		if got := total(widths, dropped, gap); got > budget {
			fail("total %d exceeds the budget", got)
		}

		narrowed, belowMin, belowFloor := false, false, false

		for i, c := range cols {
			switch {
			case dropped[i] && !c.Optional:
				fail("required column %d is left out", i)
			case dropped[i]:
				continue
			case widths[i] > c.start():
				fail("column %d grew", i)
			case !c.Fit && widths[i] != c.start():
				fail("fixed column %d changed", i)
			case widths[i] < min(c.start(), 1):
				fail("column %d has no width left", i)
			}

			narrowed = narrowed || widths[i] < c.start()
			belowMin = belowMin || widths[i] < min(c.start(), max(c.Min, FitFloor))
			belowFloor = belowFloor || widths[i] < min(c.start(), FitFloor)
		}

		leftOut := false

		for i, c := range cols {
			if !c.Optional {
				continue
			}

			switch {
			case narrowed && !dropped[i]:
				fail("a column is narrowed while optional column %d is kept", i)
			case leftOut && !dropped[i]:
				fail("optional column %d is kept while one to its left is left out", i)
			}

			leftOut = leftOut || dropped[i]
		}

		for i, c := range cols {
			if !c.Fit || dropped[i] {
				continue
			}

			switch {
			case belowMin && widths[i] > max(c.Min, FitFloor):
				fail("a column is below its Min while column %d is above its own", i)
			case belowFloor && widths[i] > FitFloor:
				fail("a column is below FitFloor while column %d is above it", i)
			}
		}
	}
}
