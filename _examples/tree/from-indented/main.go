// Command from-indented shows a tree read from indented text. Pick it when
// the entries come from a file or a template rather than from code.
package main

import "github.com/pterm/pterm"

func main() {
	// Every line is an entry. A deeper line is a child of the line above;
	// the lines with the smallest indent are the roots.
	pterm.NewTreeFromIndented(`
deploy
  build
    compile
    test
  push
  roll out
    eu-central-1
    us-east-1
`).Render()
}
