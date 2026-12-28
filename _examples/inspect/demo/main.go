// Command demo shows Inspect, which prints any value with the printer that
// fits it.
package main

import (
	"errors"
	"fmt"
	"time"

	"github.com/pterm/pterm"
)

type limits struct {
	CPU    string
	Memory string
}

type service struct {
	Name     string
	Port     int
	Timeout  time.Duration
	Limits   limits
	Tags     []string
	Replicas int `pterm:"Replica count"`
}

func main() {
	// Inspect is for looking at data while you develop. For output your
	// users read, pick the printer yourself.

	// A struct of plain values is a key-value list.
	pterm.Inspect(limits{CPU: "2 cores", Memory: "512 MB"})
	pterm.Println()

	// A slice of such structs is a table.
	pterm.Inspect([]limits{{"2 cores", "512 MB"}, {"4 cores", "1 GB"}})
	pterm.Println()

	// Nested data is a tree.
	pterm.Inspect(service{
		Name:     "api",
		Port:     8080,
		Timeout:  30 * time.Second,
		Limits:   limits{CPU: "2 cores", Memory: "512 MB"},
		Tags:     []string{"web", "public"},
		Replicas: 5,
	})
	pterm.Println()

	// An error is an error block with its causes.
	pterm.Inspect(fmt.Errorf("could not read config.yaml: %w", errors.New("permission denied")))
}
