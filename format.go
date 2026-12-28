package pterm

import (
	"fmt"
	"math"
	"strconv"
	"time"
)

// day is the longest unit of a duration that PTerm writes.
const day = 24 * time.Hour

// durationText returns d the way PTerm writes a time that passed: 850ms,
// 3.2s below ten seconds, 42s, 1m 12s, 1h 4m, 4d 6h. It cuts and does not
// round, so a time never reads longer than it was. Below a millisecond it
// is Go's own form, such as 0s or 500µs, and a negative d reads as its
// amount with a minus in front: -1m 12s.
func durationText(d time.Duration) string {
	return formatDuration(d, false)
}

// durationCell returns d like [durationText] does, for a value that stands
// in a table cell or a list rather than in running text: a second part
// that is zero is left out, so 12h instead of 12h 0m, 4d instead of
// 4d 0h, and 3s instead of 3.0s.
func durationCell(d time.Duration) string {
	return formatDuration(d, true)
}

// formatDuration is [durationText], and [durationCell] when short is true.
func formatDuration(d time.Duration, short bool) string {
	if d < 0 {
		// The minimum duration has no positive counterpart; one nanosecond
		// less changes nothing that is written.
		return "-" + formatDuration(-max(d, -math.MaxInt64), short)
	}

	// pair writes a value in two units, the second one left out where short
	// asks for it.
	pair := func(a time.Duration, unitA string, b time.Duration, unitB string) string {
		if short && b == 0 {
			return strconv.FormatInt(int64(a), 10) + unitA
		}

		return fmt.Sprintf("%d%s %d%s", a, unitA, b, unitB)
	}

	switch {
	case d < time.Millisecond:
		return d.String()
	case d < time.Second:
		return strconv.FormatInt(d.Milliseconds(), 10) + "ms"
	case d < 10*time.Second:
		tenths := d / (100 * time.Millisecond)
		if short && tenths%10 == 0 {
			return fmt.Sprintf("%ds", tenths/10)
		}

		return fmt.Sprintf("%d.%ds", tenths/10, tenths%10)

	case d < time.Minute:
		return fmt.Sprintf("%ds", d/time.Second)
	case d < time.Hour:
		return pair(d/time.Minute, "m", d%time.Minute/time.Second, "s")
	case d < day:
		return pair(d/time.Hour, "h", d%time.Hour/time.Minute, "m")
	}

	return pair(d/day, "d", d%day/time.Hour, "h")
}

// valueText returns v as a table cell or a list shows a Go value: a
// [time.Duration] in the form of [durationCell], anything else as
// [fmt.Sprint] formats it.
func valueText(v any) string {
	if d, ok := v.(time.Duration); ok {
		return durationCell(d)
	}

	return fmt.Sprint(v)
}
