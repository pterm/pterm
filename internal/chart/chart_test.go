package chart

import (
	"math"
	"slices"
	"strconv"
	"strings"
	"testing"
)

var (
	nan    = math.NaN()
	posInf = math.Inf(1)
	negInf = math.Inf(-1)
)

func TestExtent(t *testing.T) {
	tests := []struct {
		in     []float64
		lo, hi float64
		ok     bool
		name   string
	}{
		{nil, 0, 0, false, "empty"},
		{[]float64{nan, posInf, negInf}, 0, 0, false, "nothing finite"},
		{[]float64{3}, 3, 3, true, "one value"},
		{[]float64{nan, 4, -2, posInf, 7}, -2, 7, true, "mixed"},
	}

	for _, tt := range tests {
		lo, hi, ok := Extent(tt.in)
		if lo != tt.lo || hi != tt.hi || ok != tt.ok {
			t.Errorf("Extent(%v) [%s] = %v, %v, %v; want %v, %v, %v", tt.in, tt.name, lo, hi, ok, tt.lo, tt.hi, tt.ok)
		}
	}
}

func TestRatio(t *testing.T) {
	tests := []struct {
		value, total, want float64
	}{
		{3, 6, 0.5},
		{-1, 10, 0},
		{12, 10, 1},
		{5, 0, 0},
		{5, -3, 0},
		{nan, 10, 0},
		{5, nan, 0},
		{5, posInf, 0},
		{posInf, 10, 1},
		{negInf, 10, 0},
	}

	for _, tt := range tests {
		if got := Ratio(tt.value, tt.total); got != tt.want {
			t.Errorf("Ratio(%v, %v) = %v; want %v", tt.value, tt.total, got, tt.want)
		}
	}
}

func TestCells(t *testing.T) {
	tests := []struct {
		ratio float64
		width int
		want  int
	}{
		{0.34, 24, 8},
		{0.81, 24, 19},
		{0, 24, 0},
		{1, 24, 24},
		{1.5, 24, 24},
		{-0.5, 24, 0},
		{nan, 24, 0},
		{0.5, 0, 0},
		{0.5, -3, 0},
		{0.02, 24, 0},
	}

	for _, tt := range tests {
		if got := Cells(tt.ratio, tt.width); got != tt.want {
			t.Errorf("Cells(%v, %d) = %d; want %d", tt.ratio, tt.width, got, tt.want)
		}
	}
}

func TestLength(t *testing.T) {
	tests := []struct {
		value, top float64
		width      int
		want       int
	}{
		{1284, 1284, 48, 48},
		{842, 1284, 48, 31},
		{1, 1284, 48, 1},
		{0, 1284, 48, 0},
		{-5, 1284, 48, 0},
		{nan, 1284, 48, 0},
		{posInf, 1284, 48, 0},
		{5, 0, 48, 1},
		{5, nan, 48, 1},
		{5, 10, 0, 0},
		{20, 10, 48, 48},
	}

	for _, tt := range tests {
		if got := Length(tt.value, tt.top, tt.width); got != tt.want {
			t.Errorf("Length(%v, %v, %d) = %d; want %d", tt.value, tt.top, tt.width, got, tt.want)
		}
	}

	if got := Eighths(61, 87, 6); got != 34 {
		t.Errorf("Eighths(61, 87, 6) = %d; want 34", got)
	}
}

func TestSplit(t *testing.T) {
	tests := []struct {
		lo, hi       float64
		cells        int
		below, above int
	}{
		{0, 10, 40, 0, 40},
		{2, 10, 40, 0, 40},
		{-10, 10, 40, 20, 20},
		{-10, 30, 40, 10, 30},
		{-10, 0, 40, 40, 0},
		{-10, -2, 40, 40, 0},
		{-1, 1000, 40, 1, 39},
		{-1000, 1, 40, 39, 1},
		{-1, 1, 1, 1, 0},
		{-1, 1, 0, 0, 0},
		{nan, 1, 10, 0, 10},
		{negInf, 1, 10, 0, 10},
		{-1e308, 1e308, 40, 20, 20},
		{-1e308, 3e307, 40, 31, 9},
	}

	for _, tt := range tests {
		below, above := Split(tt.lo, tt.hi, tt.cells)
		if below != tt.below || above != tt.above {
			t.Errorf("Split(%v, %v, %d) = %d, %d; want %d, %d", tt.lo, tt.hi, tt.cells, below, above, tt.below, tt.above)
		}
	}
}

