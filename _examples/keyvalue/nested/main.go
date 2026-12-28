// Command nested shows printers inside the value column of a key-value
// list. Pick it when a value is itself a list or a table.
package main

import "github.com/pterm/pterm"

func main() {
	// A value can be any printer. It is laid out for the room the value
	// column leaves it.
	pterm.NewKeyValue([]pterm.Pair{
		{Key: "Service", Value: "api"},
		{Key: "Limits", Value: pterm.NewKeyValue([]pterm.Pair{
			{Key: "CPU", Value: "2 cores"},
			{Key: "Memory", Value: "512 MB"},
		})},
		{Key: "Replicas", Value: pterm.NewTable([][]string{
			{"Name", "Zone", "Restarts"},
			{"api-7d9f", "eu-central-1a", "0"},
			{"api-x2kq", "eu-central-1b", "2"},
		}).WithHeader(true)},
	}).Render()
}
