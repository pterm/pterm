package pterm_test

import (
	"errors"

	"github.com/pterm/pterm"
)

func ExampleSelect() {
	env, err := pterm.NewSelect("Deploy to", []string{"staging", "production"}).
		WithDefault("staging").
		Show()
	if err != nil {
		return
	}

	pterm.Info.Println("Deploying to", env)
}

func ExampleSelect_structs() {
	type region struct {
		ID, Name, City string
	}
	regions := []region{
		{ID: "eu-central-1", Name: "3 clusters", City: "Frankfurt"},
		{ID: "eu-west-1", Name: "1 cluster", City: "Ireland"},
		{ID: "us-east-1", Name: "maintenance", City: "Virginia"},
	}

	// Show returns a region, not a string.
	r, err := pterm.NewSelect("Which region?", regions).
		WithOptionLabel(func(r region) string { return r.ID }).
		WithOptionHint(func(r region) string { return r.City }).
		WithOptionDetail(func(r region) string { return r.Name }).
		WithOptionDisabled(func(r region) bool { return r.ID == "us-east-1" }).
		Show()
	if err != nil {
		return
	}

	pterm.Info.Println("Using", r.ID)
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
}

func ExampleMultiSelect_WithValidate() {
	people := []string{"ada", "grace", "linus", "margaret"}

	approvers, err := pterm.NewMultiSelect("Approvers", people).
		WithValidate(func(picked []string) error {
			if len(picked) < 2 {
				return errors.New("pick at least two approvers")
			}

			return nil
		}).
		Show()
	if err != nil {
		return
	}

	_ = approvers
}
