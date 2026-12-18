// Package chart holds the arithmetic of PTerm's charts: how a value becomes
// a number of cells, a step of a ramp or a share of a whole, and how a
// number is written. It knows nothing about glyphs, colors or the output;
// the printers decide what a cell or a step looks like.
//
// Every function takes any float64. Values that are not finite numbers
// (NaN and the infinities) never make a function fail: each one says what
// it does with them, and most leave such a value out.
package chart