func TestStep(t *testing.T) {
	tests := []struct {
		value, lo, hi float64
		steps         int
		want          int
		ok            bool
	}{
		{0, 0, 8, 8, 0, true},
		{8, 0, 8, 8, 7, true},
		{4, 0, 8, 8, 4, true},
		{-3, 0, 8, 8, 0, true},
		{30, 0, 8, 8, 7, true},
		{5, 5, 5, 8, 0, true},
		{5, 0, 0, 8, 0, true},
		{nan, 0, 8, 8, 0, false},
		{posInf, 0, 8, 8, 7, true},
		{1, 0, 8, 0, 0, false},
		{1, negInf, posInf, 8, 0, true},
		{1e308, -1e308, 1e308, 8, 7, true},
		{-1e308, -1e308, 1e308, 8, 0, true},
		{5, -1e308, 1e308, 8, 4, true},
	}

	for _, tt := range tests {
		got, ok := Step(tt.value, tt.lo, tt.hi, tt.steps)
		if got != tt.want || ok != tt.ok {
			t.Errorf("Step(%v, %v, %v, %d) = %d, %v; want %d, %v", tt.value, tt.lo, tt.hi, tt.steps, got, ok, tt.want, tt.ok)
		}
	}
}

func TestBin(t *testing.T) {
	tests := []struct {
		value, lo, hi float64
		bins          int
		want          int
		ok            bool
	}{
		{0, 0, 10, 5, 0, true},
		{1.99, 0, 10, 5, 0, true},
		{2, 0, 10, 5, 1, true},
		{9.99, 0, 10, 5, 4, true},
		{10, 0, 10, 5, 4, true},
		{-4, 0, 10, 5, 0, true},
		{14, 0, 10, 5, 4, true},
		{3, 3, 3, 5, 2, true},
		{nan, 0, 10, 5, 0, false},
		{1, 0, 10, 0, 0, false},
		{1, negInf, 10, 5, 2, true},
		{1e308, -1e308, 1e308, 5, 4, true},
		{-1e308, -1e308, 1e308, 5, 0, true},
		{5, -1e308, 1e308, 5, 2, true},
	}

	for _, tt := range tests {
		got, ok := Bin(tt.value, tt.lo, tt.hi, tt.bins)
		if got != tt.want || ok != tt.ok {
			t.Errorf("Bin(%v, %v, %v, %d) = %d, %v; want %d, %v", tt.value, tt.lo, tt.hi, tt.bins, got, ok, tt.want, tt.ok)
		}
	}
}

func TestPosition(t *testing.T) {
	tests := []struct {
		value, lo, hi float64
		want          float64
	}{
		{5, 0, 10, 0.5},
		{-5, 0, 10, -0.5},
		{0, -1e308, 1e308, 0.5},
		{1e308, -1e308, 1e308, 1},
		{-1e308, -1e308, 1e308, 0},
	}

	for _, tt := range tests {
		if got := Position(tt.value, tt.lo, tt.hi); got != tt.want {
			t.Errorf("Position(%v, %v, %v) = %v; want %v", tt.value, tt.lo, tt.hi, got, tt.want)
		}
	}
}

func TestPercent(t *testing.T) {
	tests := []struct {
		ratio float64
		want  int
	}{
		{0.34, 34},
		{0, 0},
		{1, 100},
		{0.001, 1},
		{0.999, 99},
		{0.995, 99},
		{-1, 0},
		{2, 100},
		{nan, 0},
	}

	for _, tt := range tests {
		if got := Percent(tt.ratio); got != tt.want {
			t.Errorf("Percent(%v) = %d; want %d", tt.ratio, got, tt.want)
		}
	}
}

func TestShares(t *testing.T) {
	tests := []struct {
		in   []float64
		want []int
	}{
		{nil, []int{}},
		{[]float64{48, 27, 15, 10}, []int{48, 27, 15, 10}},
		{[]float64{1, 1, 1}, []int{34, 33, 33}},
		{[]float64{2, 1}, []int{67, 33}},
		{[]float64{1, 0, -4, nan, posInf, 3}, []int{25, 0, 0, 0, 0, 75}},
		{[]float64{0, 0}, []int{0, 0}},
		{[]float64{1000, 1}, []int{100, 0}},
		{[]float64{math.MaxFloat64, math.MaxFloat64}, []int{50, 50}},
		{[]float64{1e308, 1e308, 1e308}, []int{34, 33, 33}},
		{[]float64{1, 1, 1, 1, 1, 1, 1}, []int{15, 15, 14, 14, 14, 14, 14}},
	}

	for _, tt := range tests {
		if got := Shares(tt.in); !slices.Equal(got, tt.want) {
			t.Errorf("Shares(%v) = %v; want %v", tt.in, got, tt.want)
		}
	}
}

