package pterm_test

import (
	"errors"
	"strings"

	"github.com/pterm/pterm"
)

func ExampleSelect() {
	// With a default the prompt also answers where nobody can: in a pipe,
	// in CI and under a coding agent Show returns staging at once.
	env, err := pterm.NewSelect("Deploy to", []string{"staging", "production"}).
		WithDefault("staging").
		Show()
	if err != nil {
		return
	}

	pterm.Info.Println("Deploying to", env)

	// Output:
	// ✓ Deploy to  staging  default
	// ● Deploying to staging
}

func ExampleSelect_structs() {
	type region struct {
		ID, City, Clusters string
	}
	regions := []region{
		{ID: "eu-central-1", City: "Frankfurt", Clusters: "3 clusters"},
		{ID: "eu-west-1", City: "Ireland", Clusters: "1 cluster"},
		{ID: "us-east-1", City: "under maintenance", Clusters: "0 clusters"},
	}

	// Show returns a region, not a string.
	r, err := pterm.NewSelect("Which region?", regions).
		WithOptionLabel(func(r region) string { return r.ID }).
		WithOptionHint(func(r region) string { return r.City }).
		WithOptionDetail(func(r region) string { return r.Clusters }).
		WithOptionDisabled(func(r region) bool { return r.ID == "us-east-1" }).
		WithDefault(regions[0]).
		Show()
	if err != nil {
		return
	}

	pterm.Info.Println("Using", r.ID)

	// Output:
	// ✓ Which region?  eu-central-1  default
	// ● Using eu-central-1
}

func ExampleSelect_WithOptionFilterText() {
	notes := map[string]string{
		"deploy.md":   "How to roll out a release and roll it back",
		"oncall.md":   "Who to page when the database is down",
		"postgres.md": "Backups, restores and the read replicas",
	}
	files := []string{"deploy.md", "oncall.md", "postgres.md"}

	// Typing "rollback" finds deploy.md by what it says, not by its name.
	file, err := pterm.NewSelect("Open note", files).
		WithOptionFilterText(func(f string) string { return notes[f] }).
		WithDefault("oncall.md").
		Show()
	if err != nil {
		return
	}

	pterm.Info.Println("Opening", file)

	// Output:
	// ✓ Open note  oncall.md  default
	// ● Opening oncall.md
}

func ExampleSelect_WithKeyMap() {
	// j and k move as in vim. They no longer reach the filter; every other
	// letter still does.
	vim := pterm.NewKeyMap().
		WithBinding(pterm.ActionUp, "up", "k").
		WithBinding(pterm.ActionDown, "down", "j")

	branch, err := pterm.NewSelect("Branch", []string{"main", "release/1.4", "feat/search"}).
		WithKeyMap(vim).
		WithDefault("main").
		Show()
	if err != nil {
		return
	}

	pterm.Success.Println("Switched to", branch)

	// Output:
	// ✓ Branch  main  default
	// ✓ Switched to main
}

func ExampleMultiSelect() {
	caches := []string{"npm", "pnpm", "go build", "docker"}

	// Everything starts ticked except docker.
	picked, err := pterm.NewMultiSelect("What should be cleaned?", caches).
		WithDefault(caches[:3]).
		Show()
	if err != nil {
		return
	}

	pterm.Success.Printf("Cleaning %d caches", len(picked))

	// Output:
	// ✓ What should be cleaned?  npm, pnpm, go build  default
	// ✓ Cleaning 3 caches
}

func ExampleMultiSelect_WithValidate() {
	people := []string{"ada", "grace", "linus", "margaret"}

	// The check runs when the user submits. A default returned on a static
	// output is not checked.
	approvers, err := pterm.NewMultiSelect("Approvers", people).
		WithValidate(func(picked []string) error {
			if len(picked) < 2 {
				return errors.New("pick at least two approvers")
			}

			return nil
		}).
		WithDefault(people[:2]).
		Show()
	if err != nil {
		return
	}

	pterm.Info.Println("Asking", strings.Join(approvers, " and "))

	// Output:
	// ✓ Approvers  ada, grace  default
	// ● Asking ada and grace
}

func ExampleMultiSelect_WithFilter() {
	packages := []string{"react", "react-dom", "redux", "vite", "vitest"}

	// With the filter on, a and n are text for the filter. ctrl+a and
	// ctrl+n tick and untick the options the filter lets through.
	keys := pterm.NewKeyMap().
		WithBinding(pterm.ActionSelectAll, "ctrl+a").
		WithBinding(pterm.ActionSelectNone, "ctrl+n")

	upgrade, err := pterm.NewMultiSelect("Upgrade", packages).
		WithFilter(true).
		WithKeyMap(keys).
		WithDefault(nil).
		Show()
	if err != nil {
		return
	}

	pterm.Info.Println(len(upgrade), "packages to upgrade")

	// Output:
	// ✓ Upgrade  none  default
	// ● 0 packages to upgrade
}
