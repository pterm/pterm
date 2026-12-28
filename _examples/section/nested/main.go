// Command nested shows sections inside a section: the state of two
// services. Pick it for output with a second level of headings.
package main

import "github.com/pterm/pterm"

func main() {
	// A section inside a section is a heading one level deeper: bold in
	// the default color and two more columns in.
	pterm.NewSection("Services",
		pterm.NewSection("api",
			pterm.Success.Sprint("5 of 5 replicas ready"),
		).WithHint("eu-central-1"),
		pterm.NewSection("scheduler",
			pterm.Warning.Sprint("1 of 3 replicas ready"),
			pterm.NewSection("Events",
				"Back-off restarting failed container",
			),
		).WithHint("eu-west-1"),
	).Render()
}
