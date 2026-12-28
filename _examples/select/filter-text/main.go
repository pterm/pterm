// Command filter-text shows a select that finds an option by text the list
// does not show. Pick it to search notes, commits or issues by their body.
package main

import (
	"errors"
	"os"

	"github.com/pterm/pterm"
)

func main() {
	// In a real tool this would be the content of each file.
	notes := map[string]string{
		"deploy.md":   "How to roll out a release and how to roll it back",
		"oncall.md":   "Who to page when the database is down at night",
		"postgres.md": "Backups, restores and the read replicas",
		"release.md":  "Version numbers, the changelog and the tags",
	}
	files := []string{"deploy.md", "oncall.md", "postgres.md", "release.md"}

	// The list shows file names, but the filter matches the text behind
	// each name: typing "replica" finds postgres.md.
	file, err := pterm.NewSelect("Open note", files).
		WithOptionFilterText(func(f string) string { return f + " " + notes[f] }).
		WithPlaceholder("search the notes").
		WithDefault("deploy.md").
		Show()
	if errors.Is(err, pterm.ErrCanceled) || errors.Is(err, pterm.ErrInterrupted) {
		// Esc or Ctrl+C: the prompt has printed its canceled line, so the
		// program ends quietly.
		return
	}

	if err != nil {
		pterm.Error.Println(err)
		os.Exit(1)
	}

	pterm.Info.Println(file + ": " + notes[file])
}
