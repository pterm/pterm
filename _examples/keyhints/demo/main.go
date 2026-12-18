// Command demo shows the key hints of a dashboard that refreshes itself and
// waits for keys.
package main

import "github.com/pterm/pterm"

func main() {
	// Key takes the key names of a key map: "up down" prints as ↑↓, or
	// as up/down where the terminal gets ASCII glyphs. A pair with only a
	// Value is a note.
	pterm.NewKeyHints([]pterm.Pair{
		{Key: "up down", Value: "move"},
		{Key: "enter", Value: "open"},
		{Key: "q", Value: "quit"},
		{Value: "every 5s"},
		{Value: "updated 14:03:12"},
	}).Render()
}
