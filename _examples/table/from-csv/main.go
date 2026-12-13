// Command from-csv shows a table read from comma-separated values. Pick it
// for data that comes from a file or from another program.
package main

import (
	"os"
	"strings"

	"github.com/pterm/pterm"
)

const data = `Region,Requests,Errors,p95
eu-central-1,"1,284",0.02%,42ms
us-east-1,842,0.11%,61ms
ap-south-1,317,1.4%,128ms
`

func main() {
	// Any io.Reader works: an os.File, os.Stdin or the body of a response.
	// A malformed line is an error, so check it.
	table, err := pterm.NewTableFromCSV(strings.NewReader(data))
	if err != nil {
		pterm.Error.Println(err)
		os.Exit(1)
	}

	table.WithHeader(true).Render()
}
