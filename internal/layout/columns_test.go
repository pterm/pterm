package layout

import (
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
			name:    "stops at min",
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
			name:    "floor of 12",
			cols:    []Column{{Width: 40, Fit: true, Min: 20}, {Width: 40, Fit: true}, {Width: 10}},
			gap:     1,
			budget:  20,
			widths:  []int{12, 12, 10},
			dropped: []bool{false, false, false},
		},
		{
			name:    "narrow column below floor keeps its width",
			cols:    []Column{{Width: 8, Fit: true}, {Width: 40, Fit: true}},
			gap:     0,
			budget:  10,
			widths:  []int{8, 12},
			dropped: []bool{false, false},
		},
		{
			name:    "overflow when nothing can give",
			cols:    []Column{{Width: 30}, {Width: 30}},
			gap:     2,
			budget:  40,
			widths:  []int{30, 30},
			dropped: []bool{false, false},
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
			name:    "negative input",
			cols:    []Column{{Width: -5, Min: -1}, {Width: 10}},
			gap:     -3,
			budget:  5,
			widths:  []int{0, 10},
			dropped: []bool{false, false},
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
			widths, dropped := FitColumns(tt.cols, tt.gap, tt.budget)
			if !slices.Equal(widths, tt.widths) || !slices.Equal(dropped, tt.dropped) {
				t.Errorf("FitColumns(%+v, %d, %d) = %v, %v; want %v, %v",
					tt.cols, tt.gap, tt.budget, widths, dropped, tt.widths, tt.dropped)
			}
		})
	}
}

// TestFitColumnsTotal checks on many generated tables that the result fits
// whenever the floors allow it, and that columns stay within their bounds.
func TestFitColumnsTotal(t *testing.T) {
	for seed := range 2000 {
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
		widths, dropped := FitColumns(cols, gap, budget)

		floor := 0
		kept := 0

		for i, c := range cols {
			if dropped[i] {
				if !c.Optional {
					t.Fatalf("FitColumns(%+v, %d, %d) dropped required column %d", cols, gap, budget, i)
				}

				continue
			}

			kept++

			if widths[i] > c.start() {
				t.Fatalf("FitColumns(%+v, %d, %d) = %v; column %d grew", cols, gap, budget, widths, i)
			}

			if c.Fit {
				floor += min(c.start(), FitFloor)
			} else {
				floor += c.start()

				if widths[i] != c.start() {
					t.Fatalf("FitColumns(%+v, %d, %d) = %v; fixed column %d changed", cols, gap, budget, widths, i)
				}
			}
		}

		if kept > 1 {
			floor += gap * (kept - 1)
		}

		got := total(widths, dropped, gap)
		if floor <= budget && got > budget {
			t.Fatalf("FitColumns(%+v, %d, %d) = %v, %v; total %d exceeds budget", cols, gap, budget, widths, dropped, got)
		}

		if floor > budget && got != floor {
			t.Fatalf("FitColumns(%+v, %d, %d) = %v, %v; total %d, want floor %d", cols, gap, budget, widths, dropped, got, floor)
		}
	}
}
