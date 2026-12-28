// Command demo shows a multi-select that asks which caches to clean, with
// the common ones ticked.
package main

import (
	"errors"
	"os"

	"github.com/pterm/pterm"
)

// A cache is a directory that can be removed to free space.
type cache struct {
	Name     string
	Path     string
	Size     string
	ReadOnly bool
}

func main() {
	caches := []cache{
		{Name: "npm", Path: "~/.npm/_cacache", Size: "1.20 GB"},
		{Name: "pnpm", Path: "~/.cache/pnpm", Size: "412 MB"},
		{Name: "go build", Path: "~/.cache/go-build", Size: "2.10 GB"},
		{Name: "docker", Path: "every image not in use", Size: "8.74 GB"},
		{Name: "apt archives", Path: "not writable by this user", Size: "282 MB", ReadOnly: true},
	}

	// Space ticks, a ticks all and n none. The default ticks the two
	// caches that are cheap to fill again; it is also what Show returns
	// in a pipe, in CI or under a coding agent.
	picked, err := pterm.NewMultiSelect("Which caches should be cleaned?", caches).
		WithOptionLabel(func(c cache) string { return c.Name }).
		WithOptionHint(func(c cache) string { return c.Path }).
		WithOptionDetail(func(c cache) string { return c.Size }).
		WithOptionDisabled(func(c cache) bool { return c.ReadOnly }).
		WithDefault(caches[:2]).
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

	if len(picked) == 0 {
		pterm.Info.Println("Nothing to clean")

		return
	}

	for _, c := range picked {
		pterm.Success.Println("Cleaned " + c.Path)
	}
}
