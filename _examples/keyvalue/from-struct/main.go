// Command from-struct shows a key-value list made from a struct. Pick it to
// print a config or a result without listing its fields by hand.
package main

import (
	"time"

	"github.com/pterm/pterm"
)

type config struct {
	Name    string
	Port    int
	TLS     bool
	Timeout time.Duration `pterm:"Time out"` // tagged: the label is "Time out"
	Token   string        `pterm:"-"`        // tagged: no row
	region  string        // not exported: no row
}

func main() {
	// One row per exported field, in the order of the struct. A pterm tag
	// names a row or, with `pterm:"-"`, hides it.
	pterm.NewKeyValueFromStruct(config{
		Name:    "api",
		Port:    8080,
		TLS:     true,
		Timeout: 30 * time.Second,
		Token:   "secret",
		region:  "eu-central-1",
	}).Render()
}
