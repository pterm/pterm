// Command from-indented shows a nested list read from indented text. Pick it
// when the items come from a file or a template rather than from code.
package main

import "github.com/pterm/pterm"

func main() {
	// Every line is an item. Deeper lines nest under the line above, with
	// spaces or tabs; blank lines are skipped.
	pterm.NewListFromIndented(`
Build
  compile
  test
    unit
    integration

Deploy
  staging
  production
`).Render()
}
