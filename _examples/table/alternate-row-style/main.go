// Command alternate-row-style shows a table with every second row muted.
// Pick it for a long table, where the eye easily slips to the next row.
package main

import "github.com/pterm/pterm"

func main() {
	passed, failed := pterm.ToneSuccess.Sprint("passed"), pterm.ToneDanger.Sprint("failed")

	pterm.NewTable([][]string{
		{"Build", "Branch", "Duration", "Result"},
		{"#1284", "main", "2m 11s", passed},
		{"#1283", "release/1.4", "3m 17s", passed},
		{"#1282", "fix/login", "4m 23s", passed},
		{"#1281", "main", "2m 29s", passed},
		{"#1280", "release/1.4", "3m 35s", passed},
		{"#1279", "fix/login", "4m 41s", failed},
		{"#1278", "main", "2m 47s", failed},
		{"#1277", "release/1.4", "3m 53s", failed},
	}).WithHeader(true).WithStripes(true).WithColumnAlign(0, pterm.AlignRight).Render()
}
