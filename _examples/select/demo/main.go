// Command demo shows a select that picks the region to deploy to.
package main

import (
	"errors"
	"os"

	"github.com/pterm/pterm"
)

// A region is one place the service can run.
type region struct {
	ID       string
	City     string
	Clusters string
	Down     bool
}

func main() {
	regions := []region{
		{ID: "eu-central-1", City: "Frankfurt", Clusters: "3 clusters"},
		{ID: "eu-west-1", City: "Ireland", Clusters: "1 cluster"},
		{ID: "us-east-1", City: "under maintenance", Clusters: "0 clusters", Down: true},
		{ID: "us-west-2", City: "Oregon", Clusters: "2 clusters"},
		{ID: "ap-south-1", City: "Mumbai", Clusters: "1 cluster"},
	}

	// Show returns the region itself. The label is what the user picks by,
	// the hint and the detail help to choose. Typing filters the list. A
	// disabled region stays visible, so its hint can say why it is off.
	r, err := pterm.NewSelect("Which region?", regions).
		WithOptionLabel(func(r region) string { return r.ID }).
		WithOptionHint(func(r region) string { return r.City }).
		WithOptionDetail(func(r region) string { return r.Clusters }).
		WithOptionDisabled(func(r region) bool { return r.Down }).
		// The default is where the cursor starts, and what Show returns in
		// a pipe, in CI or under a coding agent, where nobody can choose.
		WithDefault(regions[0]).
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

	pterm.Success.Println("Deploying api 1.4.2 to " + r.ID)
}
