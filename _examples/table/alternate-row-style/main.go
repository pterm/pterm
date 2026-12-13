// Command alternate-row-style shows a table with every second row muted.
package main

import (
	"fmt"

	"github.com/pterm/pterm"
)

func main() {
	rows := [][]string{{"Build", "Branch", "Duration", "Result"}}
	results := []string{pterm.ToneSuccess.Sprint("passed"), pterm.ToneDanger.Sprint("failed")}

	for i := range 8 {
		rows = append(rows, []string{
			fmt.Sprint("#", 1284-i),
			[]string{"main", "release/1.4", "fix/login"}[i%3],
			fmt.Sprintf("%dm %ds", 2+i%3, 11+6*i),
			results[i/5%2],
		})
	}

	pterm.NewTable(rows).WithHeader(true).WithStripes(true).WithColumnAlign(0, pterm.AlignRight).Render()
}
