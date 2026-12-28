package chart

import (
	"math"
	"sort"
)

// Finite reports whether v is a number that a chart can draw: neither NaN
// nor an infinity.
func Finite(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0)
}

// Extent returns the smallest and the largest finite value of values. ok is
// false when there is none.
func Extent(values []float64) (lo, hi float64, ok bool) {
	for _, v := range values {
		if !Finite(v) {
			continue
		}

		if !ok {
			lo, hi, ok = v, v, true

			continue
		}

		lo, hi = min(lo, v), max(hi, v)
	}

	return lo, hi, ok
}

// Ratio returns how much of total value is, clamped to 0 to 1. A total of 0
// or less, a total that is not finite and a value that is NaN give 0; an
// infinite value gives 0 or 1 by its sign.
func Ratio(value, total float64) float64 {
	if math.IsNaN(value) || !Finite(total) || total <= 0 {
		return 0
	}

	return clamp(value/total, 0, 1)
}

// Cells returns how many of width cells the fraction ratio fills:
// round(ratio × width), clamped to 0 and width. A ratio that is NaN fills
// nothing.
func Cells(ratio float64, width int) int {
	if width <= 0 || math.IsNaN(ratio) {
		return 0
	}

	return int(math.Round(clamp(ratio, 0, 1) * float64(width)))
}

// Length returns the number of cells a bar of value takes when a bar of
// top fills width cells. A value above zero takes at least one cell, so
// that no positive value looks like none; zero, a negative value and one
// that is not finite take none. A top of 0 or less gives every value above
// zero a single cell.
func Length(value, top float64, width int) int {
	if width <= 0 || !Finite(value) || value <= 0 {
		return 0
	}

	if !Finite(top) || top <= 0 {
		return 1
	}

	return max(Cells(value/top, width), 1)
}

// Eighths returns the height of an upright bar of value in eighths of a
// cell, when a bar of top is rows cells high. Like [Length], a value above
// zero gets at least one eighth.
func Eighths(value, top float64, rows int) int {
	return Length(value, top, rows*8)
}

// Split divides cells between the part of a chart left of its zero line,
// for values down to lo, and the part right of it, for values up to hi. A
// side without values gets no cell, and a side with values at least one
// when there are two cells or more.
func Split(lo, hi float64, cells int) (below, above int) {
	lo, hi = math.Min(lo, 0), math.Max(hi, 0)
	if !Finite(lo) || !Finite(hi) || cells <= 0 {
		return 0, max(cells, 0)
	}

	if lo == 0 {
		return 0, cells
	}

	if hi == 0 {
		return cells, 0
	}

	below = int(math.Round(Position(0, lo, hi) * float64(cells)))
	if cells >= 2 {
		below = min(max(below, 1), cells-1)
	}

	return below, cells - below
}

// Step returns which of steps evenly spaced levels value is closest to on
// a scale from lo to hi: 0 for lo, steps-1 for hi. Values outside the
// scale take the nearest end. ok is false for NaN. A scale whose hi is not
// above lo, or whose ends are not finite, puts every value on level 0.
func Step(value, lo, hi float64, steps int) (step int, ok bool) {
	if math.IsNaN(value) || steps <= 0 {
		return 0, false
	}

	if !(hi > lo) || !Finite(lo) || !Finite(hi) {
		return 0, true
	}

	return int(math.Round(clamp(Position(value, lo, hi), 0, 1) * float64(steps-1))), true
}

// Bin returns which of bins equal parts of the scale from lo to hi value
// falls into: the part from lo up to the first border is 0, the part that
// ends at hi is bins-1. Values outside the scale take the nearest end. ok
// is false for NaN. A scale whose hi is not above lo puts every value into
// the middle bin, since nothing tells low from high, and so does a scale
// whose ends are not finite.
func Bin(value, lo, hi float64, bins int) (bin int, ok bool) {
	if math.IsNaN(value) || bins <= 0 {
		return 0, false
	}

	if !(hi > lo) || !Finite(lo) || !Finite(hi) {
		return (bins - 1) / 2, true
	}

	return min(int(clamp(Position(value, lo, hi), 0, 1)*float64(bins)), bins-1), true
}

// Position returns where value lies on the finite scale from lo to hi, as
// a fraction: 0 at lo, 1 at hi. Ends far apart, such as -1e308 and 1e308,
// have a distance that overflows a float64, so such a scale is measured in
// units of its larger end.
func Position(value, lo, hi float64) float64 {
	if span := hi - lo; Finite(span) {
		return (value - lo) / span
	}

	unit := math.Max(math.Abs(lo), math.Abs(hi))

	return (value/unit - lo/unit) / (hi/unit - lo/unit)
}

// Percent returns ratio as a whole percentage. Rounding never claims more
// than is there: a ratio above 0 shows at least 1, and one below 1 at most
// 99. NaN gives 0.
func Percent(ratio float64) int {
	if math.IsNaN(ratio) {
		return 0
	}

	ratio = clamp(ratio, 0, 1)
	p := int(math.Round(ratio * 100))

	switch {
	case ratio > 0 && p == 0:
		return 1
	case ratio < 1 && p == 100:
		return 99
	}

	return p
}

// Shares returns the whole percentage of the total that each value is,
// rounded so that the shares add up to exactly 100. Values of 0 or less
// and values that are not finite have no share and get 0. Without any
// share every result is 0.
func Shares(values []float64) []int {
	shares := make([]int, len(values))

	// The values are summed in units of the largest, so that a sum of
	// values near the largest float64 does not overflow.
	unit := 0.0

	for _, v := range values {
		if Finite(v) && v > 0 {
			unit = max(unit, v)
		}
	}

	total := 0.0

	for _, v := range values {
		if Finite(v) && v > 0 {
			total += v / unit
		}
	}

	if !Finite(total) || total <= 0 {
		return shares
	}

	// Largest remainder: every share is rounded down, and the points that
	// are left go to the largest remainders, the earliest value first.
	rest := make([]int, 0, len(values))
	left := 100

	for i, v := range values {
		if !Finite(v) || v <= 0 {
			continue
		}

		shares[i] = int(v / unit / total * 100)
		left -= shares[i]
		rest = append(rest, i)
	}

	remainder := func(i int) float64 {
		exact := values[i] / unit / total * 100

		return exact - math.Floor(exact)
	}

	sort.SliceStable(rest, func(a, b int) bool { return remainder(rest[a]) > remainder(rest[b]) })

	for k := 0; left > 0 && len(rest) > 0; k++ {
		shares[rest[k%len(rest)]]++
		left--
	}

	return shares
}

func clamp(v, lo, hi float64) float64 {
	return math.Min(math.Max(v, lo), hi)
}
