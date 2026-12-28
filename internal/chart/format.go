package chart

import (
	"math"
	"strconv"
	"strings"
)

// significant is how many significant digits [Format] keeps in the
// fraction of a value: enough for every value a chart can tell apart, few
// enough to hide the noise of floating point sums such as 0.1 + 0.2. The
// whole part of a value is never rounded.
const significant = 6

// Magnitudes outside small to large are written with an exponent, so that
// a value never takes more cells than a chart label.
const (
	small = 1e-4
	large = 1e15
)

// Format returns v as a chart prints it: with a comma between groups of
// three digits (1,284), without trailing zeros (790.5, 3), with six
// significant digits but at least the whole part (1,234,567), and with an
// exponent below 10^-4 and from 10^15 on. NaN and the infinities read NaN,
// +Inf and -Inf.
func Format(v float64) string {
	switch {
	case math.IsNaN(v):
		return "NaN"
	case math.IsInf(v, 1):
		return "+Inf"
	case math.IsInf(v, -1):
		return "-Inf"
	case v == 0:
		return "0"
	case math.Abs(v) < small || math.Abs(v) >= large:
		return strconv.FormatFloat(v, 'g', significant, 64)
	}

	// The fraction gets the digits that the whole part leaves of six.
	whole := int(math.Floor(math.Log10(math.Abs(v)))) + 1
	s := strconv.FormatFloat(v, 'f', max(significant-whole, 0), 64)

	if strings.Contains(s, ".") {
		s = strings.TrimRight(strings.TrimRight(s, "0"), ".")
	}

	sign := ""
	if s[0] == '-' {
		sign, s = "-", s[1:]
	}

	digits, fraction, hasFraction := strings.Cut(s, ".")
	if hasFraction {
		fraction = "." + fraction
	}

	if digits == "0" && fraction == "" {
		return "0"
	}

	return sign + group(digits) + fraction
}

// Thousands returns n with a comma between groups of three digits: 1,284.
// Every count that PTerm prints is written this way.
func Thousands(n int64) string {
	digits := strconv.FormatInt(n, 10)

	if n < 0 {
		return "-" + group(digits[1:])
	}

	return group(digits)
}

// group returns the digits of a whole number with a comma between groups of
// three.
func group(digits string) string {
	if len(digits) <= 3 {
		return digits
	}

	var b strings.Builder

	head := len(digits) % 3
	if head > 0 {
		b.WriteString(digits[:head])
	}

	for i := head; i < len(digits); i += 3 {
		if b.Len() > 0 {
			b.WriteByte(',')
		}

		b.WriteString(digits[i : i+3])
	}

	return b.String()
}
