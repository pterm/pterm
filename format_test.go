package pterm

import (
	"math"
	"testing"
	"time"
)

func TestDurationText(t *testing.T) {
	tests := []struct {
		d          time.Duration
		text, cell string
	}{
		{0, "0s", "0s"},
		{time.Nanosecond, "1ns", "1ns"},
		{500 * time.Microsecond, "500µs", "500µs"},
		{850 * time.Millisecond, "850ms", "850ms"},
		{999 * time.Millisecond, "999ms", "999ms"},
		{time.Second, "1.0s", "1s"},
		{3290 * time.Millisecond, "3.2s", "3.2s"},
		{3 * time.Second, "3.0s", "3s"},
		{9999 * time.Millisecond, "9.9s", "9.9s"},
		{10 * time.Second, "10s", "10s"},
		{42900 * time.Millisecond, "42s", "42s"},
		{time.Minute, "1m 0s", "1m"},
		{72 * time.Second, "1m 12s", "1m 12s"},
		{5 * time.Minute, "5m 0s", "5m"},
		{time.Hour, "1h 0m", "1h"},
		{3840 * time.Second, "1h 4m", "1h 4m"},
		{12 * time.Hour, "12h 0m", "12h"},
		{24*time.Hour - time.Nanosecond, "23h 59m", "23h 59m"},
		{24 * time.Hour, "1d 0h", "1d"},
		{96 * time.Hour, "4d 0h", "4d"},
		{102*time.Hour + 59*time.Minute, "4d 6h", "4d 6h"},
		{-72 * time.Second, "-1m 12s", "-1m 12s"},
		{-12 * time.Hour, "-12h 0m", "-12h"},
		{-850 * time.Millisecond, "-850ms", "-850ms"},
		{math.MaxInt64, "106751d 23h", "106751d 23h"},
		{math.MinInt64, "-106751d 23h", "-106751d 23h"},
	}

	for _, tt := range tests {
		if got := durationText(tt.d); got != tt.text {
			t.Errorf("durationText(%v) = %q; want %q", tt.d, got, tt.text)
		}

		if got := durationCell(tt.d); got != tt.cell {
			t.Errorf("durationCell(%v) = %q; want %q", tt.d, got, tt.cell)
		}
	}
}

func TestValueText(t *testing.T) {
	tests := []struct {
		v    any
		want string
	}{
		{96 * time.Hour, "4d"},
		{time.Duration(0), "0s"},
		{42, "42"},
		{"text", "text"},
		{nil, "<nil>"},
		{3.5, "3.5"},
	}

	for _, tt := range tests {
		if got := valueText(tt.v); got != tt.want {
			t.Errorf("valueText(%#v) = %q; want %q", tt.v, got, tt.want)
		}
	}
}

// Every printer that shows a Go value writes a duration in the form of a
// cell.
func TestPrintersWriteDurationsAsCells(t *testing.T) {
	elapsed := []Pair{{Key: "elapsed", Value: 72 * time.Second}}

	tests := []struct {
		name string
		v    Viewer
		want string
	}{
		{"KeyValue", NewKeyValue(elapsed), "elapsed   1m 12s"},
		{"Definitions", NewDefinitions(elapsed), "elapsed   1m 12s"},
		{"KeyHints", NewKeyHints(elapsed), "elapsed 1m 12s"},
		{"Summary", NewSummary(elapsed), "1m 12s elapsed"},
		{"a map key", NewKeyValueFromMap(map[time.Duration]int{3 * time.Second: 1}), "3s   1"},
		{"Section", NewSection("T", 72*time.Second), "T\n  1m 12s"},
		{"Callout", NewCallout(72 * time.Second), "┃ 1m 12s"},
		{"Stack", NewStack(72 * time.Second), "1m 12s"},
		{"Inspect", inspection{v: 72 * time.Second}, "1m 12s"},
	}

	for _, tt := range tests {
		if got := tt.v.View(Canvas{}); got != tt.want {
			t.Errorf("%s: View = %q; want %q", tt.name, got, tt.want)
		}
	}
}