func TestFormat(t *testing.T) {
	tests := []struct {
		in   float64
		want string
	}{
		{0, "0"},
		{1284, "1,284"},
		{790.5, "790.5"},
		{-1234567.25, "-1,234,567"},
		{-12.25, "-12.25"},
		{0.00049, "0.00049"},
		{0.1 + 0.2, "0.3"},
		{3.0, "3"},
		{100, "100"},
		{1000, "1,000"},
		{0.000012345678, "1.23457e-05"},
		{999999.5, "1,000,000"},
		{1e14 + 0.5, "100,000,000,000,000"},
		{1e15, "1e+15"},
		{-2.5e20, "-2.5e+20"},
		{nan, "NaN"},
		{posInf, "+Inf"},
		{negInf, "-Inf"},
		{5e-324, "4.94066e-324"},
		{-0.00001, "-1e-05"},
	}

	for _, tt := range tests {
		if got := Format(tt.in); got != tt.want {
			t.Errorf("Format(%v) = %q; want %q", tt.in, got, tt.want)
		}
	}
}

func FuzzFormat(f *testing.F) {
	for _, v := range []float64{0, 1284, -0.5, 1e15, 999999.5, 5e-324, 1e300} {
		f.Add(v)
	}

	f.Fuzz(func(t *testing.T, v float64) {
		got := Format(v)
		if got == "" || len(got) > 24 {
			t.Fatalf("Format(%v) = %q; want a short number", v, got)
		}

		if !Finite(v) {
			return
		}

		back, err := strconv.ParseFloat(strings.ReplaceAll(got, ",", ""), 64)
		if err != nil {
			t.Fatalf("Format(%v) = %q, which does not read back: %v", v, got, err)
		}

		if v != 0 && math.Abs(back-v) > max(math.Abs(v)*1e-5, 0.5) {
			t.Fatalf("Format(%v) = %q; want it within six significant digits", v, got)
		}
	})
}

func FuzzScale(f *testing.F) {
	f.Add(0.5, 1.0, -1.0, 24)
	f.Add(math.NaN(), 0.0, 0.0, 0)
	f.Add(math.Inf(1), math.Inf(-1), 3.0, 8)

	f.Fuzz(func(t *testing.T, value, a, b float64, width int) {
		width = min(max(width, -4), 400)

		if got := Cells(value, width); got < 0 || got > max(width, 0) {
			t.Fatalf("Cells(%v, %d) = %d; want 0 to the width", value, width, got)
		}

		if got := Length(value, a, width); got < 0 || got > max(width, 0) || (Finite(value) && value > 0 && width > 0 && got == 0) {
			t.Fatalf("Length(%v, %v, %d) = %d", value, a, width, got)
		}

		below, above := Split(a, b, width)
		if below < 0 || above < 0 || below+above != max(width, 0) {
			t.Fatalf("Split(%v, %v, %d) = %d, %d; want parts of the width", a, b, width, below, above)
		}

		if step, ok := Step(value, a, b, 8); ok && (step < 0 || step > 7) {
			t.Fatalf("Step(%v, %v, %v, 8) = %d", value, a, b, step)
		}

		if bin, ok := Bin(value, a, b, 5); ok && (bin < 0 || bin > 4) {
			t.Fatalf("Bin(%v, %v, %v, 5) = %d", value, a, b, bin)
		}

		if p := Percent(value); p < 0 || p > 100 {
			t.Fatalf("Percent(%v) = %d", value, p)
		}

		shares := Shares([]float64{value, a, b})
		sum := 0

		for _, s := range shares {
			if s < 0 || s > 100 {
				t.Fatalf("Shares(%v, %v, %v) = %v", value, a, b, shares)
			}

			sum += s
		}

		if sum != 0 && sum != 100 {
			t.Fatalf("Shares(%v, %v, %v) = %v, which adds up to %d", value, a, b, shares, sum)
		}
	})
}

func TestThousands(t *testing.T) {
	for n, want := range map[int64]string{
		0: "0", 7: "7", 999: "999", 1000: "1,000", 1284: "1,284", 1_234_567: "1,234,567",
		-1284: "-1,284", -123: "-123", math.MinInt64: "-9,223,372,036,854,775,808",
	} {
		if got := Thousands(n); got != want {
			t.Errorf("Thousands(%d) = %q; want %q", n, got, want)
		}
	}
}
