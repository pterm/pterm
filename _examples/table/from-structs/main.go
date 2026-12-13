// Command from-structs shows a table made from a slice of structs.
package main

import (
	"time"

	"github.com/pterm/pterm"
)

type service struct {
	Name     string
	Uptime   time.Duration `pterm:"Up for"`
	Port     int
	Replicas int
	token    string // not exported: no column
}

func main() {
	services := []service{
		{Name: "api", Uptime: 96 * time.Hour, Port: 8080, Replicas: 5, token: "secret"},
		{Name: "worker", Uptime: 96 * time.Hour, Port: 9090, Replicas: 3},
		{Name: "scheduler", Uptime: 12 * time.Hour, Port: 9191, Replicas: 1},
	}

	pterm.NewTableFromStructs(services).Render()
}
