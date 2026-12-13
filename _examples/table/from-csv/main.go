// Command from-csv shows a table read from comma-separated values.
package main

import (
	"strings"

	"github.com/pterm/pterm"
)

const data = `Region,Requests,Errors,p95
eu-central-1,"1,284",0.02%,42ms
us-east-1,842,0.11%,61ms
ap-south-1,317,1.4%,128ms
`

func main() {
	table, err := pterm.NewTableFromCSV(strings.NewReader(data))
	if err != nil {
		pterm.Fatal.Println(err)
	}

	table.WithHeader(true).Render()
}
